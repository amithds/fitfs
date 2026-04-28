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
	"os"
	"path/filepath"
	"testing"
)

func TestDeltaEngine_BasicDiffApply(t *testing.T) {
	engine := NewDeltaEngine()

	src := []byte("The quick brown fox jumps over the lazy dog. This sentence needs to be sufficiently long so that the delta operations are much smaller than ninety percent of the total string length, otherwise the delta engine correctly falls back to returning nil to just store a full blob.")
	dst := []byte("The fast brown fox jumps over the sleepy dog. This sentence needs to be sufficiently long so that the delta operations are much smaller than ninety percent of the total string length, otherwise the delta engine correctly falls back to returning nil to just store a full blob.")

	tempDir, err := os.MkdirTemp("", "fitfs-delta-test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	store := NewLooseObjectStore(filepath.Join(tempDir, "objects"))
	srcBlob := &BlobObject{Size: uint64(len(src)), Content: src}
	srcID, _ := store.Write(srcBlob)

	delta, err := engine.Diff(src, dst, srcID, store)
	if err != nil {
		t.Fatalf("Diff failed: %v", err)
	}

	if delta == nil {
		t.Fatalf("Expected delta, got nil (fallback to full blob)")
	}

	result, err := engine.Apply(src, delta)
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}

	if !bytes.Equal(result, dst) {
		t.Fatalf("Reconstructed content mismatch:\nExp: %s\nGot: %s", dst, result)
	}
}

func TestDeltaEngine_ResolveChain(t *testing.T) {
	engine := NewDeltaEngine()

	tempDir, err := os.MkdirTemp("", "fitfs-delta-chain")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	store := NewLooseObjectStore(filepath.Join(tempDir, "objects"))

	// Base
	v1 := []byte("version 1 of the file content that is sufficiently long.")
	v1Blob := &BlobObject{Size: uint64(len(v1)), Content: v1}
	v1ID, _ := store.Write(v1Blob)

	// V2
	v2 := []byte("version 2 of the file content that is sufficiently long and changed.")
	v2Delta, _ := engine.Diff(v1, v2, v1ID, store)
	v2ID, _ := store.Write(v2Delta)

	// V3
	v3 := []byte("version 3 of the file content that is sufficiently long, changed, and final.")
	v3Delta, _ := engine.Diff(v2, v3, v2ID, store)
	v3ID, _ := store.Write(v3Delta)

	// Resolve V3
	result, err := engine.Resolve(store, v3ID)
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}

	if !bytes.Equal(result, v3) {
		t.Fatalf("Resolved content mismatch:\nExp: %s\nGot: %s", v3, result)
	}
}
