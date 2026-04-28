# fitfs Technical Specification

## Overview
`fitfs` is an experimental version-control and filesystem utility designed to optimize local clones, leveraging modern filesystem primitives and compression techniques to achieve near-zero-cost operations. It combines the fundamental concepts of Git with OS-native block-level cloning to isolate lightweight worktrees instantly.

## 1. Storage Backend (`.fitfs/objects`)
### Content-Addressable Store
All data within `fitfs` is stored in `.fitfs/objects` using SHA-256 content-addressable identifiers.
- **Loose Objects**: Stored individually using their 64-character SHA-256 hexadecimal hash. For filesystem efficiency, they are bucketed by the first two characters (e.g. `.fitfs/objects/loose/a1/b2c3d4...`).
- **Compression**: Every object is serialized and then aggressively compressed using `zstd`. This achieves high compression ratios (up to 300x for highly compressible data) while maintaining fast decompression speeds required for instant checkouts.

### Object Types
1. **Blob**: Raw file contents or symlink targets.
2. **Tree**: A directory listing consisting of `Path`, `Mode`, and `BlobID` / `TreeID`.
3. **Commit**: A snapshot linking to a root `Tree`, containing `Author`, `Timestamp`, `Message`, and a `Parents` array mapping back to previous commit IDs.

## 2. Staging Index (`.fitfs/index`)
The index is a binary-persisted mapping of the current working directory's staged state.

### Serialization Format
To ensure extremely fast loads and potential `mmap` compatibility, the index uses a highly structured binary format:
- **Header**: Magic string `FIDX` followed by a Version integer (currently `2`).
- **Count**: Number of tracked files.
- **Fixed-width Entries Array**: An array of `indexDiskEntry` structs containing:
  - `PathHash` (SHA-256 hash of the relative path, for sorting/O(log N) lookups).
  - `BlobID` (SHA-256 of the staged blob).
  - File Metadata: `Inode`, `Size`, `MtimeNs`, `Mode`.
  - `PathOffset` & `PathLength` (Pointers into the string table).
- **String Table**: Contiguous block of path strings.
- **Checksum**: A SHA-256 checksum appended at the tail to prevent data corruption.

## 3. Operations

### Staging (`fitfs stage`)
Computes the SHA-256 hash of file contents, writes the zstd-compressed blobs to the ObjectStore, and updates the MemoryIndex with the new `BlobID` and file system metadata (Mtime, Size, Inode). Supports directory recursion and `--untracked` filtering.

### Committing (`fitfs commit`)
Reads the latest commit from `.fitfs/HEAD`, serializes the Index into a `Tree` hierarchy within the ObjectStore, creates a `Commit` object pointing to the root tree with the `HEAD` commit mapped as its parent, and then updates `.fitfs/HEAD` to the new commit ID.

### Cloning (`fitfs clone`)
Creates an instant, lightweight worktree separated from the original:
1. **Object Sharing**: Symlinks `.fitfs/objects` in the clone to the source repository.
2. **Copy-on-Write (COW)**: Uses OS-native block-level cloning (`clonefile` on macOS APFS, `FICLONE` ioctl on Linux Btrfs/XFS) to instantly map physical file blocks into the new workspace without copying data. Because the OS tracks the block mappings natively, in-place edits in the cloned files trigger an automatic block duplication, perfectly isolating the clone from the original workspace.

### Pack and Repack (`fitfs repack`)
Consolidates thousands of individual loose objects into a single contiguous `.pack` file, accompanied by a `.idx` file using a 256-bucket fan-out table for $O(\log N)$ binary searching. This drastically reduces inode exhaustion and accelerates sequential reads.
