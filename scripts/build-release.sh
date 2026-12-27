#!/usr/bin/env bash
set -euo pipefail

VERSION="${1:-1.0.0}"
OUT_DIR="dist/v${VERSION}"
mkdir -p "${OUT_DIR}"

platforms=(
  "darwin/arm64"
  "darwin/amd64"
  "linux/amd64"
  "linux/arm64"
  "windows/amd64"
)

for p in "${platforms[@]}"; do
  GOOS="${p%/*}"
  GOARCH="${p#*/}"
  ext=""
  if [ "${GOOS}" = "windows" ]; then
    ext=".exe"
  fi
  bin_name="ojas-${GOOS}-${GOARCH}${ext}"
  echo "Building ${bin_name}..."
  CGO_ENABLED=0 GOOS="${GOOS}" GOARCH="${GOARCH}" go build -trimpath -ldflags="-s -w" -o "${OUT_DIR}/${bin_name}" ./cmd/ojas
done

(
  cd "${OUT_DIR}"
  shasum -a 256 ojas-* > checksums.txt
)
echo "Release artifacts written to ${OUT_DIR}"
