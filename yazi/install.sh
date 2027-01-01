#!/bin/sh
# builds gopls-tint-preview next to gopls-tint and links the yazi plugin into yazi's config
set -eu
cd "$(dirname "$0")"

bin="$(go env GOPATH)/bin"
if [ ! -x "$bin/gopls-tint" ]; then
	echo "no $bin/gopls-tint: run gopls/install.sh first" >&2
	exit 1
fi
if [ -x "$bin/gopls-tint-preview" ]; then
	"$bin/gopls-tint-preview" stop > /dev/null
fi
go build -ldflags "-X main.goDir=$(go env GOROOT)/bin" -o "$bin/gopls-tint-preview" ./gopls-tint-preview

config="${YAZI_CONFIG_HOME:-$HOME/.config/yazi}"
mkdir -p "$config/plugins"
ln -sfn "$PWD/gopls-tint.yazi" "$config/plugins/gopls-tint.yazi"
ln -sfn "$PWD/numbered-code.yazi" "$config/plugins/numbered-code.yazi"
if command -v bat > /dev/null; then
	themes="$(bat --config-dir)/themes"
	mkdir -p "$themes"
	ln -sfn "$PWD/darcula.tmTheme" "$themes/darcula.tmTheme"
	bat cache --build > /dev/null
	echo "bat theme: $themes/darcula.tmTheme"
fi

echo "installed: $bin/gopls-tint-preview"
echo "linked:    $config/plugins/gopls-tint.yazi and numbered-code.yazi"
