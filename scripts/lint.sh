#!/bin/sh
set -eu

unformatted="$(gofmt -l .)"
if [ -n "$unformatted" ]; then
	printf '%s\n' "Unformatted files:" "$unformatted"
	exit 1
fi

cache_root="${TMPDIR:-${TEMP:-/tmp}}/onlyseans-go-build"
mkdir -p "$cache_root"

GOCACHE="$cache_root" go vet ./...
