#!/bin/bash

# Run `go tool dist list` to list supported Go targets.

os_archs=(
    linux/amd64
    plan9/amd64
    darwin/arm64
)

os_archs_64=()
status=0

buildTime=$(date +'%Y-%m-%dT%T') || exit 1
sha1ver=$(git rev-parse HEAD) || exit 1

for os_arch in "${os_archs[@]}"
do
    goos=${os_arch%/*}
    goarch=${os_arch#*/}
    build_dir="./bin/${goos}/${goarch}"
    if mkdir -p "$build_dir" &&
        GOOS="$goos" GOARCH="$goarch" go build -ldflags "-X main.sha1ver=${sha1ver} -X main.buildTime=${buildTime}" -o "$build_dir/9ofm" .
    then
        os_archs_64+=("$os_arch")
    else
        printf 'Build failed for %s\n' "$os_arch" >&2
        status=1
    fi
done

echo "64-bit:"
for os_arch in "${os_archs_64[@]}"
do
    printf "\t%s\n" "${os_arch}"
done
echo
exit "$status"
