#!/bin/sh
# Prepares the host for building Shooterslog: Go modules, the Wails CLI and the platform's build
# prerequisites (Xcode Command Line Tools on macOS, GTK3/WebKitGTK on Linux, WebView2 runtime on
# Windows). Called by `make prepare`; it is safe to run again.
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
APP="$ROOT/app"
WAILS_VERSION="${WAILS_VERSION:-v2.17.2}"

say() { printf '==> %s\n' "$*"; }
die() { printf 'prepare: %s\n' "$*" >&2; exit 1; }

OS_NAME="$(uname -s 2>/dev/null || echo unknown)"
case "$OS_NAME" in
	Darwin) PLATFORM=macos ;;
	Linux) PLATFORM=linux ;;
	MINGW*|MSYS*|CYGWIN*|Windows_NT) PLATFORM=windows ;;
	*) PLATFORM=unknown ;;
esac

say "Host: $OS_NAME ($PLATFORM)"

command -v go >/dev/null 2>&1 || die "Go is required: install Go 1.26+ from https://go.dev/dl/ and re-run make prepare"
say "Go: $(go version)"
say "Go modules: $(go env GOPATH)"

# Platform build prerequisites ---------------------------------------------------------------
case "$PLATFORM" in
macos)
	# Wails on macOS needs the Xcode command line tools (clang, Cocoa/WebKit frameworks).
	if ! xcode-select -p >/dev/null 2>&1; then
		say "Xcode Command Line Tools are not installed; opening the installer"
		xcode-select --install || true
		die "install the Xcode Command Line Tools, then run make prepare again"
	fi
	say "Xcode Command Line Tools: $(xcode-select -p)"
	;;
linux)
	# Wails uses GTK 3 and WebKitGTK through cgo; pick the package names this distribution has.
	if [ "$(id -u)" -eq 0 ]; then SUDO=""; else SUDO="sudo"; fi
	if command -v apt-get >/dev/null 2>&1; then
		say "Installing Debian/Ubuntu build packages (build-essential pkg-config libgtk-3-dev, WebKitGTK)"
		$SUDO apt-get update
		WEBKIT="libwebkit2gtk-4.0-dev"
		if ! apt-cache show "$WEBKIT" >/dev/null 2>&1; then WEBKIT="libwebkit2gtk-4.1-dev"; fi
		$SUDO apt-get install -y --no-install-recommends build-essential pkg-config libgtk-3-dev "$WEBKIT"
	elif command -v dnf >/dev/null 2>&1; then
		say "Installing Fedora/RHEL build packages (gcc gcc-c++ make pkgconf-pkg-config gtk3-devel, WebKitGTK)"
		WEBKIT="webkit2gtk4.0-devel"
		if ! rpm -q "$WEBKIT" >/dev/null 2>&1 && ! dnf list --available "$WEBKIT" >/dev/null 2>&1; then WEBKIT="webkit2gtk4.1-devel"; fi
		$SUDO dnf install -y gcc gcc-c++ make pkgconf-pkg-config gtk3-devel "$WEBKIT"
	elif command -v yum >/dev/null 2>&1; then
		say "Installing RHEL/CentOS build packages (gcc gcc-c++ make pkgconfig gtk3-devel, WebKitGTK)"
		WEBKIT="webkit2gtk4.0-devel"
		if ! rpm -q "$WEBKIT" >/dev/null 2>&1 && ! yum list available "$WEBKIT" >/dev/null 2>&1; then
			if yum list available webkit2gtk3-devel >/dev/null 2>&1; then WEBKIT="webkit2gtk3-devel"; else WEBKIT="webkit2gtk4.1-devel"; fi
		fi
		$SUDO yum install -y gcc gcc-c++ make pkgconfig gtk3-devel "$WEBKIT"
	elif command -v pacman >/dev/null 2>&1; then
		say "Installing Arch build packages (base-devel gtk3, WebKitGTK)"
		WEBKIT="webkit2gtk-4.0"
		if ! pacman -Si "$WEBKIT" >/dev/null 2>&1; then WEBKIT="webkit2gtk-4.1"; fi
		$SUDO pacman -S --needed --noconfirm base-devel gtk3 "$WEBKIT"
	elif command -v zypper >/dev/null 2>&1; then
		say "Installing openSUSE build packages (devel_basis gtk3-devel, WebKitGTK)"
		$SUDO zypper --non-interactive install -t pattern devel_basis
		$SUDO zypper --non-interactive install pkg-config gtk3-devel webkit2gtk4.0-devel || \
			$SUDO zypper --non-interactive install pkg-config gtk3-devel webkit2gtk4.1-devel
	else
		die "no supported package manager found; install build-essential, pkg-config, libgtk-3-dev and libwebkit2gtk-4.0-dev (or 4.1-dev)"
	fi
	say "Linux build packages ready"
	;;
windows)
	# Windows builds need the Microsoft Edge WebView2 Runtime (normally present on Windows 10/11;
	# wails doctor reports it if missing).
	say "Windows: WebView2 Runtime is required by Wails — install it from https://developer.microsoft.com/microsoft-edge/webview2/ if wails doctor reports it missing"
	;;
*)
	say "Unknown host platform; continuing with Go modules and the Wails CLI only"
	;;
esac

# Go modules ---------------------------------------------------------------------------------
[ -f "$APP/go.mod" ] || die "missing $APP/go.mod"
say "Downloading Go modules"
(cd "$APP" && go mod download)
say "Verifying Go module checksums"
(cd "$APP" && go mod verify)

# Wails CLI ----------------------------------------------------------------------------------
GOPATH_BIN="$(go env GOPATH)/bin"
PATH="$GOPATH_BIN:$PATH"
export PATH
say "Installing Wails CLI $WAILS_VERSION"
go install "github.com/wailsapp/wails/v2/cmd/wails@$WAILS_VERSION"
if command -v wails >/dev/null 2>&1; then
	say "Wails CLI: $(command -v wails)"
else
	die "Wails CLI was installed to $GOPATH_BIN but is not on PATH; add it and re-run make prepare"
fi

say "Host prepared. Next: make arm64 (macOS), make linux (Linux/Docker) or make win (Windows), or make deploy for all three."
