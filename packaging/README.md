# ShootersLog — preparing, building and deploying

This guide covers the whole path from a fresh machine to a running, self-contained logbook:
prepare the host, build the platform binaries, package them, and deploy a package into a logbook
root folder. Run every command from the `shooterslog/` directory.

## 1. Prepare the host (`make prepare`)

```sh
cd shooterslog
make prepare
```

`make prepare` runs `packaging/prepare.sh`, detects the host environment, and installs/prepares
what the build needs. It is safe to run again.

- **All platforms**
  - requires Go (1.26 or newer);
  - runs `go mod download` and `go mod verify` in `app/`;
  - installs the pinned Wails CLI (`github.com/wailsapp/wails/v2/cmd/wails@v2.17.2`; override with
    `make prepare WAILS_VERSION=...` if needed) and checks it is on `PATH`.
- **macOS**
  - checks for the Xcode Command Line Tools (`xcode-select -p`); if missing it opens
    `xcode-select --install` and asks you to re-run `make prepare` afterwards.
- **Linux**
  - installs the distro's GTK 3 / WebKitGTK development packages and compiler toolchain using the
    available package manager: `apt-get` (Debian/Ubuntu), `dnf`/`yum` (Fedora/RHEL),
    `pacman` (Arch) or `zypper` (openSUSE). It picks the WebKitGTK 4.0 or 4.1 development package
    the distribution provides.
- **Windows (Git Bash/MSYS)**
  - Go modules and the Wails CLI are installed; Wails also needs the Microsoft Edge **WebView2
    Runtime** (normally already present on Windows 10/11 — install it from
    <https://developer.microsoft.com/microsoft-edge/webview2/> if `wails doctor` reports it
    missing).

Manual equivalent of the Go parts, if you prefer:

```sh
cd app
go mod download
go mod verify
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2
```

`wails doctor` is a useful check after preparation.

## 2. Build

From `shooterslog/`:

| Command | What it builds | Where |
|:---|:---|:---|
| `make arm64`  | macOS on Apple silicon (`darwin/arm64`) | `app/build/bin/shooterslog.app` |
| `make linux`  | Linux amd64 | `app/build/bin/shooterslog` |
| `make win`    | Windows amd64 | `app/build/bin/shooterslog.exe` |
| `make run`    | builds macOS arm64, then starts it with `./run.sh` | `app/build/bin/shooterslog.app` |
| `make deploy` | builds **all three** platforms and packages them (see below) | `deploy/` |

Notes:

- Every platform builds on itself with the Wails CLI (`wails build -platform ...`); Linux cannot be
  cross-compiled directly from macOS/Windows, so `make linux` uses Docker there
  (`packaging/Dockerfile.linux`: Go 1.26 + GTK 3 + WebKitGTK 4.0, image
  `shooterslog-linux-builder`). On a Linux host `make linux` builds natively.
- Windows cross-builds from macOS; the macOS build produces an arm64 `.app` bundle.
- The version comes from `VERSION ?= 0.22.7.1` in `Makefile` (passed to the binary as
  `-X main.version=...`, and to `packaging/package.sh` so deployment packages carry it in their
  names, e.g. `shooterslog-linux-amd64-0.22.7.1.zip`).
- To run the app directly against a logbook folder:
  `./run.sh` (this folder) or `./run.sh -root ~/shoots` (another folder); on Windows run
  `app\build\bin\shooterslog.exe -root <folder>`.

## 3. Package and deploy (`make deploy`)

```sh
make deploy
```

This builds macOS arm64, Linux amd64 (Docker if the host is not Linux) and Windows amd64, then runs
`packaging/package.sh`. The packages are written to `deploy/`:

| Package | Contents | How to run |
|:---|:---|:---|
| `shooterslog-macos-arm64-<version>.zip` | `shooterslog.app/` (Apple silicon) | double-click `shooterslog.app` |
| `shooterslog-windows-amd64-<version>.zip` | `shooterslog.exe` | double-click `shooterslog.exe` |
| `shooterslog-linux-amd64-<version>.zip` | `shooterslog` (amd64) | double-click (or run) `shooterslog` |

Each zip contains at its top level — **no enclosing folder**:

- the app binary/bundle for that platform,
- `config.json` (the clean default settings from `config.Default()`),
- `README.md`, `logbook.md` and `License.md`.

Beside the zips, `deploy/` also contains unpacked copies (`shooterslog-macos-arm64-<version>/`,
`shooterslog-windows-amd64-<version>/`, `shooterslog-linux-amd64-<version>/`), this deployment guide
as `deploy/README.md`, and `SHA256SUMS` (SHA-256 hashes of the zips). Older versioned platform
packages in `deploy/` are removed when packaging a new build. `deploy/` and the built binaries are
ignored by git.

### Deploying into a logbook folder

1. Copy the package for your platform (e.g. `deploy/shooterslog-windows-amd64-<version>.zip`) into
   the folder you want to become your logbook root.
2. Extract it there. The archive has no top-level folder, so the app, `config.json` and the
   documents land directly in that folder.
3. Double-click the app — `shooterslog.app` on macOS, `shooterslog.exe` on Windows, `shooterslog` on
   Linux (keep its executable bit; the zip preserves it).

On first start the app finds `config.json` beside it (its default root searches the executable's
folder and its ancestors) and anchors to that directory. It bootstraps `index.json`
(`{"entries":[],"rifles":[]}`), `data/` (with `data/report/` for saved report PDFs) and `rifles/`
there if they are missing. An older logbook's `rifles.json` and root `photos/` are migrated into
`rifles/<name>_<caliber>/` automatically. That folder is now a self-contained logbook: back it up or
move it freely.

Optionally verify the downloads in `deploy/`:

```sh
shasum -a 256 -c SHA256SUMS        # macOS
sha256sum -c SHA256SUMS            # Linux
```

The unpacked `shooterslog-*` folders beside the zips in `deploy/` are the same packages ready to
inspect or run directly from `deploy/`.

The deployment packages carry their own short install guide (`deploy/README.md`), generated from
`packaging/DEPLOY.md` by `packaging/package.sh`; edit that file to change the guide shipped with the
packages. This document (`packaging/README.md`) is the developer guide for preparing the host,
building and packaging.

---
*End of Document*
