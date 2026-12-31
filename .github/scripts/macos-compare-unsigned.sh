#!/bin/bash
# Compares two macOS binaries with their code signatures removed.
#
# A published Mac binary is the reproducible build plus Apple's signature,
# so it can no longer equal a rebuild byte for byte. What must still hold is
# that, once codesign --remove-signature has run on both, they are byte for
# byte identical except the vmsize field (8 bytes) of the __LINKEDIT
# segment command, which removing a signature does not put back
# (tools/machocmp says why and checks it). Any other difference fails. A
# binary with no signature at all (an Intel build straight from the Go
# linker) is compared as it is. Runs only on macOS, where codesign is, from
# the repository root, with Go on the PATH.
#
# Usage: macos-compare-unsigned.sh <binary> <binary>
set -euo pipefail
[ "$#" -eq 2 ] || { echo "usage: $0 <binary> <binary>" >&2; exit 2; }
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# unsigned copies $1 to $2, removes its signature if it has one, and prints
# the SHA-256 of the result.
unsigned() {
  cp "$1" "$2"
  if codesign --display "$2" >/dev/null 2>&1; then
    codesign --remove-signature "$2"
  fi
  shasum -a 256 "$2" | cut -d' ' -f1
}

a=$(unsigned "$1" "$work/a")
b=$(unsigned "$2" "$work/b")
echo "$1 without its signature: $a"
echo "$2 without its signature: $b"
go run ./tools/machocmp "$work/a" "$work/b"
