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
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIndexSerialization(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "fitfs-index-test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	indexPath := filepath.Join(tempDir, "index")
	idx := NewMemoryIndex(tempDir)

	// Add dummy entries
	idx.entries["file1.txt"] = IndexEntry{
		BlobID:  ComputeID([]byte("file1 content")),
		Inode:   12345,
		Nlink:   1,
		Mode:    0644,
		Size:    13,
		MtimeNs: time.Now().UnixNano(),
		Path:    "file1.txt",
	}

	idx.entries["dir/file2.txt"] = IndexEntry{
		BlobID:  ComputeID([]byte("file2 content")),
		Inode:   67890,
		Nlink:   2,
		Mode:    0755,
		Size:    13,
		MtimeNs: time.Now().UnixNano(),
		Path:    "dir/file2.txt",
	}

	if err := idx.WriteDisk(indexPath); err != nil {
		t.Fatalf("WriteDisk failed: %v", err)
	}

	// Read it back into a new index
	readIdx := NewMemoryIndex(tempDir)
	if err := readIdx.ReadDisk(indexPath); err != nil {
		t.Fatalf("ReadDisk failed: %v", err)
	}

	entries := readIdx.Entries()
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}

	// Because Entries() sorts by Path, dir/file2.txt should be first
	e1 := entries[0]
	if e1.Path != "dir/file2.txt" {
		t.Errorf("expected dir/file2.txt, got %s", e1.Path)
	}
	if e1.Inode != 67890 {
		t.Errorf("expected inode 67890, got %d", e1.Inode)
	}

	e2 := entries[1]
	if e2.Path != "file1.txt" {
		t.Errorf("expected file1.txt, got %s", e2.Path)
	}
	if e2.Inode != 12345 {
		t.Errorf("expected inode 12345, got %d", e2.Inode)
	}
}
