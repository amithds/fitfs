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
	"fmt"
	"os"
	"path/filepath"
)

type WorktreeManager struct{}

func NewWorktreeManager() *WorktreeManager {
	return &WorktreeManager{}
}

// Clone creates a lightweight clone of the src workspace into dst.
// It shares the object store and hardlinks working directory files.
func (wm *WorktreeManager) Clone(srcDir, dstDir string) error {
	srcFitfs := filepath.Join(srcDir, ".fitfs")
	if _, err := os.Stat(srcFitfs); os.IsNotExist(err) {
		return fmt.Errorf("source is not a fitfs repository")
	}

	if err := os.MkdirAll(dstDir, 0755); err != nil {
		return err
	}

	dstFitfs := filepath.Join(dstDir, ".fitfs")
	if err := os.MkdirAll(dstFitfs, 0755); err != nil {
		return err
	}

	// Share object store via symlink
	srcObjects, err := filepath.Abs(filepath.Join(srcFitfs, "objects"))
	if err != nil {
		return err
	}
	dstObjects := filepath.Join(dstFitfs, "objects")
	if err := os.Symlink(srcObjects, dstObjects); err != nil {
		return fmt.Errorf("failed to link object store: %w", err)
	}

	// Copy index
	idx := NewMemoryIndex(srcDir)
	srcIdxPath := filepath.Join(srcFitfs, "index")
	if err := idx.ReadDisk(srcIdxPath); err != nil {
		return fmt.Errorf("failed to read source index: %w", err)
	}

	for path, entry := range idx.entries {

		// Hardlink the file
		srcFile := filepath.Join(srcDir, path)
		dstFile := filepath.Join(dstDir, path)

		if err := os.MkdirAll(filepath.Dir(dstFile), 0755); err != nil {
			return err
		}

		if entry.Mode&FileMode(os.ModeSymlink) != 0 {
			target, err := os.Readlink(srcFile)
			if err != nil {
				return err
			}
			if err := os.Symlink(target, dstFile); err != nil {
				return err
			}
		} else {
			if err := CloneFile(srcFile, dstFile); err != nil {
				return err
			}
		}
	}

	// Write the modified index to the destination
	idx.workDir = dstDir
	dstIdxPath := filepath.Join(dstFitfs, "index")
	if err := idx.WriteDisk(dstIdxPath); err != nil {
		return fmt.Errorf("failed to write destination index: %w", err)
	}

	return nil
}
