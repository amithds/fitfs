# fitfs

`fitfs` is a storage-optimized Git-style checkout filesystem.

## External Toolchains and Libraries

This project uses the following external toolchains and libraries:

- **Toolchain:** [Go](https://golang.org/) (installed via Homebrew)
- **Library:** [github.com/klauspost/compress](https://github.com/klauspost/compress) - Used for high-performance `zstd` compression as mandated by the `fitfs` spec for compressing object blobs.
- **Library:** [github.com/spf13/cobra](https://github.com/spf13/cobra) - Used for building the CLI interface (to be implemented in Phase 7).

## Building `fitfs`

To build the `fitfs` executable, run the provided build script. This will compile the binary, place it into the `bin/` directory, and generate a `build_info.txt` file containing the precise Git branch, commit, and tree status used for the build:

```sh
./build.sh
```

Alternatively, you can build it manually using the Go compiler:
```sh
go build -o fitfs cmd/fitfs/main.go
```

## Testing

To validate `fitfs` and ensure all components are functioning correctly, you should run both the unit tests and the comprehensive end-to-end (E2E) test suite.

Run all tests across the entire project (with race detector enabled):
```sh
go test -v -race ./...
```

If you specifically want to run the End-to-End telemetry tests that validate all CLI commands in sequence (`init`, `stage`, `commit`, `log`, `clone`, `repack`, `info`), you can run:
```sh
go test -v ./tests/e2e_test.go
```
