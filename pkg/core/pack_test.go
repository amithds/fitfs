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
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// A dummy interface for sha1 sum extraction used in pack.go
type sumHole interface {
	Sum([]byte) []byte
}

func TestPackWriterAndReader(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "fitfs-pack-test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	packPath := filepath.Join(tempDir, "test.pack")
	idxPath := filepath.Join(tempDir, "test.idx")

	pw, err := NewPackWriter(packPath, idxPath)
	if err != nil {
		t.Fatal(err)
	}

	// Make some dummy FOBJ uncompressed data
	obj1Data := []byte("FOBJ\x01\x08\x00\x00\x00\x00\x00\x00\x00obj1data") // TypeBlob=1, Size=8
	obj1ID := ComputeID(obj1Data)
	if err := pw.AddObject(obj1ID, obj1Data); err != nil {
		t.Fatal(err)
	}

	obj2Data := []byte("FOBJ\x01\x08\x00\x00\x00\x00\x00\x00\x00obj2data") // TypeBlob=1, Size=8
	obj2ID := ComputeID(obj2Data)
	if err := pw.AddObject(obj2ID, obj2Data); err != nil {
		t.Fatal(err)
	}

	if err := pw.Close(); err != nil {
		t.Fatal(err)
	}

	// Test Reader
	pr, err := NewPackReader(idxPath, packPath)
	if err != nil {
		t.Fatal(err)
	}

	// Lookup obj1
	offset1, ok1 := pr.Lookup(obj1ID)
	if !ok1 {
		t.Fatalf("obj1 not found")
	}

	// Lookup obj2
	offset2, ok2 := pr.Lookup(obj2ID)
	if !ok2 {
		t.Fatalf("obj2 not found")
	}

	// Read from pack using offset
	packFile, err := os.Open(packPath)
	if err != nil {
		t.Fatal(err)
	}
	defer packFile.Close()

	// Since we compressed using zstd, let's decompress
	packFile.Seek(int64(offset1), 0)

	var len1 uint32
	binary.Read(packFile, binary.BigEndian, &len1)

	var buf1 bytes.Buffer
	err = DecompressStream(io.LimitReader(packFile, int64(len1)), &buf1)
	if err != nil {
		t.Fatalf("DecompressStream failed: %v", err)
	}

	if !bytes.Equal(buf1.Bytes(), obj1Data) {
		t.Fatalf("obj1 mismatch: expected %s, got %s", obj1Data, buf1.Bytes())
	}

	packFile.Seek(int64(offset2), 0)
	var len2 uint32
	binary.Read(packFile, binary.BigEndian, &len2)

	var buf2 bytes.Buffer
	err = DecompressStream(io.LimitReader(packFile, int64(len2)), &buf2)
	if err != nil {
		t.Fatalf("DecompressStream failed: %v", err)
	}

	if !bytes.Equal(buf2.Bytes(), obj2Data) {
		t.Fatalf("obj2 mismatch: expected %s, got %s", obj2Data, buf2.Bytes())
	}

	// Lookup non-existent
	badID := ComputeID([]byte("bad"))
	if _, ok := pr.Lookup(badID); ok {
		t.Fatalf("bad ID should not be found")
	}
}
