# ShootersLog: instructions for agents

Go 1.26 / Wails v2 desktop application for recording shooting activities: entries, target pages and
targets, chronograph imports, the rifle library, load data, overlay cards, printable reports and
self-deployment packages. The record lives in plain files in the logbook root; the application is the
Wails window in `app/`. ChamberSim is only an external source of `.csrload` load files and, optionally,
`data/propellants/*.json`; this is not the ChamberSim Qt/C++ application.

## Hard rules

- **Go first, Qt never.** Application code is modern Go 1.26+; match the surrounding style (naming,
  comment density, package structure). There is no C++/Qt source here.
- **The UI is the embedded page.** `app/internal/httpserver/web` (`index.html`, `app.js`,
  `style.css`, `logo.png`) is served by the Go HTTP handler and embedded into the Wails binary via
  `//go:embed`. There is no separate frontend build step (`app/wails.json` has empty frontend
  install/build commands). Keep the development browser server (`app/cmd/devserver`, run with
  `go run ./cmd/devserver` or `make dev`) working alongside the Wails window; production binaries
  (the Wails app and `cmd/shooterslog`) contain no browser opener or HTTP listener.
- **Wails v2 (pinned v2.17.2).** The window shell is `app/main.go`, `app/app.go`, `app/menu.go` and
  `app/print_*.go`; `wails.json` names the product `ShootersLog`. Build with the Makefile targets,
  never hand-run a different Wails version. Native menu items live in `app/menu.go` and emit actions
  on the `menu` event handled by `bindWindow()` in `app.js`.
- **Files are the contract.** `config.json` holds settings only (edited through Settings), each
  entry is `data/<entry>/logbook.json`, `rifles/<name>_<caliber>/{rifle.json,photos/}` is the rifle
  library, and `index.json` is derived (`entries` + `rifles` arrays). Preserve existing JSON keys and read old records: the unit codec in
  `internal/store/units.go` converts older plain keys (`coal`, `caseVolume`, `bulletDiameter`, …)
  between disk units and SI. Base values in memory are SI/base units; disk values use the entry's
  units. Save atomically and never drop unknown/extra data silently.
- **Never commit personal or licensed data.** `.gitignore` excludes `/data/`, `rifles.json`,
  `/rifles/`, `/app/build/` and `/deploy/`; do not commit entries, photos, databases, original
  GRT/ChamberSim databases, or sample load-data CSVs. Load files chosen in the UI are copied into the
  entry's `loads/` folder; never write into the original load folder. Only read ChamberSim data
  (e.g. `data/propellants/*.json`) from the folders set in Settings (`apps`/`dataSources`); do not bundle its
  database.
- **New behaviour gets a test.** Add Go tests beside the package (`*_test.go`) and run
  `cd app && go test ./...` before committing. Check the page script with
  `node --check app/internal/httpserver/web/app.js`. A UI-only change still needs a Go/JS syntax
  check and, where the logic is testable, a Go test.
- **Formatting.** Run `gofmt -w` on changed Go files; match the existing Allman-like/Go style and
  the page's existing JS/CSS conventions. Never reformat untouched code in the same change.
- **Version.** The application version lives in `VERSION ?= 0.22.7.1` at the top of the root
  `Makefile` and is passed with `-ldflags "-X main.version=$(VERSION)"`; keep `app/wails.json`
  `productVersion` in step if the version changes. `make deploy` also passes it to
  `packaging/package.sh`, so packages and unpacked folders are named
  `shooterslog-<platform>-<arch>-<version>` (e.g. `shooterslog-linux-amd64-0.22.7.1.zip`).
- **UI stays usable.** Readable labels, consistent capitalisation, clickable **(i)** hints for
  non-obvious fields, visible actions, and settings remembered in `config.json` (or per target in
  `logbook.json` when the choice is target-specific, such as overlay rows/visibility). Update
  `README.md` and `logbook.md` when behaviour changes.
- **Temporary files and scratch builds** go outside the repository tree. Do not push, tag or open
  PRs unless asked; one topic per commit/PR.

## Build, test and packaging

Run commands from the logbook root (`/Users/george/Desktop/MyDocs/ballistics/shooterslog`):

```sh
make prepare          # Go modules, pinned Wails CLI, host build prerequisites
cd app && go test ./...          # all Go tests (config, store, chrono, loadfile, groupmath, render, httpserver)
node --check app/internal/httpserver/web/app.js
make arm64            # macOS Apple silicon -> app/build/bin/shooterslog.app
make linux            # Linux amd64 (native on Linux; Docker on macOS/Windows)
make win              # Windows amd64 -> app/build/bin/shooterslog.exe
make run              # build macOS arm64 and start it against this folder
make deploy           # build all three platforms and package into deploy/
```

- `make prepare` runs `packaging/prepare.sh`: Go modules, Wails CLI `v2.17.2` (override
  `WAILS_VERSION=...`), Xcode Command Line Tools on macOS, GTK3/WebKitGTK packages on Linux, and
  WebView2 guidance on Windows. See `packaging/README.md`.
- `make deploy` builds macOS arm64, Linux amd64 and Windows amd64, then runs
  `packaging/package.sh`, which writes versioned zips and unpacked folders, `SHA256SUMS` and the
  deployment guide (`deploy/README.md`, generated from `packaging/DEPLOY.md`) to `deploy/`.
- The development browser server is `make dev` or `cd app && go run ./cmd/devserver -root ..`; it is
  never compiled into the production app/CLI. The production CLI subcommands are `ls`, `new`,
  `init`, `import`, `check`, `defaults` and `version` (`serve` is refused with a pointer to
  `cmd/devserver`).

## Layout

```
.                         the logbook root (this folder)
├── app/                  Wails application source and build output (app/build/ ignored)
│   ├── main.go · app.go · menu.go · print_*.go   window shell, file panels, native menu, print
│   ├── internal/config/      config.json schema, defaults, units table, SaveText validation
│   ├── internal/model/       on-disk document contract: Entry, ShotPlace, Target, LoadRef, Rifle, …
│   ├── internal/store/       entries, index, atomic save, unit codec, rifle library, photo/load copies
│   ├── internal/chrono/      Garmin CSV/XLSX/FIT, MagnetoSpeed, Labradar parsers
│   ├── internal/loadfile/    ChamberSim .csrload / GRT .grtload / QuickLOAD .dat / .slload reader (incl. propellant snapshot)
│   ├── internal/groupmath/   group stats, velocity summaries, ATZ
│   ├── internal/render/      overlay PNG renderer: marks, numbers, Group/Chronograph cards
│   ├── internal/httpserver/  JSON API, report HTML, export, place rotation, trajectory, propellant library
│   │   └── web/              embedded HTML/CSS/JS page (index.html, app.js, style.css, logo.png)
│   ├── cmd/shooterslog/      standalone CLI (no browser server)
│   ├── cmd/devserver/        development-only browser server
│   ├── frontend/             generated Wails bindings and empty frontend shell
│   └── testdata/
├── config.json           settings (Settings; units, loads roots, apps, report, overlay, logLevel, …)
├── index.json            derived entry list
├── logs/                 per-run interaction logs logbook_<datetime>.log (ignored)
├── loads/                reusable ShootersLog .slload definitions (ignored)
├── rifles/<name>_<caliber>/  rifle.json + photos/ (ignored)
├── data/<entry>/         entries: logbook.json, source_artefacts/, output_artefacts/, chrono/, kestrel/, loads/, photos/
├── packaging/            prepare.sh, package.sh, Dockerfile.linux, README.md, DEPLOY.md
├── deploy/               generated deployment packages (ignored)
├── Makefile · README.md · Getting_started.md · logbook.md · License.md · run.sh
```

## Domain notes

- **Units and settings.** `config.json` keys include `units` (altitude, length, velocity, energy,
  angular, atz, diameter, mass, charge, coal, headspace, volume, temperature, pressure, wind,
  direction), `units` (ordered as the right-hand unit pickers: Entry altitude → Conditions →
  Target Page → Load → Group/Chronograph; volume choices use 6 decimals so 50.74 gr stays 50.74;
  altitude is displayed in m/ft but stored in metres as `entry.location.altitude_m`), `loads.roots/extensions/maxDepth`, `apps.<program>.home/.binary` (ChamberSim, GRT, GMP, QuickLoad),
  `dataSources` (active source per projectiles/calibers/propellants — `auto`/`chambersim`/`grt`/`gmp`/`none`
  — plus explicit ChamberSim data, GRT projectiles XML/SQLite and `gmpData` paths; Auto order is
  ChamberSim, GRT, GMP), `report.pageSize/orientation`,
  `overlay.group/chrono` (default overlay rows), `referenceLength_mm/Unit`, `zoomStep`, `wheelZoom`,
  `statisticsConvention`, `groupBasis`, `entrySort` (`date_desc`/`date_asc`/`location_*_date_*`), `hints`
  (default true; guided New entry/dialog and next-step hints), `browser` (browser app name/path for
  web links such as the Entry Lat / long map link; blank = system default), `weatherDevices`
  (kestrel/calypso/vortex lists of `{date, model, version}` change history; applied readings record
  the version in effect on the entry date as `conditions.weatherSource`), `dateFormat`, `timeFormat`,
  `logLevel` (`error`/`info`/`debug`/`trace`),
  `welcomeSeen` (first-run Getting Started dialog dismissed) and `listen`.
  Conditions hold `temperature_C`, `airPressure_hpa`, `humidity_percent`, `wind_mps`,
  `windDirection_deg`, `windReference`, `shootingDirection_deg` and `inclination_deg`; the Entry
  location holds `latitude`, `longitude` and `altitude_m` (metres above sea level), with
  `GET /api/elevation?lat=&lon=` looking the height up from Open-Meteo and
  `GET /api/weather?lat=&lon=&date=&time=` filling Conditions from Open-Meteo's historical
  archive (forecast fallback). Environmental logs live in `data/<entry>/kestrel/`,
  `data/<entry>/calypso/` and `data/<entry>/vortex/` and are parsed by `internal/kestrel`;
  `/api/kestrel-files/`, `/api/kestrel/`, `/api/kestrel-path/` and `/api/kestrel-file/` list,
  read/upload, import and remove them (the `device` query/body field selects kestrel, calypso or
  vortex; default kestrel). Per-target unit
  deviations live in `target.units`; per-target overlay overrides live in `target.overlay` and
  `target.overlayShow`.
- **Derived vs stored.** Energy, power factor, target velocity, time of flight, supersonic→transonic
  (Mach 1), spin, group statistics and powder fill are derived in Go/JS from stored inputs; they are
  not persisted as shot fields. Stored values always stay complete even when a target's overlay hides
  them.
- **Overlay cards.** Group/Chronograph rows are selected by `overlay.group` / `overlay.chrono` or a
  target's `target.overlay` override; the right-hand cards, overlay boxes, exports and report tables
  follow the same selection. The two heading ticks control `target.overlayShow`.
- **Rotation.** `POST /api/place-rotate/<entry>` rotates the stored page photo 90° left and turns the
  reference points, aim, hole offsets and placement fractions with it.
- **Load-data libraries.** `/api/projectiles`, `/api/calibers` and `/api/propellants` read only the
  active source chosen in `dataSources` (`auto`, `chambersim`, `grt`, `none`): ChamberSim's JSON
  folders located from its base/explicit folder, or GRT's SQLite database (live when GRT runs, else
  `GordonsReloadingTool.plain.db` or an explicit plain DB; encrypted `GordonsReloadingTool.db`
  headers are skipped) and `projectiles/`/`calibers/`/`propellants/` folders holding JSON or XML.
  Discovery crawls the program's Home base (and ancestors) for those folders and GRT databases;
  `apps.<program>.binary` may be a full path outside Home (scripts/`.app` allowed). No readable
  library means the page shows manual fields. Selected records are snapshotted into
  `load.powder`/bullet fields, so old entries stay stable when the library changes.
- **Interaction log.** `logs/logbook_<datetime>.log` per program open (ignored). Levels in severity
  order: `error` (failed operations/HTTP 4xx–5xx, client API errors), `info` (lifecycle, settings
  saves, level changes, user status messages, entry open/create/rename/delete, imports,
  report/export/open-in-program, non-autosave mutations), `debug` (HTTP request details, autosaves,
  config/library reads, menu actions), `trace` (request URIs/content lengths, UI clicks and field
  changes). **Settings ▸ Behaviour ▸ Log level** selects the level; the current log file path is
  shown beneath it. Changing it applies immediately and logs the new level.
- **Reusable loads and QuickLOAD `.dat`.** `Tools ▸ Export ▸ Load…` writes `.slload` JSON
  (`shooterslog.slload`, version 1) into `<root>/loads/` or a chosen place; it carries the complete
  `LoadRef`, cartridge fields and an optional shooting-relevant rifle snapshot. `Tools ▸ Import ▸
  Load…` accepts `.csrload`/`.grtload`, QuickLOAD `.dat` and `.slload`; `.dat` and `.slload` are
  always accepted by the picker. QuickLOAD `.dat` files are `name=value` lines (Latin-1/Windows-1252,
  decimal commas) with `pattyp`/`bultyp`/`pulver` (`loadfile.readQuickLoad`); `bultyp` supplies the
  bullet description/maker, `buldia`/`bulgew` the diameter/mass, `bullen`/`hullen`/`patlan` the
  lengths (seating depth derived as `hullen + bullen − patlan`), `volful` case volume (gr H₂O → ml),
  `mulbc1` G1 BC, `laflen` barrel length, `powwht` charge and `pulver` the powder name; a `.dat` that
  is not a QuickLOAD load is refused. The Load card has no file buttons: only
  `.csrload`/`.grtload`/`.dat`/`.slload` show as a link while unchanged; it reveals the stored file
  in Finder (`open -R`) / File Explorer (`/select,`) / `xdg-open` folder on Linux (in-page browser
  fallback only in devserver). Editing clears the path and shows plain `manual` with no link.
  `Tools ▸ Open ▸ ChamberSim/GRT/GMP/QuickLoad` are greyed until Home and Binary are configured and
  open a referenced `.csrload`/`.grtload`/`.dat` automatically. GMP (GRT Multi Platform) has its own
  `apps.gmp` home + binary and uses the same `.grtload` files as GRT: Tools ▸ Open ▸ GMP sends source
  `gmp`; `.grtload` without an explicit source still defaults to GRT. GMP's XML Database
  (`caliber.xml`/`projectile.xml`/`propellant.xml`, GRT's own schema) is a load-data source: read
  from `<user>/Database` first (edited DB, standard user config folder or `UserData` next to a
  portable GMP), then the user's own XML entries, then the shipped `<program>/Database` — on macOS
  `GRTMultiPlatform.app/Contents/MacOS/Database` when GMP Home/Binary points at the bundle or its
  executable. `dataSources.gmpData` can point straight at that folder/bundle; `.app` files are read
  directly as folders. QuickLOAD is Windows-only:
  `QLOADFW.EXE` is its binary, typically under `C:\Program Files (x86)\QuickLOAD`, with shared data
  under `C:\Users\Public\Documents\QuickLOAD\data` (`bullets` `.bul`, `powders` `.pro`,
  `calibers` `.vol`) or the program folder on older versions; Settings ▸ Programs shows these paths.
  Export titles are regenerated (never stale), the default name is
  `<caliber>_<bullet weight>.slload`. Manual / ShootersLog-created loads keep barrel length/twist
  only in the `.slload` `rifle` snapshot (`barrelLength_mm`, `twistLength_mm`); an external
  `.csrload`/`.grtload`/QuickLoad payload is left as received (those fields stay under `load` too).
- **Getting_started.md, first start, Target Pages and chronograph-free steel shots.** The bootstrap
  guide's text lives in root `Getting_started.md` and is **not compiled into the binary**:
  `GET /api/getting-started` reads it from the logbook root at request time, and `package.sh` ships
  it beside the app in each deployment package. The page renders it as simple Markdown in
  `<dialog id="welcome-dialog">` with a `Contents from Getting_started.md` note at the top, white on
  black in dark mode / black on white in light mode. It is shown once:
  `config.json` `welcomeSeen` (false/absent) opens it on startup and closing saves
  `welcomeSeen: true`; `Help ▸ Getting Started` reopens it on demand. The sidebar's top fold is
  **Target Page**/**Target Pages** (one distance, paper or steel); beneath a paper Target Page the
  next fold is **Target on Page**/**Targets on Page**, beneath a steel Target Page it is
  **Plate**/**Plates**. A steel plate
  can record shots without chrono data: the **+** in the **Steel · Plate** card heading (above the
  Chronograph card) or the **+** above the shot table appends an unlinked row (`datasetShot: -1`, no dataset) that can be toggled
  HIT/MISS (`hit`) and later linked by dragging a
  Chronograph Mappings row onto it; a row's `−` deletes it without touching chrono files, and
  unlinked steel rows still count as shots/hits/misses in the cards and report (no chrono readings).
- **Settings ▸ Programs layout.** Programs is a subtab bar (**ChamberSim**, **GRT**, **GMP**, **QuickLoad**,
  **User Config**) with a green tick on a program tab when that program has Home + Binary or a data
  path configured (refreshed live). Each program tab owns its Home folder, Program/binary and data
  fields (ChamberSim data folder; GRT projectiles folder + GRT plain SQLite database; GMP data
  folder; QuickLoad has none); the auto-crawl explanations are clickable (i) hints beside the field
  labels, not placeholders. User Config holds the Projectiles/Calibers/Propellants active-source
  selectors. Entry dialogs (New entry/Rename entry) use text Date fields formatted by the
  `dateFormat` setting rather than native `<input type="date">`. The `/api/entries` list is sorted
  by `entrySort` (`sortEntrySummaries`: date asc/desc or location asc/desc + date asc/desc). The
  Target `+` flow asks kind → distance → target-page label (default `<number> - <distance> m - `,
  trailing dash trimmed) before the paper photo picker. Sidebar naming: top fold is **Target Page** /
  **Target Pages**; beneath a paper page is **Target on Page** / **Targets on Page**; beneath a steel
  page is **Plate** / **Plates**. With `hints` enabled the New entry dialog shows per-field hints and
  a What-next guide (Target Page, Rifle, Load/copy, Reference, Targets on Page), and status hints
  follow entry/page/target/photo steps. Folder Browse… panels set Wails `TreatPackagesAsDirectories: true` so macOS `.app`
  bundles can be entered, and `folderDialogStart()` opens an `.app`/executable starting path at
  `Contents/MacOS` (e.g. to select `GRTMultiPlatform.app/Contents/MacOS/Database`); data-path
  Browse uses the program's Binary/Home as fallback start when the field is blank.
- **Tests.** Existing suites: `internal/config`, `internal/store` (entries, rifles, units), `internal/chrono`,
  `internal/loadfile`, `internal/groupmath`, `internal/render` (cards, overlays), `internal/httpserver`
  (derive, trajectory, loads, rotation) and root `app_test.go`. Run all of them before committing.
