#!/usr/bin/env bash
# Build cozypkg at a pinned commit of Cozystack into a directory.
#
#   tools/install-cozypkg.sh <directory>
#
# The released binaries have no "validate" yet, and "go install" refuses the
# module because of the replace directives in its go.mod.
set -euo pipefail

commit=ff52aeb44e54d5e851ca18a343e7b66a15c9e571
bin=${1:?name the directory for the binary}
mkdir -p "$bin"
bin=$(cd "$bin" && pwd)
src=$(mktemp -d)
trap 'rm -rf "$src"' EXIT

git clone --quiet --filter=blob:none --no-checkout https://github.com/cozystack/cozystack.git "$src"
git -C "$src" checkout --quiet "$commit"
(cd "$src" && go build -o "$bin/cozypkg" ./cmd/cozypkg)
"$bin/cozypkg" validate --help > /dev/null
