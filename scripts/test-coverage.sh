#!/bin/sh
set -eu

workdir=.cover
profile="$workdir/cover.out"

case "${1:-}" in
    ""|--html|--coveralls) ;;
    *)
        echo "Usage: $0 [--html|--coveralls]" >&2
        exit 1
        ;;
esac

mkdir -p "$workdir"
go test -covermode=count -coverpkg=./... -coverprofile="$profile" ./...

case "${1:-}" in
    "") go tool cover -func="$profile" ;;
    --html) go tool cover -html="$profile" -o "$workdir/cover.html" ;;
    --coveralls) goveralls -coverprofile="$profile" ;;
esac
