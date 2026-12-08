#!/bin/sh
# compares gopls-tint semtok output for each sample with its golden file; -update rewrites the goldens
set -eu
cd "$(dirname "$0")"

gopls="${GOPLS:-$(go env GOPATH)/bin/gopls-tint}"
status=0
for f in */*.go; do
	got=$("$gopls" semtok "$f")
	if [ "${1:-}" = "-update" ]; then
		printf '%s\n' "$got" > "$f.golden"
	elif ! printf '%s\n' "$got" | diff -u "$f.golden" -; then
		status=1
	fi
done
exit $status
