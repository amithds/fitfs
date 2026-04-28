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

func TestIndexStatusAndRename(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "fitfs-index-ops")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	idx := NewMemoryIndex(tempDir)

	// Create a file
	file1 := filepath.Join(tempDir, "file1.txt")
	if err := os.WriteFile(file1, []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}

	// Stage it
	store := NewLooseObjectStore(filepath.Join(tempDir, ".fitfs", "objects"))
	if err := idx.Stage(store, "file1.txt"); err != nil {
		t.Fatalf("Stage failed: %v", err)
	}

	// Verify status is clean
	status, err := idx.Status()
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if len(status.Unstaged) != 0 || len(status.Untracked) != 0 {
		t.Fatalf("Expected clean status, got: %+v", status)
	}

	// Rename the file
	file2 := filepath.Join(tempDir, "file2.txt")
	if err := os.Rename(file1, file2); err != nil {
		t.Fatal(err)
	}

	// Check status again
	status, err = idx.Status()
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}

	// We should see 1 rename
	if len(status.Unstaged) != 1 {
		t.Fatalf("Expected 1 unstaged change, got %d", len(status.Unstaged))
	}
	change := status.Unstaged[0]
	if change.Change != Renamed {
		t.Errorf("Expected Renamed change, got %d", change.Change)
	}
	if change.Path != "file2.txt" {
		t.Errorf("Expected renamed path to be file2.txt, got %s", change.Path)
	}

	// Untracked should be empty because it was identified as a rename
	if len(status.Untracked) != 0 {
		t.Errorf("Expected 0 untracked files, got %d", len(status.Untracked))
	}
}
