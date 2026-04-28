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
	"fmt"
	"time"
)

// Serialize for BlobObject returns just its raw content.
// The container format (FOBJ + type + size) handles the rest.
func (o *BlobObject) Serialize() ([]byte, error) {
	return o.Content, nil
}

// Serialize for DeltaObject encodes the base ID, size, and operations.
func (o *DeltaObject) Serialize() ([]byte, error) {
	var buf bytes.Buffer

	// BaseID
	buf.Write(o.BaseID[:])

	// Size
	if err := binary.Write(&buf, binary.LittleEndian, o.Size); err != nil {
		return nil, err
	}

	// Operations
	for _, op := range o.Ops {
		// 1 byte Kind
		buf.WriteByte(byte(op.Kind))
		if op.Kind == CopyOp {
			if err := binary.Write(&buf, binary.LittleEndian, op.Offset); err != nil {
				return nil, err
			}
			if err := binary.Write(&buf, binary.LittleEndian, op.Length); err != nil {
				return nil, err
			}
		} else if op.Kind == InsertOp {
			if err := binary.Write(&buf, binary.LittleEndian, op.Length); err != nil {
				return nil, err
			}
			buf.Write(op.Data)
		}
	}

	return buf.Bytes(), nil
}

// Serialize for TreeObject encodes the entries.
func (o *TreeObject) Serialize() ([]byte, error) {
	var buf bytes.Buffer

	// Number of entries
	if err := binary.Write(&buf, binary.LittleEndian, uint32(len(o.Entries))); err != nil {
		return nil, err
	}

	for _, entry := range o.Entries {
		// Name length and Name
		nameBytes := []byte(entry.Path)
		if err := binary.Write(&buf, binary.LittleEndian, uint16(len(nameBytes))); err != nil {
			return nil, err
		}
		buf.Write(nameBytes)

		// Mode
		if err := binary.Write(&buf, binary.LittleEndian, uint32(entry.Mode)); err != nil {
			return nil, err
		}

		// ObjType
		var typeByte uint8
		switch entry.ObjType {
		case TypeBlob:
			typeByte = 1
		case TypeDelta:
			typeByte = 2
		case TypeTree:
			typeByte = 3
		default:
			return nil, fmt.Errorf("unknown object type %s", entry.ObjType)
		}
		buf.WriteByte(typeByte)

		// ObjID
		buf.Write(entry.ObjID[:])
	}

	return buf.Bytes(), nil
}

// Serialize for CommitObject encodes commit metadata.
func (o *CommitObject) Serialize() ([]byte, error) {
	var buf bytes.Buffer

	// RootTree
	buf.Write(o.RootTree[:])

	// Parents
	if err := binary.Write(&buf, binary.LittleEndian, uint8(len(o.Parents))); err != nil {
		return nil, err
	}
	for _, pid := range o.Parents {
		buf.Write(pid[:])
	}

	// Author
	authorName := []byte(o.Author.Name)
	if err := binary.Write(&buf, binary.LittleEndian, uint16(len(authorName))); err != nil {
		return nil, err
	}
	buf.Write(authorName)

	authorEmail := []byte(o.Author.Email)
	if err := binary.Write(&buf, binary.LittleEndian, uint16(len(authorEmail))); err != nil {
		return nil, err
	}
	buf.Write(authorEmail)

	// Timestamp
	tsBytes := []byte(o.Timestamp.Format(time.RFC3339))
	if err := binary.Write(&buf, binary.LittleEndian, uint16(len(tsBytes))); err != nil {
		return nil, err
	}
	buf.Write(tsBytes)

	// Message
	msgBytes := []byte(o.Message)
	if err := binary.Write(&buf, binary.LittleEndian, uint32(len(msgBytes))); err != nil {
		return nil, err
	}
	buf.Write(msgBytes)

	return buf.Bytes(), nil
}
