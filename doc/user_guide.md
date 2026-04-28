# fitfs User Guide

`fitfs` is a storage-optimized Git-style checkout filesystem. It is designed to provide near-zero-cost copies (lightweight clones) of a repository's working tree using hardlinks, combined with extreme storage efficiency via content-addressable deduplication and zstd-compressed blobs.

## Core Concepts

- **Objects**: Data is broken down into blobs, trees, and commits. Everything is hashed with SHA-256 and compressed.
- **Index**: The staging area where you record changes before committing them.
- **Pack Files**: Instead of storing millions of tiny files, `fitfs` packs them into `.pack` files for fast sequential reads.
- **Lightweight Worktrees**: `fitfs` allows you to instantly clone a repository on the same machine. This shares the entire `.fitfs/objects` directory and uses OS-native Copy-on-Write (e.g. `clonefile`) to populate your workspace instantly with zero extra disk space usage.

## Basic Workflow

1. **Initialize** a repository:
   ```bash
   fitfs init
   ```
   This creates a `.fitfs` directory containing your object store and index.

2. **Check Status**:
   ```bash
   fitfs status
   ```
   View untracked files, or modified files that are waiting to be staged.

3. **Stage Changes**:
   ```bash
   fitfs stage <file_or_directory>
   # Example: stage all files recursively
   fitfs stage .
   # Example: stage only untracked files
   fitfs stage --untracked .
   ```
   Add files to the index. `fitfs` hashes the file, compresses it, and saves it in the object store.

4. **Commit**:
   ```bash
   fitfs commit -m "My first commit"
   ```
   Takes the current index, creates a Tree object representing the directory structure, and links it to a Commit object with parent lineage.

5. **View History**:
   ```bash
   fitfs log
   ```
   Recursively traverse the parent lineage to view the commit history.

## Maintenance

- **Garbage Collection (Repack)**:
  Over time, staging files creates many loose objects.
  ```bash
  fitfs repack
  ```
  This gathers all loose objects, packages them tightly into a single `.pack` file with an O(log N) `.idx` file, and deletes the loose files to save disk space and inodes.
