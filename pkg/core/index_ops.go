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
	"syscall"
)

// Stage adds or updates a path in the index, computing its blob ID.
func (m *MemoryIndex) Stage(store ObjectStore, path string) error {
	fullPath := filepath.Join(m.workDir, path)
	info, err := os.Lstat(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			// If we are staging a non-existent file, it's a deletion
			delete(m.entries, path)
			return nil
		}
		return err
	}

	if info.IsDir() {
		return filepath.Walk(fullPath, func(p string, i os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if i.IsDir() {
				if i.Name() == ".fitfs" {
					return filepath.SkipDir
				}
				return nil
			}
			relPath, err := filepath.Rel(m.workDir, p)
			if err != nil {
				return err
			}
			return m.stageFile(store, relPath, p, i)
		})
	}

	relPath, err := filepath.Rel(m.workDir, fullPath)
	if err != nil {
		return err
	}
	return m.stageFile(store, relPath, fullPath, info)
}

func (m *MemoryIndex) stageFile(store ObjectStore, relPath string, fullPath string, info os.FileInfo) error {
	var data []byte
	var readErr error
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(fullPath)
		if err != nil {
			return err
		}
		data = []byte(target)
	} else {
		data, readErr = os.ReadFile(fullPath)
		if readErr != nil {
			return readErr
		}
	}

	blob := &BlobObject{
		Size:    uint64(len(data)),
		Content: data,
	}
	id, err := store.Write(blob)
	if err != nil {
		return err
	}

	stat, ok := info.Sys().(*syscall.Stat_t)
	var inode uint64
	var nlink uint32
	if ok {
		inode = stat.Ino
		nlink = uint32(stat.Nlink)
	}

	m.entries[relPath] = IndexEntry{
		BlobID:  id,
		Inode:   inode,
		Nlink:   nlink,
		Mode:    FileMode(info.Mode()),
		Size:    info.Size(),
		MtimeNs: info.ModTime().UnixNano(),
		Path:    relPath,
	}

	return nil
}

// Unstage removes a path from the index (reverts to HEAD state).
func (m *MemoryIndex) Unstage(path string) error {
	// For now, simply removing it. A full unstage would need the HEAD tree.
	delete(m.entries, path)
	return nil
}

// Status returns the diff between the index and HEAD, and working dir vs index.
func (m *MemoryIndex) Status() (IndexStatus, error) {
	status := IndexStatus{}

	// Map to track untracked files and look for renames
	untrackedInodes := make(map[uint64]string)

	// Fast way to find untracked files: walk the workDir
	err := filepath.Walk(m.workDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			if info != nil && info.IsDir() && info.Name() == ".fitfs" {
				return filepath.SkipDir
			}
			return nil
		}

		relPath, _ := filepath.Rel(m.workDir, path)

		if _, ok := m.entries[relPath]; !ok {
			status.Untracked = append(status.Untracked, relPath)
			if stat, ok := info.Sys().(*syscall.Stat_t); ok {
				untrackedInodes[stat.Ino] = relPath
			}
		}
		return nil
	})
	if err != nil {
		return status, err
	}

	// Check index vs working directory (Unstaged changes)
	for path, entry := range m.entries {
		fullPath := filepath.Join(m.workDir, path)
		info, err := os.Lstat(fullPath)
		if err != nil {
			if os.IsNotExist(err) {
				// Check for rename: is this inode in untracked?
				if newPath, ok := untrackedInodes[entry.Inode]; ok {
					status.Unstaged = append(status.Unstaged, FileChange{
						Path:   newPath,
						Change: Renamed,
						OldID:  entry.BlobID,
					})
					// Remove from untracked since it's a rename
					for i, u := range status.Untracked {
						if u == newPath {
							status.Untracked = append(status.Untracked[:i], status.Untracked[i+1:]...)
							break
						}
					}
				} else {
					status.Unstaged = append(status.Unstaged, FileChange{
						Path:   path,
						Change: Deleted,
						OldID:  entry.BlobID,
					})
				}
			}
			continue
		}

		// If mtime or size differs, it's modified
		if info.Size() != entry.Size || info.ModTime().UnixNano() != entry.MtimeNs {
			status.Unstaged = append(status.Unstaged, FileChange{
				Path:   path,
				Change: Modified,
				OldID:  entry.BlobID,
			})
		}
	}

	return status, nil
}
