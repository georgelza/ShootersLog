#!/bin/sh
# Packages the built platform binaries into deploy/: one unpacked folder and one .zip per
# platform, each holding the app, README.md, Getting_started.md, logbook.md, License.md and the default config.json.
set -eu
HERE="$(cd "$(dirname "$0")/.." && pwd)"
APP="$HERE/app"
BIN="$APP/build/bin"
OUT="$HERE/deploy"
TMP="$(mktemp -d "${TMPDIR:-/tmp}/shooterslog-deploy.XXXXXX")"
trap 'rm -rf "$TMP"' EXIT

# The package names carry the version: shooterslog-<platform>-<arch>-<version>.zip. `make deploy`
# passes VERSION through; running package.sh directly reads the default from the Makefile.
VERSION="${VERSION:-$(sed -n 's/^VERSION[[:space:]]*?=[[:space:]]*//p' "$HERE/Makefile" | head -n 1 | tr -d '[:space:]')}"
if [ -z "$VERSION" ]; then
	echo "package.sh: VERSION is not set and could not be read from Makefile" >&2
	exit 1
fi

mkdir -p "$OUT"
# deploy/ is generated: drop the previous platform packages so old version names do not pile up.
for plat in macos-arm64 windows-amd64 linux-amd64; do
	rm -rf "$OUT/shooterslog-$plat" "$OUT/shooterslog-$plat.zip" "$OUT/shooterslog-$plat"-*
done
DEFAULT_CFG="$TMP/config.json"
(cd "$APP" && go run ./cmd/shooterslog defaults) > "$DEFAULT_CFG"

# stage <name> <binary-kind>: builds one platform's package folder under $TMP/<name>
stage() {
	name="$1"
	kind="$2"
	dir="$TMP/$name"
	mkdir -p "$dir"
	case "$kind" in
	macos)
		cp -Rp "$BIN/shooterslog.app" "$dir/shooterslog.app"
		;;
	windows)
		cp "$BIN/shooterslog.exe" "$dir/shooterslog.exe"
		chmod 0755 "$dir/shooterslog.exe"
		;;
	linux)
		cp "$BIN/shooterslog" "$dir/shooterslog"
		chmod 0755 "$dir/shooterslog"
		;;
	esac
	cp "$HERE/License.md" "$HERE/logbook.md" "$HERE/README.md" "$HERE/Getting_started.md" "$dir/"
	cp "$DEFAULT_CFG" "$dir/config.json"
	rm -rf "$OUT/$name"
	cp -Rp "$dir" "$OUT/$name"
	rm -f "$OUT/$name.zip"
	(cd "$dir" && zip -q -r -y "$OUT/$name.zip" . -x '.*' -x '*/.*')
	echo "packaged $name ($(du -sh "$OUT/$name.zip" | cut -f1))"
}

missing=""
[ -d "$BIN/shooterslog.app" ] || missing="$missing macos-arm64(shooterslog.app)"
[ -f "$BIN/shooterslog.exe" ] || missing="$missing windows-amd64(shooterslog.exe)"
[ -f "$BIN/shooterslog" ] || missing="$missing linux-amd64(shooterslog)"
if [ -n "$missing" ]; then
	echo "package.sh: missing build(s):$missing" >&2
	echo "build them first: make arm64 linux win" >&2
	exit 1
fi

stage "shooterslog-macos-arm64-$VERSION" macos
stage "shooterslog-windows-amd64-$VERSION" windows
stage "shooterslog-linux-amd64-$VERSION" linux

sed "s/@VERSION@/$VERSION/g" "$HERE/packaging/DEPLOY.md" > "$OUT/README.md"
(cd "$OUT" && shasum -a 256 shooterslog-*.zip > SHA256SUMS 2>/dev/null || sha256sum shooterslog-*.zip > SHA256SUMS)
echo "deployment packages in $OUT:"
ls -1 "$OUT" | sed 's/^/  /'
