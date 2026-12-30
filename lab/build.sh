#!/usr/bin/env bash
# Build the browser lab into a directory of static files.
#
#   lab/build.sh <output directory>
#
# The program in it is the command from this repository, compiled for js/wasm.
set -euo pipefail

out=${1:?name the output directory}
root=$(cd "$(dirname "$0")/.." && pwd)
mkdir -p "$out"
out=$(cd "$out" && pwd)

cp "$root"/lab/web/* "$out/"
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$out/"
chmod u+w "$out/wasm_exec.js"
(cd "$root" && GOOS=js GOARCH=wasm CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o "$out/tool.wasm" .)
