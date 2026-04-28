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

// DeserializeObject parses the serialized body of an object based on its type.
func DeserializeObject(objType ObjectType, data []byte) (Object, error) {
	switch objType {
	case TypeBlob:
		return &BlobObject{
			Size:    uint64(len(data)),
			Content: data,
		}, nil
	case TypeDelta:
		return deserializeDelta(data)
	case TypeTree:
		return deserializeTree(data)
	case TypeCommit:
		return deserializeCommit(data)
	default:
		return nil, fmt.Errorf("unknown object type: %s", objType)
	}
}

func deserializeDelta(data []byte) (*DeltaObject, error) {
	r := bytes.NewReader(data)
	var obj DeltaObject

	if _, err := r.Read(obj.BaseID[:]); err != nil {
		return nil, err
	}

	if err := binary.Read(r, binary.LittleEndian, &obj.Size); err != nil {
		return nil, err
	}

	for r.Len() > 0 {
		var kindByte uint8
		if err := binary.Read(r, binary.LittleEndian, &kindByte); err != nil {
			return nil, err
		}

		op := DeltaOp{Kind: DeltaOpKind(kindByte)}
		if op.Kind == CopyOp {
			if err := binary.Read(r, binary.LittleEndian, &op.Offset); err != nil {
				return nil, err
			}
			if err := binary.Read(r, binary.LittleEndian, &op.Length); err != nil {
				return nil, err
			}
		} else if op.Kind == InsertOp {
			if err := binary.Read(r, binary.LittleEndian, &op.Length); err != nil {
				return nil, err
			}
			op.Data = make([]byte, op.Length)
			if _, err := r.Read(op.Data); err != nil {
				return nil, err
			}
		} else {
			return nil, fmt.Errorf("invalid delta op kind: %d", op.Kind)
		}
		obj.Ops = append(obj.Ops, op)
	}

	return &obj, nil
}

func deserializeTree(data []byte) (*TreeObject, error) {
	r := bytes.NewReader(data)
	var obj TreeObject

	var count uint32
	if err := binary.Read(r, binary.LittleEndian, &count); err != nil {
		return nil, err
	}

	for i := uint32(0); i < count; i++ {
		var entry TreeEntry

		var nameLen uint16
		if err := binary.Read(r, binary.LittleEndian, &nameLen); err != nil {
			return nil, err
		}
		nameBytes := make([]byte, nameLen)
		if _, err := r.Read(nameBytes); err != nil {
			return nil, err
		}
		entry.Path = string(nameBytes)

		if err := binary.Read(r, binary.LittleEndian, &entry.Mode); err != nil {
			return nil, err
		}

		var typeByte uint8
		if err := binary.Read(r, binary.LittleEndian, &typeByte); err != nil {
			return nil, err
		}
		switch typeByte {
		case 1:
			entry.ObjType = TypeBlob
		case 2:
			entry.ObjType = TypeDelta
		case 3:
			entry.ObjType = TypeTree
		default:
			return nil, fmt.Errorf("invalid tree entry obj type: %d", typeByte)
		}

		if _, err := r.Read(entry.ObjID[:]); err != nil {
			return nil, err
		}

		obj.Entries = append(obj.Entries, entry)
	}

	return &obj, nil
}

func deserializeCommit(data []byte) (*CommitObject, error) {
	r := bytes.NewReader(data)
	var obj CommitObject

	if _, err := r.Read(obj.RootTree[:]); err != nil {
		return nil, err
	}

	var numParents uint8
	if err := binary.Read(r, binary.LittleEndian, &numParents); err != nil {
		return nil, err
	}
	obj.Parents = make([]ID, numParents)
	for i := uint8(0); i < numParents; i++ {
		if _, err := r.Read(obj.Parents[i][:]); err != nil {
			return nil, err
		}
	}

	readString := func() (string, error) {
		var length uint16
		if err := binary.Read(r, binary.LittleEndian, &length); err != nil {
			return "", err
		}
		b := make([]byte, length)
		if _, err := r.Read(b); err != nil {
			return "", err
		}
		return string(b), nil
	}

	var err error
	obj.Author.Name, err = readString()
	if err != nil {
		return nil, err
	}

	obj.Author.Email, err = readString()
	if err != nil {
		return nil, err
	}

	tsStr, err := readString()
	if err != nil {
		return nil, err
	}
	obj.Timestamp, err = time.Parse(time.RFC3339, tsStr)
	if err != nil {
		return nil, err
	}

	var msgLen uint32
	if err := binary.Read(r, binary.LittleEndian, &msgLen); err != nil {
		return nil, err
	}
	msgBytes := make([]byte, msgLen)
	if _, err := r.Read(msgBytes); err != nil {
		return nil, err
	}
	obj.Message = string(msgBytes)

	return &obj, nil
}
