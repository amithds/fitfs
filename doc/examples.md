# fitfs Examples

This document demonstrates common usage scenarios for `fitfs`.

## Scenario 1: Setting up a repository and making a commit

1. Create a directory and initialize it:
   ```bash
   mkdir my-project
   cd my-project
   fitfs init
   ```

2. Create some files:
   ```bash
   echo "package main" > main.go
   echo "# Notes" > README.md
   ```

3. See the status:
   ```bash
   fitfs status
   # Output:
   # Untracked files:
   #   main.go
   #   README.md
   ```

4. Stage all files recursively and commit:
   ```bash
   fitfs stage .
   fitfs commit -m "Initial commit"
   # Output:
   # [a1b2c3d4] Initial commit
   ```

5. View the repository history:
   ```bash
   fitfs log
   # Output:
   # commit a1b2c3d4e5f6...
   # Author: ...
   # Date: ...
   #
   #     Initial commit
   ```

## Scenario 2: Instant OS-Native COW Clones

If you need a second copy of `my-project` to try a quick experiment, `fitfs` makes it instantaneous and zero-cost using OS-native Copy-on-Write (e.g. APFS clonefile).

1. Clone the project:
   ```bash
   fitfs clone ./my-project ./my-project-experiment
   ```
   *The command completes immediately.*

2. Verify the new worktree:
   ```bash
   cd my-project-experiment
   ls -la
   ```
   You will see all files are identical, but no underlying disk space was consumed. The `.fitfs/objects` folder in the clone is a symlink back to the original repository.

3. Make experimental changes:
   Because `fitfs` uses native COW cloning, modifying a file automatically isolates the changes without altering the original repository!
   ```bash
   echo "import fmt" >> main.go
   fitfs status
   # Output:
   # Changes not staged for commit:
   #   modified: main.go
   ```

## Scenario 3: Repacking for Optimization

After thousands of edits and stages, you will have many loose objects. Compress them into a packfile:

```bash
fitfs repack
# Output:
# Repacked 1500 objects. Pruned 1500 loose files.
# Bytes before: 850000, Bytes after: 600000
```
