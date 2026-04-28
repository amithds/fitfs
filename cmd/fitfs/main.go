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


package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"fitfs/pkg/core"

	"github.com/spf13/cobra"
)

func getWorkDir() string {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Println("Error getting current directory:", err)
		os.Exit(1)
	}
	return cwd
}

func getFitfsDeps() (core.ObjectStore, *core.MemoryIndex) {
	wd := getWorkDir()
	fitfsDir := filepath.Join(wd, ".fitfs")
	if _, err := os.Stat(fitfsDir); os.IsNotExist(err) {
		fmt.Println("Not a fitfs repository (or any of the parent directories): .fitfs")
		os.Exit(1)
	}

	store := core.NewLooseObjectStore(filepath.Join(fitfsDir, "objects"))
	idx := core.NewMemoryIndex(wd)
	idx.ReadDisk(filepath.Join(fitfsDir, "index"))

	return store, idx
}

var rootCmd = &cobra.Command{
	Use:   "fitfs",
	Short: "fitfs is a storage-optimized Git-style checkout filesystem",
}

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize an empty fitfs repository",
	Run: func(cmd *cobra.Command, args []string) {
		wd := getWorkDir()
		fitfsDir := filepath.Join(wd, ".fitfs")
		if err := os.MkdirAll(filepath.Join(fitfsDir, "objects", "loose"), 0755); err != nil {
			fmt.Println("Error creating repository:", err)
			os.Exit(1)
		}
		if err := os.MkdirAll(filepath.Join(fitfsDir, "tmp"), 0755); err != nil {
			fmt.Println("Error creating tmp directory:", err)
			os.Exit(1)
		}
		fmt.Printf("Initialized empty fitfs repository in %s\n", fitfsDir)
	},
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show the working tree status",
	Run: func(cmd *cobra.Command, args []string) {
		_, idx := getFitfsDeps()
		status, err := idx.Status()
		if err != nil {
			fmt.Println("Error getting status:", err)
			os.Exit(1)
		}

		if len(status.Unstaged) == 0 && len(status.Untracked) == 0 {
			fmt.Println("nothing to commit, working tree clean")
			return
		}

		if len(status.Unstaged) > 0 {
			fmt.Println("Changes not staged for commit:")
			for _, change := range status.Unstaged {
				var kind string
				switch change.Change {
				case core.Modified:
					kind = "modified"
				case core.Deleted:
					kind = "deleted"
				case core.Renamed:
					kind = "renamed"
				case core.Added:
					kind = "added"
				}
				fmt.Printf("\t%s: %s\n", kind, change.Path)
			}
			fmt.Println()
		}

		if len(status.Untracked) > 0 {
			fmt.Println("Untracked files:")
			for _, p := range status.Untracked {
				fmt.Printf("\t%s\n", p)
			}
			fmt.Println()
		}
	},
}

var stageCmd = &cobra.Command{
	Use:   "stage [file...]",
	Short: "Add file contents to the index",
	Run: func(cmd *cobra.Command, args []string) {
		if len(args) == 0 {
			fmt.Println("Nothing specified, nothing added.")
			return
		}

		untrackedOnly, _ := cmd.Flags().GetBool("untracked")
		store, idx := getFitfsDeps()

		if untrackedOnly {
			status, err := idx.Status()
			if err != nil {
				fmt.Println("Error getting status:", err)
				os.Exit(1)
			}
			stagedCount := 0
			for _, untrackedPath := range status.Untracked {
				for _, arg := range args {
					// Check if untracked path is within the argument directory
					rel, err := filepath.Rel(arg, untrackedPath)
					if err == nil && !filepath.IsAbs(rel) && rel[:2] != ".." {
						if err := idx.Stage(store, untrackedPath); err != nil {
							fmt.Printf("Error staging untracked %s: %v\n", untrackedPath, err)
						} else {
							fmt.Printf("Staged untracked file %s\n", untrackedPath)
							stagedCount++
						}
						break
					}
				}
			}
			if stagedCount == 0 {
				fmt.Println("No untracked files found to stage in the specified directories.")
			}
		} else {
			for _, arg := range args {
				if err := idx.Stage(store, arg); err != nil {
					fmt.Printf("Error staging %s: %v\n", arg, err)
				} else {
					fmt.Printf("Staged %s\n", arg)
				}
			}
		}

		idx.WriteDisk(filepath.Join(getWorkDir(), ".fitfs", "index"))
	},
}

var commitCmd = &cobra.Command{
	Use:   "commit",
	Short: "Record changes to the repository",
	Run: func(cmd *cobra.Command, args []string) {
		message, _ := cmd.Flags().GetString("message")
		if message == "" {
			fmt.Println("Please provide a commit message with -m")
			os.Exit(1)
		}

		store, idx := getFitfsDeps()

		// Check for HEAD
		var parents []core.ID
		headPath := filepath.Join(getWorkDir(), ".fitfs", "HEAD")
		if headData, err := os.ReadFile(headPath); err == nil && len(headData) > 0 {
			if headID, err := core.ParseID(string(bytes.TrimSpace(headData))); err == nil {
				parents = append(parents, headID)
			}
		}

		// Build Tree
		tree := &core.TreeObject{}
		for _, e := range idx.Entries() {
			tree.Entries = append(tree.Entries, core.TreeEntry{
				Path:    e.Path,
				Mode:    e.Mode,
				ObjID:   e.BlobID,
				ObjType: core.TypeBlob,
			})
		}

		treeID, err := store.Write(tree)
		if err != nil {
			fmt.Println("Error writing tree:", err)
			os.Exit(1)
		}

		commit := &core.CommitObject{
			RootTree: treeID,
			Parents:  parents,
			Author: core.Identity{
				Name:  "Fitfs User",
				Email: "user@example.com",
			},
			Timestamp: time.Now().UTC(),
			Message:   message,
		}

		commitID, err := store.Write(commit)
		if err != nil {
			fmt.Println("Error writing commit:", err)
			os.Exit(1)
		}

		// Write to HEAD
		if err := os.WriteFile(headPath, []byte(commitID.String()+"\n"), 0644); err != nil {
			fmt.Println("Error updating HEAD:", err)
		}

		fmt.Printf("[%s] %s\n", commitID.String()[:8], message)
	},
}

var logCmd = &cobra.Command{
	Use:   "log",
	Short: "Show commit logs",
	Run: func(cmd *cobra.Command, args []string) {
		store, _ := getFitfsDeps()
		headPath := filepath.Join(getWorkDir(), ".fitfs", "HEAD")
		headData, err := os.ReadFile(headPath)
		if err != nil || len(headData) == 0 {
			fmt.Println("No commits yet")
			return
		}

		currID, err := core.ParseID(string(bytes.TrimSpace(headData)))
		if err != nil {
			fmt.Println("Invalid HEAD reference:", err)
			os.Exit(1)
		}

		for {
			obj, err := store.Read(currID)
			if err != nil {
				fmt.Println("Error reading commit:", err)
				os.Exit(1)
			}

			commit, ok := obj.(*core.CommitObject)
			if !ok {
				fmt.Printf("Error: object %s is not a commit\n", currID.String())
				os.Exit(1)
			}

			fmt.Printf("commit %s\n", currID.String())
			fmt.Printf("Author: %s <%s>\n", commit.Author.Name, commit.Author.Email)
			fmt.Printf("Date:   %s\n\n", commit.Timestamp.Format(time.RFC1123Z))
			fmt.Printf("    %s\n\n", commit.Message)

			if len(commit.Parents) > 0 {
				currID = commit.Parents[0]
			} else {
				break
			}
		}
	},
}

var cloneCmd = &cobra.Command{
	Use:   "clone [source] [destination]",
	Short: "Create a lightweight worktree clone",
	Args:  cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		wm := core.NewWorktreeManager()
		if err := wm.Clone(args[0], args[1]); err != nil {
			fmt.Println("Clone failed:", err)
			os.Exit(1)
		}
		fmt.Printf("Successfully cloned %s to %s\n", args[0], args[1])
	},
}

var repackCmd = &cobra.Command{
	Use:   "repack",
	Short: "Pack loose objects for garbage collection",
	Run: func(cmd *cobra.Command, args []string) {
		store, _ := getFitfsDeps()
		if ls, ok := store.(*core.LooseObjectStore); ok {
			stats, err := ls.Repack(context.Background(), 0)
			if err != nil {
				fmt.Println("Repack failed:", err)
				os.Exit(1)
			}
			fmt.Printf("Repacked %d objects. Pruned %d loose files.\n", stats.ObjectsPacked, stats.ObjectsPruned)
			fmt.Printf("Bytes before: %d, Bytes after: %d\n", stats.BytesBefore, stats.BytesAfter)
		} else {
			fmt.Println("Repack not supported on this store type")
		}
	},
}

func dirSize(path string) (int64, error) {
	var size int64
	err := filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			size += info.Size()
		}
		return nil
	})
	return size, err
}

var infoCmd = &cobra.Command{
	Use:   "info",
	Short: "Provide detailed information about this fitfs directory",
	Run: func(cmd *cobra.Command, args []string) {
		wd := getWorkDir()
		fitfsDir := filepath.Join(wd, ".fitfs")
		if _, err := os.Stat(fitfsDir); os.IsNotExist(err) {
			fmt.Println("Not a fitfs repository")
			os.Exit(1)
		}

		// 1. Base vs Clone detection
		objectsDir := filepath.Join(fitfsDir, "objects")
		objInfo, err := os.Lstat(objectsDir)
		if err != nil {
			fmt.Println("Error reading objects dir:", err)
			os.Exit(1)
		}

		isClone := objInfo.Mode()&os.ModeSymlink != 0
		var basePath string
		if isClone {
			target, err := os.Readlink(objectsDir)
			if err == nil {
				basePath = filepath.Dir(target)   // Strip /.fitfs/objects to get to .fitfs, wait, it goes to base/.fitfs
				basePath = filepath.Dir(basePath) // Strip /.fitfs to get the repo root
			}
		}

		// 2. Modified Files Count
		_, idx := getFitfsDeps()
		status, err := idx.Status()
		if err != nil {
			fmt.Println("Error getting status:", err)
			os.Exit(1)
		}
		modifiedCount := len(status.Unstaged) + len(status.Untracked)

		// 3. Size computations
		logicalSize, _ := dirSize(wd)

		var realSize int64
		if isClone {
			// Real size of a clone:
			// Unmodified tracked files are COW clones = 0 physical cost.
			// Object store is a symlink = 0 physical cost.
			// Cost = size of all modified/untracked files + size of .fitfs excluding objects

			// .fitfs non-objects metadata
			filepath.Walk(fitfsDir, func(p string, info os.FileInfo, err error) error {
				if err != nil || info.IsDir() {
					return nil
				}
				// Don't traverse into objects dir
				if filepath.Base(p) == "objects" && (info.Mode()&os.ModeSymlink != 0) {
					return filepath.SkipDir
				}
				realSize += info.Size()
				return nil
			})

			// Modified files (Unstaged)
			for _, change := range status.Unstaged {
				if change.Change != core.Deleted {
					if info, err := os.Stat(filepath.Join(wd, change.Path)); err == nil && !info.IsDir() {
						realSize += info.Size()
					}
				}
			}

			// Untracked files
			for _, p := range status.Untracked {
				if info, err := os.Stat(filepath.Join(wd, p)); err == nil && !info.IsDir() {
					realSize += info.Size()
				}
			}

		} else {
			// Real size of base repository = Logical size
			realSize = logicalSize
		}

		// Formatting
		fmt.Println("Fitfs Directory Information:")
		fmt.Println("----------------------------")
		if isClone {
			fmt.Printf("Type:          Clone\n")
			fmt.Printf("Base Folder:   %s\n", basePath)
		} else {
			fmt.Printf("Type:          Base Repository\n")
		}

		fmt.Printf("Modified Files: %d\n", modifiedCount)
		fmt.Printf("Logical Size:   %d bytes\n", logicalSize)
		fmt.Printf("Real Size:      %d bytes\n", realSize)
	},
}

func init() {
	commitCmd.Flags().StringP("message", "m", "", "Commit message")
	stageCmd.Flags().BoolP("untracked", "u", false, "Recursively add only untracked files in the specified directories")

	rootCmd.AddCommand(initCmd)
	rootCmd.AddCommand(statusCmd)
	rootCmd.AddCommand(stageCmd)
	rootCmd.AddCommand(commitCmd)
	rootCmd.AddCommand(logCmd)
	rootCmd.AddCommand(cloneCmd)
	rootCmd.AddCommand(repackCmd)
	rootCmd.AddCommand(infoCmd)
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
