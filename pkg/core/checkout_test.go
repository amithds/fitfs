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
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckoutEngine(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "fitfs-checkout-test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	workDir := filepath.Join(tempDir, "workdir")
	os.MkdirAll(workDir, 0755)

	objectsPath := filepath.Join(workDir, ".fitfs", "objects")
	store := NewLooseObjectStore(objectsPath)
	deltaEngine := NewDeltaEngine()
	idx := NewMemoryIndex(workDir)

	// Create Blob 1
	b1 := []byte("hello world v1")
	blob1 := &BlobObject{Size: uint64(len(b1)), Content: b1}
	id1, _ := store.Write(blob1)

	// Create Blob 2
	b2 := []byte("hello world v2 is longer")
	blob2 := &BlobObject{Size: uint64(len(b2)), Content: b2}
	id2, _ := store.Write(blob2)

	// Create Tree 1
	tree1 := &TreeObject{
		Entries: []TreeEntry{
			{Path: "file.txt", Mode: 0644, ObjID: id1, ObjType: TypeBlob},
		},
	}
	t1ID, _ := store.Write(tree1)

	// Create Tree 2
	tree2 := &TreeObject{
		Entries: []TreeEntry{
			{Path: "file.txt", Mode: 0644, ObjID: id2, ObjType: TypeBlob},
			{Path: "dir/new.txt", Mode: 0644, ObjID: id1, ObjType: TypeBlob},
		},
	}
	t2ID, _ := store.Write(tree2)

	engine := NewCheckoutEngine(store, deltaEngine, workDir, idx)

	// Checkout Tree 1
	if err := engine.Checkout(context.Background(), t1ID); err != nil {
		t.Fatalf("Checkout T1 failed: %v", err)
	}

	// Verify file.txt exists with v1
	data, err := os.ReadFile(filepath.Join(workDir, "file.txt"))
	if err != nil || string(data) != "hello world v1" {
		t.Fatalf("T1 materialization failed. got: %s, err: %v", data, err)
	}

	// Checkout Tree 2
	if err := engine.Checkout(context.Background(), t2ID); err != nil {
		t.Fatalf("Checkout T2 failed: %v", err)
	}

	// Verify file.txt is v2
	data, err = os.ReadFile(filepath.Join(workDir, "file.txt"))
	if err != nil || string(data) != "hello world v2 is longer" {
		t.Fatalf("T2 materialization failed. got: %s, err: %v", data, err)
	}

	// Verify dir/new.txt exists
	data, err = os.ReadFile(filepath.Join(workDir, "dir", "new.txt"))
	if err != nil || string(data) != "hello world v1" {
		t.Fatalf("T2 materialization failed. got: %s, err: %v", data, err)
	}

	// Verify index is correct
	if len(idx.entries) != 2 {
		t.Fatalf("Expected 2 index entries, got %d", len(idx.entries))
	}
}
