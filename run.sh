#!/bin/sh
# Starts the logbook window — the program. The browser version (`./logbook serve`) is deprecated and
# kept only for development; this script is the way in.
#
#   ./run.sh                 the window, against the logbook beside this script
#   ./run.sh -root ~/shoots  against another logbook folder
#
# The first run builds the window if it is not there yet (needs the Wails CLI:
# go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2).
set -eu
cd "$(dirname "$0")"
VERSION="${VERSION:-0.20.0}"

case "$(uname -s)" in
Darwin)
	app="build/bin/Logbook.app"
	binary="$app/Contents/MacOS/Logbook"
	;;
MINGW* | MSYS* | CYGWIN*)
	app="build/bin/Logbook.exe"
	binary="$app"
	;;
*)
	app="build/bin/Logbook"
	binary="$app"
	;;
esac

if [ ! -x "$binary" ]; then
	echo "run.sh: building the window (wails CLI required)" >&2
	wails build -s -ldflags "-X main.version=$VERSION"
fi

# macOS: Launch Services opens it as an application (dock icon, menu bar). Arguments are handed to
# the binary directly, because `open --args` only reaches an instance it starts itself.
if [ "$(uname -s)" = "Darwin" ] && [ "$#" -eq 0 ]; then
	exec open "$PWD/$app" --args -root "$PWD"
fi
exec "$binary" "$@"
