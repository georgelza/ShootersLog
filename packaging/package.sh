#!/bin/sh
# Packages the built platform binaries into logbook/deploy: one unpacked folder and one .zip per
# platform, each holding the app, README.md, logbook.md, License.md and the default config.json.
set -eu
HERE="$(cd "$(dirname "$0")/.." && pwd)"
APP="$HERE/app"
BIN="$APP/build/bin"
OUT="$HERE/deploy"
TMP="$(mktemp -d "${TMPDIR:-/tmp}/shotlog-deploy.XXXXXX")"
trap 'rm -rf "$TMP"' EXIT

mkdir -p "$OUT"
DEFAULT_CFG="$TMP/config.json"
(cd "$APP" && go run ./cmd/shotlog defaults) > "$DEFAULT_CFG"

# stage <name> <binary-kind>: builds one platform's package folder under $TMP/<name>
stage() {
	name="$1"
	kind="$2"
	dir="$TMP/$name"
	mkdir -p "$dir"
	case "$kind" in
	macos)
		cp -Rp "$BIN/shotlog.app" "$dir/shotlog.app"
		;;
	windows)
		cp "$BIN/shotlog.exe" "$dir/shotlog.exe"
		chmod 0755 "$dir/shotlog.exe"
		;;
	linux)
		cp "$BIN/shotlog" "$dir/shotlog"
		chmod 0755 "$dir/shotlog"
		;;
	esac
	cp "$HERE/License.md" "$HERE/logbook.md" "$HERE/README.md" "$dir/"
	cp "$DEFAULT_CFG" "$dir/config.json"
	rm -rf "$OUT/$name"
	cp -Rp "$dir" "$OUT/$name"
	rm -f "$OUT/$name.zip"
	(cd "$dir" && zip -q -r -y "$OUT/$name.zip" . -x '.*' -x '*/.*')
	echo "packaged $name ($(du -sh "$OUT/$name.zip" | cut -f1))"
}

missing=""
[ -d "$BIN/shotlog.app" ] || missing="$missing macos-arm64(shotlog.app)"
[ -f "$BIN/shotlog.exe" ] || missing="$missing windows-amd64(shotlog.exe)"
[ -f "$BIN/shotlog" ] || missing="$missing linux-amd64(shotlog)"
if [ -n "$missing" ]; then
	echo "package.sh: missing build(s):$missing" >&2
	echo "build them first: make arm64 linux win" >&2
	exit 1
fi

stage shotlog-macos-arm64 macos
stage shotlog-windows-amd64 windows
stage shotlog-linux-amd64 linux

cp "$HERE/packaging/DEPLOY.md" "$OUT/README.md"
(cd "$OUT" && shasum -a 256 shotlog-*.zip > SHA256SUMS 2>/dev/null || sha256sum shotlog-*.zip > SHA256SUMS)
echo "deployment packages in $OUT:"
ls -1 "$OUT" | sed 's/^/  /'
