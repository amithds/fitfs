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
)

func TestBlobObjectSerialization(t *testing.T) {
	content := []byte("hello world, this is a test blob")
	blob := &BlobObject{
		Size:    uint64(len(content)),
		Content: content,
	}

	if blob.Type() != TypeBlob {
		t.Fatalf("expected type %s, got %s", TypeBlob, blob.Type())
	}

	data, err := blob.Serialize()
	if err != nil {
		t.Fatalf("failed to serialize: %v", err)
	}

	if string(data) != string(content) {
		t.Fatalf("serialization mismatch: expected %s, got %s", content, data)
	}
}

func TestLooseObjectStore_Roundtrip(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "fitfs-store-test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	objectsPath := filepath.Join(tempDir, "objects")
	store := NewLooseObjectStore(objectsPath)

	content := []byte("test content for object store")
	blob := &BlobObject{
		Size:    uint64(len(content)),
		Content: content,
	}

	// 1. Write the object
	id, err := store.Write(blob)
	if err != nil {
		t.Fatalf("failed to write object: %v", err)
	}

	// 2. Check if it exists
	exists, err := store.Exists(id)
	if err != nil {
		t.Fatalf("Exists returned error: %v", err)
	}
	if !exists {
		t.Fatalf("expected object to exist")
	}

	// 3. Read the object
	readObj, err := store.Read(id)
	if err != nil {
		t.Fatalf("failed to read object: %v", err)
	}

	if readObj.Type() != TypeBlob {
		t.Fatalf("expected blob type, got %s", readObj.Type())
	}

	readBlob, ok := readObj.(*BlobObject)
	if !ok {
		t.Fatalf("failed to cast to BlobObject")
	}

	if string(readBlob.Content) != string(blob.Content) {
		t.Fatalf("content mismatch: expected %s, got %s", blob.Content, readBlob.Content)
	}

	// 4. Delete the object
	if err := store.Delete(id); err != nil {
		t.Fatalf("failed to delete object: %v", err)
	}

	// 5. Verify it's gone
	exists, err = store.Exists(id)
	if err != nil {
		t.Fatalf("Exists returned error: %v", err)
	}
	if exists {
		t.Fatalf("expected object to be deleted")
	}
}

func TestLooseObjectStore_Repack(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "fitfs-repack-test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	objectsPath := filepath.Join(tempDir, "objects")
	store := NewLooseObjectStore(objectsPath)

	// Write 3 loose objects
	ids := []ID{}
	for i := 0; i < 3; i++ {
		blob := &BlobObject{
			Content: []byte("test content " + string(rune(i))),
		}
		blob.Size = uint64(len(blob.Content))
		id, _ := store.Write(blob)
		ids = append(ids, id)
	}

	// Run Repack
	stats, err := store.Repack(nil, 0)
	if err != nil {
		t.Fatalf("Repack failed: %v", err)
	}

	if stats.ObjectsPacked != 3 {
		t.Fatalf("expected 3 packed, got %d", stats.ObjectsPacked)
	}
	if stats.ObjectsPruned != 3 {
		t.Fatalf("expected 3 pruned, got %d", stats.ObjectsPruned)
	}

	// Verify reading from packs
	for _, id := range ids {
		obj, err := store.Read(id)
		if err != nil {
			t.Fatalf("Read failed after repack: %v", err)
		}
		if obj.Type() != TypeBlob {
			t.Fatalf("expected blob, got %v", obj.Type())
		}
	}
}

func TestTreeObjectSerialization(t *testing.T) {
	blobID := ComputeID([]byte("file1 content"))

	tree := &TreeObject{
		Entries: []TreeEntry{
			{
				Path:    "file1.txt",
				Mode:    0644,
				ObjID:   blobID,
				ObjType: TypeBlob,
			},
		},
	}

	tempDir, err := os.MkdirTemp("", "fitfs-tree-test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	store := NewLooseObjectStore(filepath.Join(tempDir, "objects"))

	id, err := store.Write(tree)
	if err != nil {
		t.Fatalf("failed to write tree: %v", err)
	}

	readObj, err := store.Read(id)
	if err != nil {
		t.Fatalf("failed to read tree: %v", err)
	}

	readTree, ok := readObj.(*TreeObject)
	if !ok {
		t.Fatalf("expected TreeObject")
	}

	if len(readTree.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(readTree.Entries))
	}

	if readTree.Entries[0].Path != "file1.txt" {
		t.Fatalf("name mismatch: expected file1.txt, got %s", readTree.Entries[0].Path)
	}
}
