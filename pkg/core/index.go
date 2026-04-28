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
	"crypto/sha256"
)

// ChangeKind represents the type of change for a file.
type ChangeKind uint8

const (
	Added ChangeKind = iota
	Modified
	Deleted
	Renamed
)

// FileChange represents a modification in the index or working directory.
type FileChange struct {
	Path   string
	Change ChangeKind // Added | Modified | Deleted | Renamed
	OldID  ID         // zero value if Added
	NewID  ID         // zero value if Deleted
}

// IndexStatus represents the difference between HEAD, index, and working directory.
type IndexStatus struct {
	Staged    []FileChange // index vs HEAD
	Unstaged  []FileChange // working dir vs index
	Untracked []string     // paths not in index
}

// IndexEntry is a single record in the staging area.
type IndexEntry struct {
	BlobID  ID       // SHA-256 of the file's content blob
	Inode   uint64   // inode number
	Nlink   uint32   // link count at last stage
	Mode    FileMode // unix permission bits
	Size    int64    // file size in bytes
	MtimeNs int64    // modification time (nanoseconds, UTC)
	Path    string   // relative path
}

// Index manages the staging state.
type Index interface {
	Stage(store ObjectStore, path string) error
	Unstage(path string) error
	Status() (IndexStatus, error)
	Snapshot(store ObjectStore) (ID, error)
	Load(store ObjectStore, treeID ID) error
	WriteDisk(path string) error
	ReadDisk(path string) error
	Entries() []IndexEntry
}

// PathHash computes a fixed-size hash for a path to enable O(log n) lookups.
func PathHash(path string) [32]byte {
	return sha256.Sum256([]byte(path))
}

// indexDiskEntry is the fixed-width portion of an index entry on disk.
type indexDiskEntry struct {
	PathHash   [32]byte
	BlobID     ID
	Inode      uint64
	Size       int64
	MtimeNs    int64
	Nlink      uint32
	Mode       uint32
	PathOffset uint32
	PathLength uint32
	_pad       [3]byte // Pad to align struct if necessary, but we'll read/write manually.
}
