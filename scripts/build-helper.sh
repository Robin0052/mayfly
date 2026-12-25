#!/bin/sh
# Rebuild the static sandbox init helper for amd64 and arm64 from helper/init.c.
# The prebuilt binaries are checked into internal/sandbox/embed and embedded
# into the mayfly binary with go:embed.
#
# Requires a C compiler able to link static Linux/musl binaries. Zig is the
# easiest cross-platform option:  ZIG=/path/to/zig ./scripts/build-helper.sh
set -eu

cd "$(dirname "$0")/.."
OUT=internal/sandbox/embed
mkdir -p "$OUT"

CC_AMD64=${CC_AMD64:-}
CC_ARM64=${CC_ARM64:-}
if [ -n "${ZIG:-}" ]; then
  CC_AMD64=${CC_AMD64:-"$ZIG cc -target x86_64-linux-musl"}
  CC_ARM64=${CC_ARM64:-"$ZIG cc -target aarch64-linux-musl"}
fi
if [ -z "$CC_AMD64" ]; then
  if command -v musl-gcc >/dev/null 2>&1; then
    CC_AMD64="musl-gcc"
  elif command -v zig >/dev/null 2>&1; then
    CC_AMD64="zig cc -target x86_64-linux-musl"
  else
    echo "error: no static C compiler found; set ZIG=/path/to/zig or CC_AMD64/CC_ARM64" >&2
    exit 1
  fi
fi
if [ -z "$CC_ARM64" ]; then
  if command -v aarch64-linux-musl-gcc >/dev/null 2>&1; then
    CC_ARM64="aarch64-linux-musl-gcc"
  elif command -v zig >/dev/null 2>&1; then
    CC_ARM64="zig cc -target aarch64-linux-musl"
  else
    echo "warning: no arm64 static compiler found; keeping existing mayfly-init-arm64" >&2
    CC_ARM64=""
  fi
fi

CFLAGS="-static -Os -s -Wall -Wextra"
echo "+ $CC_AMD64 $CFLAGS -o $OUT/mayfly-init-amd64 helper/init.c"
$CC_AMD64 $CFLAGS -o "$OUT/mayfly-init-amd64" helper/init.c
if [ -n "$CC_ARM64" ]; then
  echo "+ $CC_ARM64 $CFLAGS -o $OUT/mayfly-init-arm64 helper/init.c"
  $CC_ARM64 $CFLAGS -o "$OUT/mayfly-init-arm64" helper/init.c
fi
ls -l "$OUT"
