#!/bin/sh
# Build release files for every platform: scripts/build.sh VERSION
set -eu
version=${1:?usage: scripts/build.sh VERSION}
cd "$(dirname "$0")/.."
rm -rf dist
mkdir dist
for platform in darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64; do
  os=${platform%/*} arch=${platform#*/}
  stage=dist/$os-$arch
  mkdir "$stage"
  cp LICENSE README.md "$stage"
  name=silentdrop
  [ "$os" = windows ] && name=silentdrop.exe
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath \
    -ldflags "-s -w -X github.com/akram-jemal/silentdrop/v3/internal/cli.version=$version" -o "$stage/$name" .
  if [ "$os" = windows ]; then
    (cd "$stage" && zip -q "../silentdrop_${os}_$arch.zip" ./*)
  else
    tar -czf "dist/silentdrop_${os}_$arch.tar.gz" -C "$stage" silentdrop LICENSE README.md
  fi
  rm -r "$stage"
done
cd dist
if command -v sha256sum >/dev/null; then sha256sum silentdrop_* >checksums.txt; else shasum -a 256 silentdrop_* >checksums.txt; fi
cat checksums.txt
