#!/usr/bin/env bash
# Make the tree that is published as the catalog artifact.
#
#   stage.sh <new directory> <version> [webhook version]
#
# The version is vX.Y.Z, or "dev" for a sandbox. The webhook has the same
# version in a release; "dev" takes the latest released one.
#
# In the repository the webhook chart and the static-site library are symlinks,
# because each exists once. Flux leaves symlinks out of an artifact, so here
# they become files. The handbook is built into its chart, and the versions are
# filled in.
set -euo pipefail

out=${1:?name a new directory}
version=${2:?say which version: vX.Y.Z or dev}
webhook=${3:-$version}
root=$(cd "$(dirname "$0")/../.." && pwd)
name=$(basename "$root"/marketplace/repos/*)

chart_version=${version#v}
if [ "$version" = dev ]; then
  chart_version=0.0.0-dev
  webhook=${3:-$(git -C "$root" describe --tags --abbrev=0 --match 'v*')}
elif ! [[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "stage.sh: $version is not vX.Y.Z" >&2
  exit 2
fi
if [ -e "$out" ]; then
  echo "stage.sh: $out exists; name a new directory" >&2
  exit 2
fi

mkdir -p "$(dirname "$out")"
cp -RL "$root/marketplace/repos/$name" "$out"
packages=$(cd "$out/packages" && pwd)

(cd "$root/handbook" && go run . -out "$packages/apps/$name-handbook/site")

for chart in "$packages"/apps/*/Chart.yaml "$packages/system/$name-rd/Chart.yaml"; do
  sed -i.orig "s/^version: .*/version: $chart_version/" "$chart"
done
sed -i.orig -e "s/^version: .*/version: ${webhook#v}/" -e "s/^appVersion: .*/appVersion: \"$webhook\"/" \
  "$packages/system/$name-webhook/Chart.yaml"
sed -i.orig "s|^\(image: ghcr.io/.*\):dev\$|\1:$version|" "$packages/apps/$name-lab/values.yaml"
find "$packages" -name '*.orig' -delete

echo "$out: $name $version, webhook $webhook"
