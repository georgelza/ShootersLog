# Logbook

A shooter's record: one **entry** per day (date · location · shooter), each holding **target pages** (one
photograph at one distance), each page holding its **targets** (a point of aim and the holes), and the
**chronograph sessions** the holes are matched to. The record is plain files — `logbook.json` per entry,
photographs beside it — so a logbook can be read, copied and version-controlled without this program.

- Design and decisions: [logbook.md](logbook.md)
- The document format is the contract: numbers are stored in the units the entry was measured in, and
  converted to SI only in memory.

## The window (macOS, Windows, Linux)

One codebase, one window: Go for everything, Wails for the window, and the platform's own webview to
draw the page — so there is no bundled browser, and the Open, Save and print panels are the system's.

```bash
cd logbook
./run.sh                     # builds the window on first use, then starts it
./run.sh -root ~/shoots      # against another logbook folder
```

`run.sh` needs the Wails CLI once: `go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2`; behind it is
`wails build -s -ldflags "-X main.version=0.20.0"` → `build/bin/Logbook.app | Logbook.exe | Logbook`.

| Platform | Needs | Result |
|---|---|---|
| macOS (ARM64) | Xcode command-line tools | `build/bin/Logbook.app` |
| Windows (AMD64) | Go and WebView2 (present on Windows 10/11) | `build/bin/Logbook.exe` |
| Linux (AMD64) | `libgtk-3-dev libwebkit2gtk-4.1-dev` | `build/bin/Logbook` |

Each platform is built **on that platform** (the webview is the OS's; there is no cross-compiling).

The window's menu:

| Menu | Items |
|---|---|
| **Logbook** | Preferences… (⌘,) — `config.json` and the **Units** page, edited in the window · Reload Configuration — reads it again · Quit Logbook (⌘Q) |
| **File** | New Entry (⌘N) · Open… (⌘O) — a logbook folder or one entry · Save (⌘S) · Save As… (⇧⌘S) |
| **Edit** | the platform's usual items |
| **Window** | **Report** (⌘R) — a tab beside *Logbook* · Minimize · Zoom · Full Screen |
| **Help** | About Logbook · Open Logbook Folder |

`Open…` is the platform's own **folder** panel: choose the logbook (a folder whose children are entries)
or one entry's folder, and the window switches to it. `Preferences…` edits `config.json` in the window —
the save is validated before the file is touched. `Save As…` writes a copy of the record where you choose.
`Load…` in the page uses the platform's panel inside the window, and a `logbook.json` dropped on the icon
opens too.

## The browser version (deprecated)

`./logbook serve` still exists for development and the tests — the same Go backend and the same page in
a browser — but it is not the program: there is no menu, no platform panels, and questions the page asks
itself. Use `./run.sh`.

## Tests

```bash
cd logbook
go test ./...
go vet ./...
```

`csr_sim`-style fixtures for the chronograph readers live in `testdata/`; the parsers are tested against
Garmin (CSV, XLSX, FIT), MagnetoSpeed and Labradar files.
