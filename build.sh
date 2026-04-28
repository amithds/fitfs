#!/bin/bash

# Exit on error
set -e

# Define directories
PROJECT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BIN_DIR="${PROJECT_ROOT}/bin"
CMD_DIR="${PROJECT_ROOT}/cmd/fitfs"

echo "Building fitfs..."

# Create bin directory if it doesn't exist
mkdir -p "${BIN_DIR}"

# Build the binary
cd "${CMD_DIR}"
go build -o "${BIN_DIR}/fitfs" main.go

echo "Generating build information..."
cd "${PROJECT_ROOT}"

# Collect Git information
GIT_BRANCH=$(git rev-parse --abbrev-ref HEAD 2>/dev/null || echo "unknown")
GIT_COMMIT=$(git rev-parse HEAD 2>/dev/null || echo "unknown")
GIT_STATUS=$(git status --porcelain 2>/dev/null || echo "unknown")

# Write to build_info.txt
BUILD_INFO_FILE="${BIN_DIR}/build_info.txt"
{
  echo "Build Timestamp: $(date -u +"%Y-%m-%dT%H:%M:%SZ")"
  echo "Git Branch: ${GIT_BRANCH}"
  echo "Git Commit: ${GIT_COMMIT}"
  echo "Tree Status:"
  if [ -z "${GIT_STATUS}" ]; then
    echo "  Clean"
  else
    echo "  Modified Files Present:"
    echo "${GIT_STATUS}" | sed 's/^/    /'
  fi
} > "${BUILD_INFO_FILE}"

echo "Build successful! Binary placed in ${BIN_DIR}/fitfs"
echo "Build info placed in ${BUILD_INFO_FILE}"
