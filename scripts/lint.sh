#!/bin/sh
set -eu

unformatted="$(gofmt -l .)"
if [ -n "$unformatted" ]; then
	printf '%s\n' "Unformatted files:" "$unformatted"
	exit 1
fi

cache_root="${TMPDIR:-${TEMP:-/tmp}}/onlyseans-go-build"
mkdir -p "$cache_root"

set -- ./...
for module in ./tests/*/go.mod; do
	set -- "$@" "${module%/go.mod}/..."
done

GOCACHE="$cache_root" GOWORK="$(pwd)/tests/go.work" go vet "$@"
