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


package tests

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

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

func runCmd(t *testing.T, binPath string, dir string, args ...string) (string, time.Duration, int64) {
	cmd := exec.Command(binPath, args...)
	cmd.Dir = dir

	var outBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &outBuf

	start := time.Now()
	err := cmd.Run()
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("Command '%s %v' failed: %v\nOutput: %s", binPath, args, err, outBuf.String())
	}

	var maxRss int64
	if sysUsage, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage); ok {
		maxRss = sysUsage.Maxrss
	}

	return outBuf.String(), elapsed, maxRss
}

func TestE2E_Fitfs(t *testing.T) {
	// 1. Build the binary
	buildDir := t.TempDir()
	binPath := filepath.Join(buildDir, "fitfs")
	cmd := exec.Command("go", "build", "-o", binPath, "../cmd/fitfs/main.go")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to build binary: %v\n%s", err, out)
	}

	// 2. Setup workspaces
	workspaceDir := t.TempDir()

	t.Logf("--- Telemetry Report for fitfs ---")

	// 3. Init
	_, tInit, rssInit := runCmd(t, binPath, workspaceDir, "init")
	t.Logf("[init] Time: %v, MaxRSS: %d bytes", tInit, rssInit)

	// Verify .fitfs exists
	if _, err := os.Stat(filepath.Join(workspaceDir, ".fitfs")); os.IsNotExist(err) {
		t.Fatalf(".fitfs directory not created")
	}

	// 4. Generate Test Data
	// Create ~5MB of test data across multiple files
	for i := 0; i < 50; i++ {
		data := make([]byte, 100*1024) // 100KB per file
		for j := range data {
			data[j] = byte((i + j) % 256) // compressible data
		}
		err := os.WriteFile(filepath.Join(workspaceDir, fmt.Sprintf("file_%d.dat", i)), data, 0644)
		if err != nil {
			t.Fatalf("Failed to generate test data: %v", err)
		}
	}

	rawSize, _ := dirSize(workspaceDir)
	t.Logf("[data_gen] Pre-fitfs Disk Space: %d bytes", rawSize)

	// 5. Stage all files
	_, tStage, rssStage := runCmd(t, binPath, workspaceDir, "stage", ".")
	t.Logf("[stage] Time: %v, MaxRSS: %d bytes", tStage, rssStage)

	// 6. Commit
	_, tCommit, rssCommit := runCmd(t, binPath, workspaceDir, "commit", "-m", "Initial commit")
	t.Logf("[commit] Time: %v, MaxRSS: %d bytes", tCommit, rssCommit)

	postSize, _ := dirSize(filepath.Join(workspaceDir, ".fitfs", "objects"))
	t.Logf("[storage] Post-commit objects disk space: %d bytes (Compression ratio: %.2fx)", postSize, float64(rawSize)/float64(postSize))

	// 6.5. Log
	logOut, tLog, rssLog := runCmd(t, binPath, workspaceDir, "log")
	t.Logf("[log] Time: %v, MaxRSS: %d bytes", tLog, rssLog)
	if len(logOut) == 0 {
		t.Fatalf("fitfs log returned empty output")
	}
	t.Logf("Log output:\n%s", logOut)

	// 7. Clone (Lightweight Worktree)
	cloneDir := filepath.Join(t.TempDir(), "clone")
	_, tClone, rssClone := runCmd(t, binPath, workspaceDir, "clone", ".", cloneDir)
	t.Logf("[clone] Time: %v, MaxRSS: %d bytes", tClone, rssClone)

	// Measure clone size (should be near zero because it uses OS-native COW clones and symlinked objects)
	// We count physical distinct inodes if possible, or just note that dirSize doesn't double count if we check inodes,
	// but dirSize() logically counts bytes. Let's look at the clone's object store size.
	cloneObjInfo, err := os.Lstat(filepath.Join(cloneDir, ".fitfs", "objects"))
	if err != nil {
		t.Fatalf("clone objects dir missing")
	}
	if cloneObjInfo.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("clone .fitfs/objects is not a symlink")
	}

	t.Logf("[clone] Successfully verified .fitfs/objects is a symlink")

	// 8. Repack
	_, tRepack, rssRepack := runCmd(t, binPath, workspaceDir, "repack")
	t.Logf("[repack] Time: %v, MaxRSS: %d bytes", tRepack, rssRepack)

	repackSize, _ := dirSize(filepath.Join(workspaceDir, ".fitfs", "objects"))
	t.Logf("[storage] Post-repack objects disk space: %d bytes", repackSize)

	// 9. Info Command Verification
	infoOutBase, _, _ := runCmd(t, binPath, workspaceDir, "info")
	t.Logf("[info base] Output:\n%s", infoOutBase)

	infoOutClone, _, _ := runCmd(t, binPath, cloneDir, "info")
	t.Logf("[info clone] Output:\n%s", infoOutClone)
}
