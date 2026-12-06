#!/usr/bin/env bash
#
# Build the `solco-git` command line tool (cmd/solco-git) as a universal macOS
# binary. `mygo build` ships resources/darwin/ as Contents/Resources, which is
# where the app's Install Command Line Tool… finds it.
#
#   scripts/build-cli.sh [output path] [version]
#
# Defaults: resources/darwin/solco-git, and the version in mygo.config.ts.
set -euo pipefail

HERE="$(cd "$(dirname "$0")/.." && pwd)"
OUT="${1:-$HERE/resources/darwin/solco-git}"
VERSION="${2:-$(sed -n 's/.*version: "\([^"]*\)".*/\1/p' "$HERE/mygo.config.ts" | head -1)}"
[[ -n "$VERSION" ]] || { echo "build-cli.sh: cannot read the version from mygo.config.ts" >&2; exit 1; }
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

for arch in arm64 amd64; do
  (cd "$HERE" && GOTOOLCHAIN=auto CGO_ENABLED=0 GOOS=darwin GOARCH="$arch" \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$TMP/solco-git-$arch" ./cmd/solco-git)
done
mkdir -p "$(dirname "$OUT")"
lipo -create -output "$OUT" "$TMP/solco-git-arm64" "$TMP/solco-git-amd64"
chmod +x "$OUT"
