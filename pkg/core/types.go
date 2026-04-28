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
	"encoding/hex"
	"fmt"
	"time"
)

// ID represents a SHA-256 hash.
type ID [32]byte

func (id ID) String() string {
	return hex.EncodeToString(id[:])
}

// ParseID parses a hex-encoded string into an ID.
func ParseID(s string) (ID, error) {
	var id ID
	b, err := hex.DecodeString(s)
	if err != nil {
		return id, err
	}
	if len(b) != 32 {
		return id, fmt.Errorf("invalid ID length: expected 32 bytes, got %d", len(b))
	}
	copy(id[:], b)
	return id, nil
}

// ObjectType identifies the kind of an object.
type ObjectType string

const (
	TypeBlob   ObjectType = "blob"
	TypeDelta  ObjectType = "delta"
	TypeTree   ObjectType = "tree"
	TypeCommit ObjectType = "commit"
)

// Object is the generic interface implemented by all core objects.
type Object interface {
	Type() ObjectType
	Serialize() ([]byte, error)
}

// BlobObject represents raw file content.
type BlobObject struct {
	Size    uint64 // uncompressed byte length
	Content []byte // raw file content (zstd-compressed on disk)
}

func (o *BlobObject) Type() ObjectType { return TypeBlob }

// DeltaOpKind distinguishes between Copy and Insert operations.
type DeltaOpKind uint8

const (
	CopyOp DeltaOpKind = iota
	InsertOp
)

// DeltaOp represents a single operation in a delta.
type DeltaOp struct {
	Kind   DeltaOpKind
	Offset uint64 // source offset (CopyOp only)
	Length uint32 // bytes to copy or insert
	Data   []byte // literal bytes (InsertOp only)
}

// DeltaObject represents a file version as a diff from a base blob.
type DeltaObject struct {
	BaseID ID        // SHA-256 of the base blob or delta
	Ops    []DeltaOp // sequence of copy/insert operations
	Size   uint64    // uncompressed size of reconstructed content
}

func (o *DeltaObject) Type() ObjectType { return TypeDelta }

// FileMode represents Unix permission bits.
type FileMode uint32

// TreeEntry is a single entry within a TreeObject.
type TreeEntry struct {
	Path    string     // complete relative path from repo root
	Mode    FileMode   // unix permission bits
	ObjID   ID         // SHA-256 of a blob, delta, or subtree
	ObjType ObjectType // "blob" | "delta" | "tree"
}

// TreeObject represents a directory snapshot.
type TreeObject struct {
	Entries []TreeEntry
}

func (o *TreeObject) Type() ObjectType { return TypeTree }

// Identity represents the author of a commit.
type Identity struct {
	Name  string
	Email string
}

// CommitObject represents a named snapshot.
type CommitObject struct {
	RootTree  ID
	Parents   []ID
	Author    Identity
	Timestamp time.Time // RFC3339, UTC
	Message   string
}

func (o *CommitObject) Type() ObjectType { return TypeCommit }
