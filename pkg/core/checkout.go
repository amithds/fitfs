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
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// CheckoutEngine handles checking out a tree into the working directory.
type CheckoutEngine struct {
	store       ObjectStore
	deltaEngine DeltaEngine
	workDir     string
	index       *MemoryIndex
}

// NewCheckoutEngine creates a new checkout engine.
func NewCheckoutEngine(store ObjectStore, deltaEngine DeltaEngine, workDir string, index *MemoryIndex) *CheckoutEngine {
	return &CheckoutEngine{
		store:       store,
		deltaEngine: deltaEngine,
		workDir:     workDir,
		index:       index,
	}
}

type checkoutOp struct {
	Path   string
	Mode   FileMode
	ObjID  ID
	Delete bool
}

// Checkout updates the working directory and index to match the target tree.
func (ce *CheckoutEngine) Checkout(ctx context.Context, targetTreeID ID) error {
	// 1. Resolve Target Tree
	obj, err := ce.store.Read(targetTreeID)
	if err != nil {
		return fmt.Errorf("failed to read target tree: %w", err)
	}
	targetTree, ok := obj.(*TreeObject)
	if !ok {
		return fmt.Errorf("target ID is not a tree object")
	}

	// 2. Diff vs Current State
	ops, err := ce.computeDiff(targetTree)
	if err != nil {
		return err
	}

	// 3. Materialization Engine (Parallel)
	if err := ce.materialize(ctx, ops); err != nil {
		return err
	}

	// 4. Index Update
	// After successful materialization, we need to rebuild the index.
	// For simplicity, we just clear and repopulate based on the target tree.
	// In a real implementation, we would stat the checked-out files to get exact inodes and mtimes.
	ce.index.entries = make(map[string]IndexEntry)
	for _, entry := range targetTree.Entries {
		fullPath := filepath.Join(ce.workDir, entry.Path)
		if _, err := os.Stat(fullPath); err != nil {
			continue // Should not happen if materialization succeeded
		}
		ce.index.Stage(ce.store, entry.Path) // Re-use Stage to get inode/mtime

		// Force the expected BlobID in case of Mtime race conditions
		if e, ok := ce.index.entries[entry.Path]; ok {
			e.BlobID = entry.ObjID
			ce.index.entries[entry.Path] = e
		}
	}

	idxPath := filepath.Join(ce.workDir, ".fitfs", "index")
	return ce.index.WriteDisk(idxPath)
}

func (ce *CheckoutEngine) computeDiff(targetTree *TreeObject) ([]checkoutOp, error) {
	var ops []checkoutOp
	targetMap := make(map[string]TreeEntry)

	for _, entry := range targetTree.Entries {
		targetMap[entry.Path] = entry
	}

	// Check what to delete
	for path, idxEntry := range ce.index.entries {
		if _, ok := targetMap[path]; !ok {
			ops = append(ops, checkoutOp{Path: path, Delete: true})
		} else {
			// It exists in target, does it need update?
			if idxEntry.BlobID != targetMap[path].ObjID {
				ops = append(ops, checkoutOp{
					Path:  path,
					Mode:  targetMap[path].Mode,
					ObjID: targetMap[path].ObjID,
				})
			}
			// if BlobID matches, we do nothing (unmodified file untouched)
		}
	}

	// Check what to add
	for path, treeEntry := range targetMap {
		if _, ok := ce.index.entries[path]; !ok {
			ops = append(ops, checkoutOp{
				Path:  path,
				Mode:  treeEntry.Mode,
				ObjID: treeEntry.ObjID,
			})
		}
	}

	return ops, nil
}

func (ce *CheckoutEngine) materialize(ctx context.Context, ops []checkoutOp) error {
	tmpDir := filepath.Join(ce.workDir, ".fitfs", "tmp")
	os.MkdirAll(tmpDir, 0755)

	errCh := make(chan error, len(ops))
	var wg sync.WaitGroup

	// Simple semaphore to limit concurrency
	sem := make(chan struct{}, 8)

	for _, op := range ops {
		wg.Add(1)
		go func(o checkoutOp) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			fullPath := filepath.Join(ce.workDir, o.Path)

			if o.Delete {
				errCh <- os.Remove(fullPath)
				return
			}

			// Add or Modify
			os.MkdirAll(filepath.Dir(fullPath), 0755)

			// Option C Implementation: Decompress / Resolve Delta
			data, err := ce.deltaEngine.Resolve(ce.store, o.ObjID)
			if err != nil {
				errCh <- fmt.Errorf("failed to resolve %s: %w", o.Path, err)
				return
			}

			// Atomic rename
			tmpPath := filepath.Join(tmpDir, fmt.Sprintf("mat-%d-%s", time.Now().UnixNano(), o.ObjID.String()[:8]))

			if o.Mode&FileMode(os.ModeSymlink) != 0 {
				if err := os.Symlink(string(data), tmpPath); err != nil {
					errCh <- err
					return
				}
			} else {
				if err := os.WriteFile(tmpPath, data, os.FileMode(o.Mode)); err != nil {
					errCh <- err
					return
				}
				if err := os.Chmod(tmpPath, os.FileMode(o.Mode)); err != nil {
					os.Remove(tmpPath)
					errCh <- err
					return
				}
			}

			if err := os.Rename(tmpPath, fullPath); err != nil {
				os.Remove(tmpPath)
				errCh <- err
				return
			}

			errCh <- nil
		}(op)
	}

	wg.Wait()
	close(errCh)

	for err := range errCh {
		if err != nil && !os.IsNotExist(err) {
			return err
		}
	}

	return nil
}
