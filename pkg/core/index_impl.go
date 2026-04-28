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
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

const (
	IndexMagic   = "FIDX"
	IndexVersion = uint32(2)
)

type MemoryIndex struct {
	entries map[string]IndexEntry
	workDir string
}

func NewMemoryIndex(workDir string) *MemoryIndex {
	return &MemoryIndex{
		entries: make(map[string]IndexEntry),
		workDir: workDir,
	}
}

func (m *MemoryIndex) Entries() []IndexEntry {
	var list []IndexEntry
	for _, e := range m.entries {
		list = append(list, e)
	}
	// Sort by path
	sort.Slice(list, func(i, j int) bool {
		return list[i].Path < list[j].Path
	})
	return list
}

func (m *MemoryIndex) WriteDisk(path string) error {
	entries := m.Entries()

	// Sort by path hash for O(log n) lookup
	sort.Slice(entries, func(i, j int) bool {
		hi := PathHash(entries[i].Path)
		hj := PathHash(entries[j].Path)
		return bytes.Compare(hi[:], hj[:]) < 0
	})

	var buf bytes.Buffer
	buf.WriteString(IndexMagic)

	if err := binary.Write(&buf, binary.LittleEndian, IndexVersion); err != nil {
		return err
	}

	count := uint32(len(entries))
	if err := binary.Write(&buf, binary.LittleEndian, count); err != nil {
		return err
	}

	// Prepare string table
	var stringTable bytes.Buffer
	diskEntries := make([]indexDiskEntry, count)

	for i, e := range entries {
		offset := stringTable.Len()
		stringTable.WriteString(e.Path)

		diskEntries[i] = indexDiskEntry{
			PathHash:   PathHash(e.Path),
			BlobID:     e.BlobID,
			Inode:      e.Inode,
			Size:       e.Size,
			MtimeNs:    e.MtimeNs,
			Nlink:      e.Nlink,
			Mode:       uint32(e.Mode),
			PathOffset: uint32(offset),
			PathLength: uint32(len(e.Path)),
		}
	}

	strTableLen := uint32(stringTable.Len())
	if err := binary.Write(&buf, binary.LittleEndian, strTableLen); err != nil {
		return err
	}

	// Write fixed-width entries
	for _, de := range diskEntries {
		buf.Write(de.PathHash[:])
		buf.Write(de.BlobID[:])
		if err := binary.Write(&buf, binary.LittleEndian, de.Inode); err != nil {
			return err
		}
		if err := binary.Write(&buf, binary.LittleEndian, de.Size); err != nil {
			return err
		}
		if err := binary.Write(&buf, binary.LittleEndian, de.MtimeNs); err != nil {
			return err
		}
		if err := binary.Write(&buf, binary.LittleEndian, de.Nlink); err != nil {
			return err
		}
		if err := binary.Write(&buf, binary.LittleEndian, de.Mode); err != nil {
			return err
		}
		if err := binary.Write(&buf, binary.LittleEndian, de.PathOffset); err != nil {
			return err
		}
		if err := binary.Write(&buf, binary.LittleEndian, de.PathLength); err != nil {
			return err
		}
	}

	// Write string table
	buf.Write(stringTable.Bytes())

	// Checksum
	checksum := sha256.Sum256(buf.Bytes())
	buf.Write(checksum[:])

	// Atomic write
	tmpPath := path + ".tmp"
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	if err := os.WriteFile(tmpPath, buf.Bytes(), 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

func (m *MemoryIndex) ReadDisk(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			m.entries = make(map[string]IndexEntry)
			return nil
		}
		return err
	}

	if len(data) < 44 {
		return fmt.Errorf("index file too short")
	}

	// Verify checksum
	expectedChecksum := sha256.Sum256(data[:len(data)-32])
	actualChecksum := data[len(data)-32:]
	if !bytes.Equal(expectedChecksum[:], actualChecksum) {
		return fmt.Errorf("index checksum mismatch")
	}

	r := bytes.NewReader(data)

	magic := make([]byte, 4)
	if _, err := r.Read(magic); err != nil {
		return err
	}
	if string(magic) != IndexMagic {
		return fmt.Errorf("invalid index magic")
	}

	var version uint32
	if err := binary.Read(r, binary.LittleEndian, &version); err != nil {
		return err
	}
	if version != IndexVersion {
		return fmt.Errorf("unsupported index version %d", version)
	}

	var count uint32
	if err := binary.Read(r, binary.LittleEndian, &count); err != nil {
		return err
	}

	var strTableLen uint32
	if err := binary.Read(r, binary.LittleEndian, &strTableLen); err != nil {
		return err
	}

	diskEntries := make([]indexDiskEntry, count)
	for i := uint32(0); i < count; i++ {
		if _, err := r.Read(diskEntries[i].PathHash[:]); err != nil {
			return err
		}
		if _, err := r.Read(diskEntries[i].BlobID[:]); err != nil {
			return err
		}
		if err := binary.Read(r, binary.LittleEndian, &diskEntries[i].Inode); err != nil {
			return err
		}
		if err := binary.Read(r, binary.LittleEndian, &diskEntries[i].Size); err != nil {
			return err
		}
		if err := binary.Read(r, binary.LittleEndian, &diskEntries[i].MtimeNs); err != nil {
			return err
		}
		if err := binary.Read(r, binary.LittleEndian, &diskEntries[i].Nlink); err != nil {
			return err
		}
		if err := binary.Read(r, binary.LittleEndian, &diskEntries[i].Mode); err != nil {
			return err
		}
		if err := binary.Read(r, binary.LittleEndian, &diskEntries[i].PathOffset); err != nil {
			return err
		}
		if err := binary.Read(r, binary.LittleEndian, &diskEntries[i].PathLength); err != nil {
			return err
		}
	}

	strTable := make([]byte, strTableLen)
	if _, err := r.Read(strTable); err != nil {
		return err
	}

	m.entries = make(map[string]IndexEntry)
	for _, de := range diskEntries {
		if de.PathOffset+de.PathLength > strTableLen {
			return fmt.Errorf("path bounds out of range")
		}
		pathStr := string(strTable[de.PathOffset : de.PathOffset+de.PathLength])

		m.entries[pathStr] = IndexEntry{
			BlobID:  de.BlobID,
			Inode:   de.Inode,
			Nlink:   de.Nlink,
			Mode:    FileMode(de.Mode),
			Size:    de.Size,
			MtimeNs: de.MtimeNs,
			Path:    pathStr,
		}
	}

	return nil
}

func (m *MemoryIndex) Snapshot(store ObjectStore) (ID, error) {
	return ID{}, nil
}

func (m *MemoryIndex) Load(store ObjectStore, treeID ID) error {
	return nil
}
