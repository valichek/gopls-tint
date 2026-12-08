#!/bin/sh
# builds gopls at the tag in VERSION with the patches in this directory; OUT, GOOS and GOARCH override the target
set -eu

here=$(cd "$(dirname "$0")" && pwd)
version=$(cat "$here/VERSION")
src="${XDG_CACHE_HOME:-$HOME/.cache}/gopls-tint/tools-${version#gopls/}"
out="${OUT:-$(go env GOPATH)/bin/gopls-tint}"

if [ ! -d "$src/.git" ]; then
	git -c advice.detachedHead=false clone --quiet --depth 1 --branch "$version" https://go.googlesource.com/tools "$src"
fi
git -C "$src" reset --quiet --hard
git -C "$src" clean --quiet -fd
git -C "$src" apply "$here"/*.patch

(cd "$src/gopls" && go build -trimpath -o "$out" .)
echo "built $out"
echo "VS Code: \"go.alternateTools\": { \"gopls\": \"$out\" }"
echo "Zed: \"lsp\": { \"gopls\": { \"binary\": { \"path\": \"$out\" } } }"
