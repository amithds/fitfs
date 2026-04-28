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
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"time"
)

var (
	ErrNotFound = errors.New("fitfs: object not found")
)

type RepackStats struct {
	ObjectsPacked int
	ObjectsPruned int
	BytesBefore   int64
	BytesAfter    int64
	DeltasCreated int
}

// ObjectStore is the content-addressable backend.
type ObjectStore interface {
	Write(obj Object) (ID, error)
	Read(id ID) (Object, error)
	Exists(id ID) (bool, error)
	Delete(id ID) error
	Repack(ctx context.Context, olderThan time.Duration) (RepackStats, error)
}

// LooseObjectStore implements ObjectStore for loose objects on disk.
type LooseObjectStore struct {
	basePath string
}

// NewLooseObjectStore creates a new LooseObjectStore with the given base path (.fitfs/objects).
func NewLooseObjectStore(basePath string) *LooseObjectStore {
	return &LooseObjectStore{basePath: basePath}
}

func (s *LooseObjectStore) objectPath(id ID) string {
	hexID := id.String()
	return filepath.Join(s.basePath, "loose", hexID[:2], hexID[2:])
}

func (s *LooseObjectStore) Write(obj Object) (ID, error) {
	body, err := obj.Serialize()
	if err != nil {
		return ID{}, err
	}

	// [4 bytes: magic "FOBJ"] [1 byte: object type] [8 bytes: uint64 size] [N bytes: body]
	var buf bytes.Buffer
	buf.WriteString("FOBJ")

	var typeByte uint8
	switch obj.Type() {
	case TypeBlob:
		typeByte = 1
	case TypeDelta:
		typeByte = 2
	case TypeTree:
		typeByte = 3
	case TypeCommit:
		typeByte = 4
	default:
		return ID{}, fmt.Errorf("unknown object type %s", obj.Type())
	}
	buf.WriteByte(typeByte)

	if err := binary.Write(&buf, binary.LittleEndian, uint64(len(body))); err != nil {
		return ID{}, err
	}
	buf.Write(body)

	uncompressedData := buf.Bytes()

	// Compute ID over the uncompressed FOBJ format data or just body?
	// Spec: "Raw file content, stored by its content hash". Usually hash is over content.
	// But let's hash the uncompressed serialization data so trees/commits get consistent IDs.
	id := ComputeID(uncompressedData)

	if exists, _ := s.Exists(id); exists {
		return id, nil // Already exists
	}

	compressedData := Compress(uncompressedData)

	objPath := s.objectPath(id)
	if err := os.MkdirAll(filepath.Dir(objPath), 0755); err != nil {
		return ID{}, err
	}

	// Atomic write: write to tmp/, then rename
	tmpDir := filepath.Join(filepath.Dir(filepath.Dir(s.basePath)), "tmp")
	os.MkdirAll(tmpDir, 0755)

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	tmpPath := filepath.Join(tmpDir, fmt.Sprintf("obj_%d_%d", time.Now().UnixNano(), rng.Intn(10000)))

	if err := os.WriteFile(tmpPath, compressedData, 0444); err != nil {
		return ID{}, err
	}

	if err := os.Rename(tmpPath, objPath); err != nil {
		os.Remove(tmpPath)
		return ID{}, err
	}

	return id, nil
}

func (s *LooseObjectStore) readFromPacks(id ID) ([]byte, error) {
	packsDir := filepath.Join(s.basePath, "packs")
	entries, err := os.ReadDir(packsDir)
	if err != nil {
		return nil, ErrNotFound
	}

	for _, entry := range entries {
		if filepath.Ext(entry.Name()) == ".idx" {
			baseName := entry.Name()[:len(entry.Name())-4]
			idxPath := filepath.Join(packsDir, entry.Name())
			packPath := filepath.Join(packsDir, baseName+".pack")

			pr, err := NewPackReader(idxPath, packPath)
			if err != nil {
				continue
			}

			offset, ok := pr.Lookup(id)
			if ok {
				pf, err := os.Open(packPath)
				if err != nil {
					return nil, err
				}
				defer pf.Close()

				pf.Seek(int64(offset), 0)
				var length uint32
				if err := binary.Read(pf, binary.BigEndian, &length); err != nil {
					return nil, err
				}

				var buf bytes.Buffer
				if err := DecompressStream(io.LimitReader(pf, int64(length)), &buf); err != nil {
					return nil, err
				}
				return buf.Bytes(), nil
			}
		}
	}
	return nil, ErrNotFound
}

func (s *LooseObjectStore) Read(id ID) (Object, error) {
	objPath := s.objectPath(id)
	compressedData, err := os.ReadFile(objPath)

	var uncompressedData []byte

	if err != nil {
		if os.IsNotExist(err) {
			// Try packs
			uncompressedData, err = s.readFromPacks(id)
			if err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	} else {
		uncompressedData, err = Decompress(compressedData)
		if err != nil {
			return nil, err
		}
	}

	if len(uncompressedData) < 13 {
		return nil, fmt.Errorf("corrupted object %s: too short", id)
	}

	if string(uncompressedData[:4]) != "FOBJ" {
		return nil, fmt.Errorf("corrupted object %s: invalid magic", id)
	}

	typeByte := uncompressedData[4]
	var objType ObjectType
	switch typeByte {
	case 1:
		objType = TypeBlob
	case 2:
		objType = TypeDelta
	case 3:
		objType = TypeTree
	case 4:
		objType = TypeCommit
	default:
		return nil, fmt.Errorf("corrupted object %s: invalid type byte %d", id, typeByte)
	}

	var size uint64
	if err := binary.Read(bytes.NewReader(uncompressedData[5:13]), binary.LittleEndian, &size); err != nil {
		return nil, err
	}

	body := uncompressedData[13:]
	if uint64(len(body)) != size {
		return nil, fmt.Errorf("corrupted object %s: size mismatch", id)
	}

	return DeserializeObject(objType, body)
}

func (s *LooseObjectStore) Exists(id ID) (bool, error) {
	_, err := os.Stat(s.objectPath(id))
	if err == nil {
		return true, nil
	}
	if !os.IsNotExist(err) {
		return false, err
	}

	// Check packs
	packsDir := filepath.Join(s.basePath, "packs")
	entries, err := os.ReadDir(packsDir)
	if err != nil {
		return false, nil // Packs dir might not exist yet
	}

	for _, entry := range entries {
		if filepath.Ext(entry.Name()) == ".idx" {
			baseName := entry.Name()[:len(entry.Name())-4]
			idxPath := filepath.Join(packsDir, entry.Name())
			packPath := filepath.Join(packsDir, baseName+".pack")

			pr, err := NewPackReader(idxPath, packPath)
			if err == nil {
				if _, ok := pr.Lookup(id); ok {
					return true, nil
				}
			}
		}
	}

	return false, nil
}

func (s *LooseObjectStore) Delete(id ID) error {
	err := os.Remove(s.objectPath(id))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (s *LooseObjectStore) Repack(ctx context.Context, olderThan time.Duration) (RepackStats, error) {
	stats := RepackStats{}

	// Create packs directory if it doesn't exist
	packsDir := filepath.Join(s.basePath, "packs")
	if err := os.MkdirAll(packsDir, 0755); err != nil {
		return stats, err
	}

	// Generate pack name
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	packBase := filepath.Join(packsDir, fmt.Sprintf("pack-%d-%d", time.Now().UnixNano(), rng.Intn(1000)))
	packPath := packBase + ".pack"
	idxPath := packBase + ".idx"

	pw, err := NewPackWriter(packPath, idxPath)
	if err != nil {
		return stats, err
	}

	looseDir := filepath.Join(s.basePath, "loose")
	err = filepath.Walk(looseDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}

		// Read the uncompressed FOBJ directly
		compressedData, err := os.ReadFile(path)
		if err != nil {
			return nil // skip on error
		}

		uncompressedData, err := Decompress(compressedData)
		if err != nil || len(uncompressedData) < 13 || string(uncompressedData[:4]) != "FOBJ" {
			return nil // invalid object, skip
		}

		id := ComputeID(uncompressedData)

		stats.BytesBefore += info.Size()

		if err := pw.AddObject(id, uncompressedData); err != nil {
			return err
		}

		stats.ObjectsPacked++

		// Delete loose object after adding to pack
		os.Remove(path)
		stats.ObjectsPruned++

		return nil
	})

	if err != nil {
		pw.packFile.Close()
		pw.idxFile.Close()
		return stats, err
	}

	if err := pw.Close(); err != nil {
		return stats, err
	}

	packInfo, _ := os.Stat(packPath)
	if packInfo != nil {
		stats.BytesAfter = packInfo.Size()
	}

	return stats, nil
}
