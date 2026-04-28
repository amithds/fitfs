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
	"syscall"
	"testing"
)

func TestWorktreeManager_Clone(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "fitfs-worktree-test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	srcDir := filepath.Join(tempDir, "src")
	dstDir := filepath.Join(tempDir, "dst")

	os.MkdirAll(filepath.Join(srcDir, ".fitfs", "objects"), 0755)

	// Create a dummy file in src
	file1Path := filepath.Join(srcDir, "file1.txt")
	os.WriteFile(file1Path, []byte("shared content"), 0644)

	// Create and write an index for src
	idx := NewMemoryIndex(srcDir)
	info, _ := os.Stat(file1Path)
	stat, _ := info.Sys().(*syscall.Stat_t)
	idx.entries["file1.txt"] = IndexEntry{
		BlobID:  ComputeID([]byte("shared content")),
		Inode:   stat.Ino,
		Nlink:   uint32(stat.Nlink),
		Mode:    0644,
		Size:    14,
		MtimeNs: info.ModTime().UnixNano(),
		Path:    "file1.txt",
	}

	if err := idx.WriteDisk(filepath.Join(srcDir, ".fitfs", "index")); err != nil {
		t.Fatal(err)
	}

	wm := NewWorktreeManager()
	if err := wm.Clone(srcDir, dstDir); err != nil {
		t.Fatalf("Clone failed: %v", err)
	}

	// Verify hardlink
	dstFile1Path := filepath.Join(dstDir, "file1.txt")
	dstInfo, err := os.Stat(dstFile1Path)
	if err != nil {
		t.Fatalf("destination file not found: %v", err)
	}

	dstStat, _ := dstInfo.Sys().(*syscall.Stat_t)
	if dstStat.Size != stat.Size {
		t.Errorf("sizes do not match: src %d, dst %d", stat.Size, dstStat.Size)
	}

	// Verify destination index
	dstIdx := NewMemoryIndex(dstDir)
	if err := dstIdx.ReadDisk(filepath.Join(dstDir, ".fitfs", "index")); err != nil {
		t.Fatalf("failed to read dst index: %v", err)
	}

	entry, ok := dstIdx.entries["file1.txt"]
	if !ok {
		t.Fatalf("file1.txt not found in dst index")
	}

	if entry.Size != 14 {
		t.Errorf("expected size to be 14")
	}

	// Verify symlink to object store
	objectsLink, err := os.Readlink(filepath.Join(dstDir, ".fitfs", "objects"))
	if err != nil {
		t.Fatalf("failed to read objects symlink: %v", err)
	}

	expectedAbsSrcObjects, _ := filepath.Abs(filepath.Join(srcDir, ".fitfs", "objects"))
	if objectsLink != expectedAbsSrcObjects {
		t.Errorf("expected objects symlink to %s, got %s", expectedAbsSrcObjects, objectsLink)
	}
}
