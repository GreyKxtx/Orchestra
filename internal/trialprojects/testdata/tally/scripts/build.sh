#!/bin/sh
# Builds tally for every system into dist/.
set -eu

version=${1:?usage: build.sh VERSION}
mkdir -p dist
for target in linux/amd64 linux/arm64 darwin/arm64 windows/amd64; do
	os=${target%/*}
	arch=${target#*/}
	name="tally-$version-$os-$arch"
	[ "$os" = windows ] && name="$name.exe"
	CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.version=$version" -o "dist/$name" .
done
(cd dist && sha256sum tally-* > SHA256SUMS)
