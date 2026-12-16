# Shotlog Logbook — deployment packages

Each package contains the built application for one platform, the documentation (`README.md`,
`logbook.md`, `License.md`) and a clean default `config.json`.

| Package | Contents | Run |
|:---|:---|:---|
| `shotlog-macos-arm64.zip` | `shotlog.app/` (Apple silicon) | double-click `shotlog.app` |
| `shotlog-windows-amd64.zip` | `shotlog.exe` | double-click `shotlog.exe` |
| `shotlog-linux-amd64.zip` | `shotlog` (amd64) | double-click (or run) `shotlog` |

## Deploying into a folder (the logbook root)

1. Copy the package for your platform (`.zip`) into the folder you want to be the logbook root.
2. Extract it there. The archive has no top-level folder, so the app, `config.json`, and the three
   documents land directly in that folder.
3. Double-click the app (`shotlog.app`, `shotlog.exe` or `shotlog`).

On first start the app anchors to that folder because `config.json` sits beside it and bootstraps
`index.json` (`[]`), `rifles.json` (`{"format":1,"rifles":[]}`), `data/` and `photos/` there if they
are missing. That folder is now a self-contained logbook: back it up or move it freely.

The unpacked `shotlog-*` folders beside the zips are the same packages ready to inspect or run
directly from `logbook/deploy`.
