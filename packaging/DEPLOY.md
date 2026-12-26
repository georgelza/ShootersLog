# ShootersLog — deployment packages

Each package contains the built application for one platform, the documentation (`README.md`,
`logbook.md`, `License.md`) and a clean default `config.json`. The package names include the
version, here `@VERSION@`.

| Package | Contents | Run |
|:---|:---|:---|
| `shooterslog-macos-arm64-@VERSION@.zip`   | `shooterslog.app/` (Apple silicon) | double-click `shooterslog.app` |
| `shooterslog-windows-amd64-@VERSION@.zip` | `shooterslog.exe` | double-click `shooterslog.exe` |
| `shooterslog-linux-amd64-@VERSION@.zip`   | `shooterslog` (amd64) | double-click (or run) `shooterslog` |

## Deploying into a folder (the logbook root)

1. Copy the package for your platform (`.zip`) into the folder you want to be the logbook root.
2. Extract it there. The archive has no top-level folder, so the app, `config.json`, and the three
   documents land directly in that folder.
3. Double-click the app (`shooterslog.app`, `shooterslog.exe` or `shooterslog`).

On first start the app anchors to that folder because `config.json` sits beside it and bootstraps
`index.json` (`{"entries":[],"rifles":[]}`), `data/` (with `data/report/` for saved report PDFs) and
`rifles/` there if they are missing. An older logbook's `rifles.json` and root `photos/` are migrated
into `rifles/<name>_<caliber>/` automatically. That folder is now a self-contained logbook: back it up
or move it freely.

The unpacked `shooterslog-*` folders beside the zips are the same packages ready to inspect or run
directly from `deploy/`.

---
*End of Document*
