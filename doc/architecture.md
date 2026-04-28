# fitfs Architecture Document

This document outlines the architecture and components of `fitfs`, a storage-optimized Git-style checkout filesystem.

## Overview

`fitfs` aims to provide near-zero-cost copies (lightweight clones) of a repository's working tree using hardlinks or reflinks, combined with content-addressable deduplication and delta compression for modifications.

## Components

### Core Types & Storage (Phase 1)
- **Objects**: Data is broken down into `Blob` (raw content or symlink targets), `Tree` (directory snapshots), `Commit` (named snapshots with lineage), and `Delta` (binary diffs). All are content-addressable by a SHA-256 ID.
- **ObjectStore**: Manages storage of serialized and zstd-compressed objects.
  - **Loose Objects**: Stored individually at `.fitfs/objects/loose/<first2_hex>/<remaining62_hex>`.
- **Symlink Support**: Symlinks are stored securely as Blobs containing the target path string, preserving the underlying file structure.

### Staging & Index (Phase 2)
- **Index**: A binary-persisted map of the staging area (`.fitfs/index`). It manages tracking modifications before they are committed.
  - **O(1) Rename Detection**: The index records inode numbers. If a file disappears from its expected path but its inode appears elsewhere, the index detects it as a `Rename` without needing to rehash file content.
  - **Binary Format**: The index layout consists of a fixed-width array of records (for `mmap` speed) followed by a string table for dynamic-length paths.

### Delta Engine (Phase 3)
- **Delta Engine**: Computes binary diffs (Insert and Copy operations) against ancestor objects. Implements a 90% threshold limit to prevent excessively large deltas.
- **Delta Chains**: Reads can traverse a chain of up to 50 delta objects before reaching a base `Blob`, reconstructing the file lazily upon checkout.

### Pack Files (Phase 4)
- **Packs (`.pack`) & Indices (`.idx`)**: Inspired by Git, loose objects are periodically bundled into compressed pack files to reduce inode overhead and improve sequential read speed.
  - The index file uses a 256-entry fan-out table for O(log N) lookup speeds.
  - `ObjectStore.Read()` falls back to binary-searching pack indices when a loose object is not found.
- **Garbage Collection (Repack)**: Safely walks all loose objects, appending them into a new pack file before pruning them.

### Core Checkout Engine & Lineage (Phase 5)
- **Parallel Materialization**: Checkouts compute a diff between the current working directory Index and the target `TreeObject`.
- **Atomic Decompression**: Required file materializations are performed in parallel, decompressing the objects from the `.fitfs/objects` store into a temporary `.fitfs/tmp/` location before atomically renaming them into the working directory. Unmodified files are left entirely untouched to preserve their original inodes.
- **Commit Lineage (`HEAD`)**: Introduces chronological lineage tracking. A `.fitfs/HEAD` pointer tracks the latest commit, binding new commits sequentially via `Parents` arrays and allowing full traversal via `fitfs log`.

### Lightweight Worktrees (Phase 6)
- **OS-Native COW Clones**: The `WorktreeManager` facilitates near-instant clones by structurally sharing the original `.fitfs/objects` store via a symlink, and using highly efficient OS-native Copy-on-Write abstractions (`unix.Clonefile` on macOS APFS, `unix.Ioctl` `FICLONE` on Linux Btrfs/XFS).
- **True Isolation**: Because block-level cloning is handled entirely by the host OS filesystem, cloned files instantly allocate distinct inodes while sharing physical data. If a user modifies the cloned file in-place, the OS perfectly handles the Copy-on-Write decoupling, safely isolating the original repository without any index manipulation tricks.

*(This document represents the finalized architecture for the initial fitfs implementation.)*
