#!/usr/bin/env sh
# Build versioned binaries and release tarballs for common platforms into dist/
# with a SHA-256 manifest of the current version's outputs.
# Usage: ./scripts/build.sh [version]
# Optional: INVC_SOURCE_URL=https://github.com/you/invc ./scripts/build.sh v0.1.0
set -eu
VER="${1:-dev}"
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
SRC="${INVC_SOURCE_URL:-https://github.com/OopsieLazy/invc}"
OUT="${INVC_DIST:-$ROOT/dist}"
mkdir -p "$OUT"
rm -f "$OUT/SHA256SUMS"
TARGETS="windows:amd64 windows:arm64 linux:amd64 linux:arm64 darwin:amd64 darwin:arm64"
CURRENT=""
for target in $TARGETS; do
  os="${target%%:*}"
  arch="${target##*:}"
  name="invc-$os-$arch"
  [ "$os" = "windows" ] && name="$name.exe"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" \
    go build -trimpath -ldflags "-s -w -X main.version=$VER -X main.sourceURL=$SRC" \
    -o "$OUT/$name" "$ROOT/cmd/invc"
  echo "built $OUT/$name"
  CURRENT="$CURRENT $name"
  if [ "$os" = "windows" ] && [ "$arch" = "amd64" ]; then
    # Windows GUI-subsystem build: no console window when the desktop shortcut runs it.
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" \
      go build -trimpath -ldflags "-s -w -H=windowsgui -X main.version=$VER -X main.sourceURL=$SRC" \
      -o "$OUT/invc-windows-amd64-desktop.exe" "$ROOT/cmd/invc"
    echo "built $OUT/invc-windows-amd64-desktop.exe"
    CURRENT="$CURRENT invc-windows-amd64-desktop.exe"
  fi
done

for target in $TARGETS; do
  os="${target%%:*}"
  arch="${target##*:}"
  name="invc-$os-$arch"
  inside="invc"
  if [ "$os" = "windows" ]; then name="$name.exe"; inside="invc.exe"; fi
  archive="invc-$VER-$os-$arch.tar.gz"
  stage="$OUT/.stage-$os-$arch"
  rm -rf "$stage" "$OUT/$archive"
  mkdir -p "$stage"
  cp "$OUT/$name" "$stage/$inside"
  if [ "$os" = "windows" ] && [ "$arch" = "amd64" ]; then
    cp "$OUT/invc-windows-amd64-desktop.exe" "$stage/invc-desktop.exe"
  fi
  for doc in README.md LICENSE MANUAL.md; do
    [ -f "$ROOT/$doc" ] && cp "$ROOT/$doc" "$stage/$doc"
  done
  [ -f "$ROOT/assets/icon.ico" ] && cp "$ROOT/assets/icon.ico" "$stage/invc.ico"
  [ -f "$ROOT/assets/icon-512.png" ] && cp "$ROOT/assets/icon-512.png" "$stage/invc.png"
  TARFILES="$inside README.md LICENSE MANUAL.md"
  if [ "$os" = "windows" ] && [ "$arch" = "amd64" ]; then TARFILES="$TARFILES invc-desktop.exe"; fi
  [ -f "$stage/invc.ico" ] && TARFILES="$TARFILES invc.ico"
  [ -f "$stage/invc.png" ] && TARFILES="$TARFILES invc.png"
  tar -czf "$OUT/$archive" -C "$stage" $TARFILES 2>/dev/null || \
    tar -czf "$OUT/$archive" -C "$stage" "$inside"
  rm -rf "$stage"
  echo "packaged $OUT/$archive"
  CURRENT="$CURRENT $archive"
done

manifest="$OUT/SHA256SUMS"
: > "$manifest"
for name in $(printf '%s\n' $CURRENT | sort -u); do
  if command -v sha256sum >/dev/null 2>&1; then
    (cd "$OUT" && sha256sum "$name") >> "$manifest"
  elif command -v shasum >/dev/null 2>&1; then
    (cd "$OUT" && shasum -a 256 "$name") >> "$manifest"
  fi
done
echo "version $VER; 6 binaries + 6 release tarballs; checksums in $OUT/SHA256SUMS (if a checksum tool exists)"
