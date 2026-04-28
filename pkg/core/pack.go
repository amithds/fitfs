// Copyright 2026 Fitfs Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.


package core

import (
	"bytes"
	"crypto/sha1"
	"encoding/binary"
	"fmt"
	"hash"
	"hash/crc32"
	"io"
	"os"
	"sort"
)

// PackMagic is the 8-byte magic and version string for a packfile.
var PackMagic = []byte("FPACK001")

// PackWriter helps construct a .pack and its companion .idx file.
type PackWriter struct {
	packFile *os.File
	idxFile  *os.File
	hash     io.Writer
	hashObj  hash.Hash
	count    uint32
	entries  []packEntry
	offset   uint64
}

type packEntry struct {
	ID     ID
	Offset uint64
	CRC32  uint32
}

// NewPackWriter creates a new PackWriter.
func NewPackWriter(packPath, idxPath string) (*PackWriter, error) {
	pf, err := os.Create(packPath)
	if err != nil {
		return nil, err
	}
	idf, err := os.Create(idxPath)
	if err != nil {
		pf.Close()
		return nil, err
	}

	h := sha1.New() // Spec says 20 bytes SHA-1 for pack checksum
	w := io.MultiWriter(pf, h)

	if _, err := w.Write(PackMagic); err != nil {
		return nil, err
	}

	// Placeholder for count
	if err := binary.Write(w, binary.BigEndian, uint32(0)); err != nil {
		return nil, err
	}

	return &PackWriter{
		packFile: pf,
		idxFile:  idf,
		hash:     w,
		hashObj:  h,
		offset:   12, // 8 magic + 4 count
	}, nil
}

// AddObject appends a compressed loose object to the pack.
// uncompressedData should be the FOBJ format data.
func (pw *PackWriter) AddObject(id ID, uncompressedData []byte) error {
	compressedData := Compress(uncompressedData)

	crc := crc32.ChecksumIEEE(compressedData)

	// Write size prefix to easily read exact frame bounds later
	compLen := uint32(len(compressedData))
	if err := binary.Write(pw.hash, binary.BigEndian, compLen); err != nil {
		return err
	}

	n, err := pw.hash.Write(compressedData)
	if err != nil {
		return err
	}

	pw.entries = append(pw.entries, packEntry{
		ID:     id,
		Offset: pw.offset,
		CRC32:  crc,
	})

	pw.offset += uint64(n) + 4 // +4 for the size prefix
	pw.count++
	return nil
}

// Close finalizes the pack and writes the index file.
func (pw *PackWriter) Close() error {
	// Write pack checksum
	sha1Sum := pw.hashObj.Sum(nil)
	if _, err := pw.packFile.Write(sha1Sum); err != nil {
		return err
	}

	// Rewind and write real count
	if _, err := pw.packFile.Seek(8, io.SeekStart); err != nil {
		return err
	}
	if err := binary.Write(pw.packFile, binary.BigEndian, pw.count); err != nil {
		return err
	}
	pw.packFile.Close()

	// Sort entries by ID for fan-out and binary search
	sort.Slice(pw.entries, func(i, j int) bool {
		return bytes.Compare(pw.entries[i].ID[:], pw.entries[j].ID[:]) < 0
	})

	// Write Index File
	// [Fan-out table: 256 × uint32]
	fanout := make([]uint32, 256)
	var currCount uint32
	var entryIdx int
	for i := 0; i < 256; i++ {
		for entryIdx < len(pw.entries) && pw.entries[entryIdx].ID[0] == byte(i) {
			currCount++
			entryIdx++
		}
		fanout[i] = currCount
	}

	if err := binary.Write(pw.idxFile, binary.BigEndian, fanout); err != nil {
		return err
	}

	// [Object IDs: N × 32 bytes]
	for _, e := range pw.entries {
		if _, err := pw.idxFile.Write(e.ID[:]); err != nil {
			return err
		}
	}

	// [Offsets: N × uint64]
	for _, e := range pw.entries {
		if err := binary.Write(pw.idxFile, binary.BigEndian, e.Offset); err != nil {
			return err
		}
	}

	// [CRC32: N × uint32]
	for _, e := range pw.entries {
		if err := binary.Write(pw.idxFile, binary.BigEndian, e.CRC32); err != nil {
			return err
		}
	}

	pw.idxFile.Close()
	return nil
}

// PackReader handles fast offset lookup and object streaming.
type PackReader struct {
	idxPath  string
	packPath string
	fanout   []uint32
	ids      []ID
	offsets  []uint64
}

// NewPackReader parses an index file to prepare for reading.
func NewPackReader(idxPath, packPath string) (*PackReader, error) {
	data, err := os.ReadFile(idxPath)
	if err != nil {
		return nil, err
	}

	if len(data) < 256*4 {
		return nil, fmt.Errorf("invalid index file: too short")
	}

	pr := &PackReader{
		idxPath:  idxPath,
		packPath: packPath,
		fanout:   make([]uint32, 256),
	}

	r := bytes.NewReader(data)
	if err := binary.Read(r, binary.BigEndian, &pr.fanout); err != nil {
		return nil, err
	}

	count := pr.fanout[255]
	expectedLen := int(256*4 + count*32 + count*8 + count*4)
	if len(data) != expectedLen {
		return nil, fmt.Errorf("invalid index file size: expected %d, got %d", expectedLen, len(data))
	}

	pr.ids = make([]ID, count)
	for i := uint32(0); i < count; i++ {
		if _, err := r.Read(pr.ids[i][:]); err != nil {
			return nil, err
		}
	}

	pr.offsets = make([]uint64, count)
	if err := binary.Read(r, binary.BigEndian, &pr.offsets); err != nil {
		return nil, err
	}

	return pr, nil
}

// Lookup binary-searches the index for an object ID and returns its offset in the .pack file.
func (pr *PackReader) Lookup(id ID) (uint64, bool) {
	firstByte := id[0]
	var start uint32
	if firstByte > 0 {
		start = pr.fanout[firstByte-1]
	}
	end := pr.fanout[firstByte]

	if start == end {
		return 0, false
	}

	idx := sort.Search(int(end-start), func(i int) bool {
		return bytes.Compare(pr.ids[int(start)+i][:], id[:]) >= 0
	})

	target := int(start) + idx
	if target < int(end) && bytes.Equal(pr.ids[target][:], id[:]) {
		return pr.offsets[target], true
	}

	return 0, false
}
