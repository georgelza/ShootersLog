#!/bin/sh
# Runs ShootersLog Logbook against the folder holding this script. Build first with `make arm64`
# (macOS) or `make linux`; on Windows run app/build/bin/shooterslog.exe directly.
set -eu
ROOT="$(cd "$(dirname "$0")" && pwd)"
BIN="$ROOT/app/build/bin/shooterslog"
case "$(uname -s)" in
Darwin)
	APP="$BIN.app"
	if [ ! -x "$APP/Contents/MacOS/shooterslog" ]; then
		echo "run.sh: no macOS binary — run 'make arm64' first" >&2
		exit 1
	fi
	if [ "$#" -eq 0 ]; then
		exec open "$APP" --args -root "$ROOT"
	fi
	exec "$APP/Contents/MacOS/shooterslog" "$@"
	;;
Linux)
	if [ ! -x "$BIN" ]; then
		echo "run.sh: no Linux binary — run 'make linux' first" >&2
		exit 1
	fi
	if [ "$#" -eq 0 ]; then
		set -- -root "$ROOT"
	fi
	exec "$BIN" "$@"
	;;
*)
	echo "run.sh: on Windows run app\\build\\bin\\shooterslog.exe -root \"$ROOT\"" >&2
	exit 1
	;;
esac
