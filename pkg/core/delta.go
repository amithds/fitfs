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
	"errors"
	"fmt"
)

const (
	MaxDeltaDepth      = 50
	DeltaSizeThreshold = 0.60
	MinMatchLength     = 16
)

var (
	ErrDeltaDepth = errors.New("fitfs: delta chain exceeds max depth")
)

type DeltaEngine interface {
	Diff(src, dst []byte, ancestorID ID, store ObjectStore) (*DeltaObject, error)
	Apply(base []byte, delta *DeltaObject) ([]byte, error)
	Resolve(store ObjectStore, id ID) ([]byte, error)
}

type BasicDeltaEngine struct{}

func NewDeltaEngine() *BasicDeltaEngine {
	return &BasicDeltaEngine{}
}

// computeDiff generates a sequence of Copy and Insert ops from src to dst.
// This uses a simplified greedy matching approach. A production system
// would use a Rabin fingerprint rolling hash to find matching blocks efficiently.
func computeDiff(src, dst []byte) []DeltaOp {
	var ops []DeltaOp
	dstPos := 0

	for dstPos < len(dst) {
		bestMatchOffset := -1
		bestMatchLen := 0

		// Extremely naive search for demonstration:
		// Search for the longest prefix of dst[dstPos:] in src
		// In a real implementation, use a rolling hash table of src chunks.
		if len(dst)-dstPos >= MinMatchLength {
			for i := 0; i <= len(src)-MinMatchLength; i++ {
				l := 0
				for i+l < len(src) && dstPos+l < len(dst) && src[i+l] == dst[dstPos+l] {
					l++
				}
				if l > bestMatchLen && l >= MinMatchLength {
					bestMatchLen = l
					bestMatchOffset = i
				}
			}
		}

		if bestMatchLen >= MinMatchLength {
			ops = append(ops, DeltaOp{
				Kind:   CopyOp,
				Offset: uint64(bestMatchOffset),
				Length: uint32(bestMatchLen),
			})
			dstPos += bestMatchLen
		} else {
			// Find how many bytes to insert before the next match
			insertLen := 1
			for dstPos+insertLen < len(dst) {
				// Check if the next 16 bytes match anywhere in src (simplified)
				if len(dst)-(dstPos+insertLen) >= MinMatchLength {
					foundMatch := false
					for i := 0; i <= len(src)-MinMatchLength; i++ {
						if bytes.Equal(src[i:i+MinMatchLength], dst[dstPos+insertLen:dstPos+insertLen+MinMatchLength]) {
							foundMatch = true
							break
						}
					}
					if foundMatch {
						break
					}
				}
				insertLen++
			}

			ops = append(ops, DeltaOp{
				Kind:   InsertOp,
				Length: uint32(insertLen),
				Data:   dst[dstPos : dstPos+insertLen],
			})
			dstPos += insertLen
		}
	}

	return ops
}

// sizeOfOps estimates the serialized size of the delta operations.
func sizeOfOps(ops []DeltaOp) uint64 {
	var size uint64
	for _, op := range ops {
		if op.Kind == CopyOp {
			size += 1 + 8 + 4 // Kind + Offset + Length
		} else {
			size += 1 + 4 + uint64(len(op.Data))
		}
	}
	return size
}

// similarityFallback finds a better base blob using Rabin fingerprint similarity (stub).
func similarityFallback(dst []byte, store ObjectStore) (ID, []byte, error) {
	// In a complete implementation, this would query a global index of blob fingerprints.
	// For now, we return zero ID indicating no better base was found.
	return ID{}, nil, nil
}

func (e *BasicDeltaEngine) Diff(src, dst []byte, ancestorID ID, store ObjectStore) (*DeltaObject, error) {
	var ops []DeltaOp

	if len(src) > 0 {
		ops = computeDiff(src, dst)
	} else {
		ops = []DeltaOp{{
			Kind:   InsertOp,
			Length: uint32(len(dst)),
			Data:   dst,
		}}
	}

	deltaSize := sizeOfOps(ops)
	threshold := uint64(float64(len(dst)) * DeltaSizeThreshold)

	// If delta is larger than threshold, attempt similarity fallback
	if deltaSize > threshold {
		simBaseID, simBaseSrc, err := similarityFallback(dst, store)
		if err == nil && simBaseSrc != nil {
			simOps := computeDiff(simBaseSrc, dst)
			simSize := sizeOfOps(simOps)
			if simSize < deltaSize {
				return &DeltaObject{
					BaseID: simBaseID,
					Ops:    simOps,
					Size:   uint64(len(dst)),
				}, nil
			}
		}

		// If still too large, return nil indicating a full Blob should be stored instead
		if deltaSize >= uint64(float64(len(dst))*0.9) {
			return nil, nil // Spec rule: Delta threshold 90%
		}
	}

	return &DeltaObject{
		BaseID: ancestorID,
		Ops:    ops,
		Size:   uint64(len(dst)),
	}, nil
}

func (e *BasicDeltaEngine) Apply(base []byte, delta *DeltaObject) ([]byte, error) {
	result := make([]byte, 0, delta.Size)

	for _, op := range delta.Ops {
		if op.Kind == CopyOp {
			if op.Offset+uint64(op.Length) > uint64(len(base)) {
				return nil, fmt.Errorf("copy operation out of bounds")
			}
			result = append(result, base[op.Offset:op.Offset+uint64(op.Length)]...)
		} else if op.Kind == InsertOp {
			result = append(result, op.Data...)
		}
	}

	if uint64(len(result)) != delta.Size {
		return nil, fmt.Errorf("reconstructed size mismatch: expected %d, got %d", delta.Size, len(result))
	}

	return result, nil
}

func (e *BasicDeltaEngine) Resolve(store ObjectStore, id ID) ([]byte, error) {
	var deltas []*DeltaObject
	currentID := id

	for depth := 0; depth <= MaxDeltaDepth; depth++ {
		obj, err := store.Read(currentID)
		if err != nil {
			return nil, err
		}

		if blob, ok := obj.(*BlobObject); ok {
			// Found base blob, reconstruct forwards
			content := blob.Content
			for i := len(deltas) - 1; i >= 0; i-- {
				content, err = e.Apply(content, deltas[i])
				if err != nil {
					return nil, err
				}
			}
			return content, nil
		}

		if delta, ok := obj.(*DeltaObject); ok {
			deltas = append(deltas, delta)
			currentID = delta.BaseID
			continue
		}

		return nil, fmt.Errorf("unexpected object type in delta chain: %s", obj.Type())
	}

	return nil, ErrDeltaDepth
}
