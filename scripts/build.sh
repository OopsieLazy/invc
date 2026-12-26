#!/usr/bin/env sh
# Build versioned binaries for common platforms into dist/ with SHA-256 sums.
# Usage: ./scripts/build.sh [version]
# Optional: INVC_SOURCE_URL=https://github.com/you/invc ./scripts/build.sh v0.1.0
set -eu
VER="${1:-dev}"
SRC="${INVC_SOURCE_URL:-https://github.com/OopsieLazy/invc}"
OUT="${INVC_DIST:-dist}"
mkdir -p "$OUT"
rm -f "$OUT/SHA256SUMS"
for target in \
  "windows amd64" "windows arm64" \
  "linux amd64" "linux arm64" \
  "darwin amd64" "darwin arm64"
do
  set -- $target
  os="$1"; arch="$2"
  name="invc-$os-$arch"
  [ "$os" = "windows" ] && name="$name.exe"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" \
    go build -trimpath -ldflags "-s -w -X main.version=$VER -X main.sourceURL=$SRC" \
    -o "$OUT/$name" ./cmd/invc
  echo "built $OUT/$name"
done
if command -v sha256sum >/dev/null 2>&1; then
  (cd "$OUT" && sha256sum invc-* > SHA256SUMS)
elif command -v shasum >/dev/null 2>&1; then
  (cd "$OUT" && shasum -a 256 invc-* > SHA256SUMS)
fi
echo "version $VER; checksums in $OUT/SHA256SUMS (if a checksum tool exists)"
