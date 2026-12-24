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
  name=lynceus
  [ "$os" = windows ] && name=lynceus.exe
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath \
    -ldflags "-s -w -X github.com/akram-jemal/lynceus/internal/cli.version=$version" -o "$stage/$name" .
  if [ "$os" = windows ]; then
    (cd "$stage" && zip -q "../lynceus_${os}_$arch.zip" ./*)
  else
    tar -czf "dist/lynceus_${os}_$arch.tar.gz" -C "$stage" lynceus LICENSE README.md
  fi
  rm -r "$stage"
done
cd dist
if command -v sha256sum >/dev/null; then sha256sum lynceus_* >checksums.txt; else shasum -a 256 lynceus_* >checksums.txt; fi
cat checksums.txt
