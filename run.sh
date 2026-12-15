#!/bin/sh
# Starts the logbook window for the logbook in this folder. The logbook is the data (config.json,
# index.json and data/); the program itself lives in app/.
#
#   ./run.sh                  the window, against this folder
#   ./run.sh -root ~/shoots   against another logbook folder
#
# The first run builds the window if it is not there yet (needs the Wails CLI:
# go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2).
set -eu
ROOT="$(cd "$(dirname "$0")" && pwd)"
APP="$ROOT/app"
VERSION="${VERSION:-0.21.0}"

case "$(uname -s)" in
Darwin)
	bundle="build/bin/Logbook.app"
	binary="$APP/$bundle/Contents/MacOS/Logbook"
	;;
MINGW* | MSYS* | CYGWIN*)
	bundle="build/bin/Logbook.exe"
	binary="$APP/$bundle"
	;;
*)
	bundle="build/bin/Logbook"
	binary="$APP/$bundle"
	;;
esac

if [ ! -x "$binary" ]; then
	echo "run.sh: building the window (wails CLI required)" >&2
	(cd "$APP" && wails build -s -ldflags "-X main.version=$VERSION")
fi

# macOS: Launch Services opens it as an application (dock icon, menu bar). Arguments are handed to
# the binary directly, because `open --args` only reaches an instance it starts itself.
if [ "$(uname -s)" = "Darwin" ] && [ "$#" -eq 0 ]; then
	exec open "$APP/$bundle" --args -root "$ROOT"
fi
if [ "$#" -eq 0 ]; then
	set -- -root "$ROOT"
fi
exec "$binary" "$@"
