# ShootersLog, a Logbook on Steroids

A shooter's record: one **entry** per day (date · location · shooter), each holding **targets** (one
distance each — a paper sheet with a photograph, or a steel/plate target with an optional visualization
picture). A paper target holds its **targets** (a point of aim and the holes); a steel target holds its **plates**
(selected chronograph shots with a Hit/Miss result); and the **chronograph sessions** are what the
shots are read against. The record is plain files — `logbook.json` per entry, photographs beside it —
so a logbook can be read, copied and version-controlled without this program.

This file describes **what the program asks for and what it keeps**: every panel, every field, what is
required, and where it lands on disk. It is deliberately plain so it can be rewritten in friendlier
words.

- For a Quick Start, see [Getting_started.md](Getting_started.md)
- Design and the decisions behind it: [logbook.md](logbook.md)

## Integrations

ShootersLog works alongside the internal-ballistics programs used to build and develop loads. Each
integration can contribute:

- **load development / load files** — import a load via **Tools ▸ Import ▸ Load…** into a target or
  plate, open the current load in that program via **Tools ▸ Open ▸ …**, and keep the real-world
  result beside the solver's prediction;
- **library data for the Load section** — select it in **Settings ▸ Programs ▸ User Config** as the
  active source for **Calibers**, **Projectiles** and **Propellants** (the values populate the Load
  card's dropdowns and can be snapshotted into a load).

| Integration | What it contributes to ShootersLog | Links |
|:---|:---|:---|
| **ChamberSim Reloaded** | `.csrload` load files, open-in-ChamberSim, and JSON libraries for calibers, projectiles and propellants | [GitHub repository](https://github.com/Schildkroet/ChamberSim-Reloaded) |
| **Gordon's Reloading Tool (GRT)** | `.grtload` load files, open-in-GRT, and SQLite/XML libraries for calibers, projectiles and propellants | [Product home page](https://grtools.de/) · [Documentation](https://grtools.de/doku.php?id=grtools:en:doku:start) |
| **GMP (GRT Multi Platform)** | same `.grtload` load files as GRT, open-in-GMP, and the XML `Database` (`caliber.xml`, `projectile.xml`, `propellant.xml`) plus the user's own entries as libraries for calibers, projectiles and propellants | [GitHub repository](https://github.com/XquiziT-Arms/GRTMultiPlatform) |
| **QuickLOAD** | `.dat` saved load files imported into the Load section and open-in-QuickLoad (its `.bul`/`.pro`/`.vol` databases are not read as library sources) | [Product page](https://www.neconos.com/quickload-ballistic-prediction-software/) |

The logbook folder is two things side by side, so the root stays small and readable:

```
logbook/          the logbook folder
├── data/         the shoot records: one folder per entry (your data)
├── rifles/       the rifle library: one <name>_<caliber>/ folder per rifle (rifle.json + photos/)
├── app/          the program: every source file, and the built window in app/build/bin
├── config.json   the settings (Settings)
├── index.json    the derived list of entries (written on save)
├── Makefile      arm64 / linux / win / run / deploy builds
├── run.sh        starts the built window
├── deploy/       generated deployment packages (`make deploy`): shooterslog-<platform>.zip, unpacked copies, README.md, SHA256SUMS
├── Getting_started.md  first-run guide shown once in the window (edit this file to change it)
└── README.md · logbook.md
```

### rifles/

The rifle library. Each rifle lives in its own directory: `rifles/<name>_<caliber>/`
holding `rifle.json` and a `photos/` folder: its `R-…` id, name/make/model/calibre, zero range, action,
picatinny rail and angle, barrel (make, length, twist rate/direction, grooves, contour), chassis,
trigger, scope and mount, suppressor/brake, serial numbers, gun licence and notes, with
`created_at`/`modified_at`, per-field `units` overrides, and cached shoot history (`shotCount`,
`shotCountUpdatedAt`, `shotUsage`). 

- `photo` is the primary shown on the Rifle tab and printed rifle report, and `photos` lists the additional gallery; both are paths relative to the logbook root (`rifles/<dir>/photos/<name>`). 
- `index.json` holds two arrays: `entries` (the entry summaries) and `rifles` (the subdirectories under `rifles/` that contain `rifle.json`). 

The library is edited through **File ▸Rifles…**: add/delete in the list, edit the tabs, upload/choose photos, refresh the counted shoot history (**Update** / **Count (reset)**) and print the rifle report. 

Selecting a rifle in the Load card copies its basics into that entry's `logbook.json` (keeping `target.gun.id` to traverse back to the full profile) — entries keep their copy if the rifle is later changed or deleted, so `rifles/` is not needed to read an entry. 

An older root `rifles.json` + root `photos/` is migrated automatically into `rifles/<name>_<caliber>/rifle.json` and `photos/` on first load (the old file is kept as `rifles.json.migrated` and an emptied root `photos/` is removed). On first start in an empty folder `rifles/`, `data/`, `config.json` and `index.json` are bootstrapped.
 
### app/

Nothing in `app/` is your data.

### data/

and nothing in `data/` is code: 

### Logbook Structure

Copy `data/` (with `config.json`, `index.json` and `rifles/`) and you have the logbook; replace `app/` and you have another version of the program.

---

## Starting it

You got 2 options.

- download the GIT repo and build the application or
- download a precompiled binary uploaded to Dropbox.

First up is the Git Repo [ShootersLog Git Repo](https://github.com/georgelza/ShotLog_Logbook.git), which is then followed by the Dropbox 

### Github Repo.

| | |
|:---|:---|
| **`make prepare`** | prepares the host for building: installs the Go modules, the pinned Wails CLI and the platform build prerequisites (Xcode Command Line Tools on macOS, GTK3/WebKitGTK packages on Linux, WebView2 guidance on Windows) |
| **`make run`** | builds macOS arm64 and starts it with `run.sh` |
| **`make arm64`** / **`make linux`** / **`make win`** | builds `app/build/bin/shooterslog.app` (macOS arm64), `app/build/bin/shooterslog` (Linux amd64), `app/build/bin/shooterslog.exe` (Windows amd64) |
| **`make deploy`** | builds all three platforms and writes the deployment packages to `deploy/` |
| **`./run.sh`** | runs the built binary against this folder (macOS/Linux; on Windows run `app/build/bin/shooterslog.exe -root <folder>`) |
| `./run.sh -root ~/shoots` | starts it against another logbook folder |

Build requirements: 
- Go, and the 
- Wails CLI once

Install via 
- `go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2`; 
- macOS (Xcode command-line tools),
- Windows (WebView2), 
- Linux (`libgtk-3-dev libwebkit2gtk-4.0-dev` or `4.1-dev`). 

Each platform builds on itself; the Wails build runs in `app/` and writes `app/build/bin/shooterslog.app` (`shooterslog.exe` on Windows, `shooterslog` on Linux). 

Wails cannot cross-compile Linux from macOS/Windows, so `make linux` uses Docker
there (`packaging/Dockerfile.linux`: Go 1.26 + GTK 3 + WebKitGTK 4.0, image tagged `shooterslog-linux-builder`);
the build itself still runs natively on Linux when `make linux` is used there.

**Starting in an empty folder** is fine: on start the root is bootstrapped:
- `config.json` with the default settings created, 
- `index.json` (`[]`), 
- `rifles.json` (`{"format":1,"rifles":[]}`), and the 
- `data/` and
- `rifles/` folders are created when they are missing.

### Download Precompiled Binary

I've gone ahead and precompiled and uploaded binaries to Dropbox: 

- Windows on AMD64, 
- Linux on AMD64 and 
- MacOS on ARM

[ShootersLog on Dropbox](https://www.dropbox.com/scl/fo/7rjk6faytqa4j5jzdj0g9/AIvC5gQGMyKloNZ0vA-Vpuw?rlkey=ckyzw6j5ftjnonwgn6710a1et&st=mz22cpt9&dl=0)

Each uploaded package carries its version in the file name, for example
`shooterslog-linux-amd64-<version>.zip`.

---

## Preparing, building and packaging (`packaging/README.md`)

For the full step-by-step developer narrative — **preparing** a build host with `make prepare` (Go
modules, Wails CLI, Xcode Command Line Tools / GTK3+WebKitGTK packages / WebView2 guidance),
**building** the macOS, Linux and Windows binaries, and **packaging** them with `make deploy` — see
[packaging/README.md](packaging/README.md). The self-deployment packages written to `deploy/` carry
their own short install guide, [deploy/README.md](deploy/README.md). The summary below is the short
version.

## Packaging and deploying (`deploy/`)

`make deploy` builds all three targets and runs `packaging/package.sh`, which writes these packages to
`deploy/`:

| Package | Platform | Binary inside | Size |
|:---|:---|:---|:---|
| `shooterslog-macos-arm64-<version>.zip` | macOS on Apple silicon | `shooterslog.app/` (bundle, `Contents/MacOS/shooterslog`) | ~4 MB |
| `shooterslog-windows-amd64-<version>.zip` | Windows on amd64 | `shooterslog.exe` | ~5 MB |
| `shooterslog-linux-amd64-<version>.zip` | Linux on amd64 | `shooterslog` (ELF, executable) | ~4 MB |

Each zip also contains: 
- `config.json` (the clean default settings from `config.Default()`), 
- `License.md`,
- `logbook.md` and 
- `README.md`, 

all at the top level of the archive — **no enclosing folder** — so extracting a package into a directory places the app and its documents directly there. Unpacked copies of the same three packages (`deploy/shooterslog-macos-arm64-<version>/`, `deploy/shooterslog-windows-amd64-<version>/`, `deploy/shooterslog-linux-amd64-<version>/`), `deploy/README.md` (deployment steps) and `deploy/SHA256SUMS` (hashes of the zips) are written beside them. The version is the `VERSION` in `Makefile`, e.g. `0.22.7.1`. `deploy/` and the built binaries are ignored by git.

**Self-deploying into a root directory:**

1. Copy the package for your platform (e.g. `deploy/shooterslog-windows-amd64-<version>.zip`) into the folder you want
   to become your logbook root.
2. Extract it in that folder (`shooterslog` for Linux keeps its executable bit in the zip).
3. Double-click the app — `shooterslog.app` on macOS, `shooterslog.exe` on Windows, `shooterslog` on Linux.

The app finds `config.json` beside it (its `-root` default searches the executable's folder and ancestors), so it anchors to that directory; on first start it bootstraps `index.json` (`{"entries":[],"rifles":[]}`), `data/` (with `data/report/` for saved report PDFs) and `rifles/` there. That folder is then a self-contained logbook. (The zip packages are what you copy to deploy; the unpacked folders in `deploy/` are the same contents ready to inspect or run directly.)

---

## The window at a glance

Most of the information on the left bar is input/source, **most, not all ;)** of the information on the right is output/results.

```
┌ title bar ────────────────────────────────────────────────────────────────────────────────────┐
│ Logbook             │ Logbook · Report ×                │ …entry name… │[Report] [Settings…]  │
├ sidebar (left) ─────┬ canvas (middle) ──────────────────┬ cards (right)───────────────────────┤
│ Entry               │ toolbar: Look · Set reference ·   │ Entry                               │
│ Target Page         │ Point of aim · Mark impact ·      │ Conditions                          │
│ Targets on Page     │ zoom − % + Fit wheel · rotate ↺90°│ Page                                │
│ Photos              │                                   │ Load                                │ 
│ Chronograph File(s) │                                   │ Group                               │
│ Chronograph Mappings│ the photograph of the page        │ Chronograph                         │
├─────────────────────┴───────────────────────────────────┴─────────────────────────────────────┤
│ status bar: the last thing that happened                                                      │
└───────────────────────────────────────────────────────────────────────────────────────────────┘
```

The **sidebar** chooses what you work on; the **canvas** is the page itself (marks are made on it); the **cards** are the record of what is selected. The sidebar headings pluralise with their contents (`Entry`/`Entries`, `Target Page`/`Target Pages`, and `Target on Page`/`Targets on Page` on paper or `Plate`/`Plates` on steel). 

Expanded sidebar sections share the available height: short lists keep their rows, taller lists take the remaining space and scroll only when their rows do not fit; collapsing a section hands its space to the others, and expanding one takes space back and adds scroll bars where needed. The entry name in the title bar is renamed by **right-clicking** it. 

Drag the divider beside the left sidebar or the right-hand cards to resize either panel (the widths are remembered in the window). Edits write as you go; the Entry name turns red while changes have not been confirmed by *File ▸ Save* (⌘S), which also commits a field still being typed in and clears the red.

On the **first start** (while `config.json` has no `welcomeSeen: true`) ShootersLog opens the one-time **Getting Started** screen in the centre of the window — white on black in dark mode, black on white in light mode — with a note at the top that its contents come from `Getting_started.md` in the logbook root (read from disk at runtime, never compiled into the binary; `package.sh` ships the file beside the app). 

It walks through building a rifle (`File ▸ Rifles…`), creating the first Entry, adding a Target Page and its Targets on Page or Plates, importing chronograph files (optional), setting each Target on Page/Plate's load, and matching chronograph shots to targets/hits. Closing it writes `welcomeSeen: true` to `config.json` so it is not shown again; reopen it any time from **Help ▸ Getting Started**, or edit `Getting_started.md` directly.

---

## Sidebar

### Entry

The entries in the logbook's `data/` folder, ordered by **Settings ▸ Behaviour ▸ Entry order** (`date_desc` newest first by default, `date_asc` oldest first, or location A–Z/Z–A followed by date newest/oldest first). The open one is highlighted; `+` creates one; `−` deletes the entry and **everything in its folder** (with a confirmation that says so).

Required to make a new entry: **date**, **location**, **shooter** — the three that also name its folder under `data/` (`ddmmyyyy_location_shooter`). The **Date** field in the New entry and Rename entry dialogs is a text field shown in the configured **Settings ▸ Behaviour ▸ Date format** (`dd/mm/yyyy` or `mm/dd/yyyy`) rather than the browser's native date layout. With **Show hints** ticked (default), the New entry dialog explains each box and adds a **What next?** guide through Target Page, Rifle, Load, Reference and Targets on Page, and the status bar points to the next step after creating the entry/page/target or adding the photo.

### Target Page

The **Target Pages** of the open entry: each is one distance, either paper or steel. `+` first asks the **type** — **Paper target** or **Steel / plate** — then the **distance in metres**, then the **target page label** (prefilled `<target number> - <distance> m - `, with the free comment typed after the final dash). A paper Target Page creates after the label and opens the photograph panel for it; a steel Target Page has no paper photo, reference or scale (an optional visualization picture can be added to each plate in the Steel card) and starts with its first **Plate 1** ready. `−` deletes the Target Page and everything under it; on a paper page the photograph stays in `source_artefacts/`. The current Target Page's name is shown in the title bar beside the entry name with a dotted underline; **right-click it** (or double-click the row) to rename the page.

A paper Target Page row shows its label and, in brackets, what it still lacks: `(no photo)`, `(no scale)`, or both; a steel Target Page row shows `· steel`. Drag a Target Page row up or down to reorder the Target Pages in the entry (and in the report).

### Targets on Page / Plates

Below the selected Target Page are the **Targets on Page** of a paper sheet (one per bull/aim) or the **Plates** of a steel Target Page (Plate 1, Plate 2, …), whichever the selected Target Page holds. The heading is **Target on Page** / **Targets on Page** on paper and **Plate** / **Plates** on steel. `+` adds one; double-click a row to rename it; `−` deletes it and its holes/shots. Drag a row up or down to reorder the Targets on Page/Plates (the target numbers follow the new order); on paper targets the `№` button shows or
hides that target's number on the photograph. On a steel Target Page a plate row shows its hits/shots.

### Photos

The entry's **interesting photos taken during the entry** (`photos/`) **and every overlay the Export button has written** (`output_artefacts/`, marked with an `export` badge), with their sizes. 

Steel plates' visualization pictures are stored in `photos/` too, but are deliberately not listed here: that section is only for the entry's interesting photos and overlay exports — plate visuals belong to their plate and are managed from the Steel card. So an exported target appears here by itself as soon as it is exported. Click a name to view it full size the tooltip shows the path, e.g. `output_artefacts/50m_t1_…_overlay.png`); `−` deletes that file from its folder. `+` imports a picture into `photos/` (the platform's own panel in the window). These are **not** page photographs — a page's photograph is chosen in the Target card.

### Chronograph File(s)

The files in `chrono/`, each with its extension as a badge and the number of sessions it provides. Hovering shows which targets read a file, target by target — e.g. `Target: page2 50 m / Target 1 ·Target: Matroos 25 m / Targets 1, 2, 3, 4` — because a "Target 1" on two targets is two different targets. Only the file the targets actually read (the session's primary — the XLSX in this record) is highlighted; the CSV and FIT of the same session are dimmed as *another encoding* and clicking them changes nothing (no target is pointed at them, no mapping moves). 

Click the primary file to make it the one the selected target reads; if the target already reads another session, the app asks first before moving it. `+` imports one or more files at once (CSV, XLSX, FIT, Labradar, MagnetoSpeed): the window opens the platform's multiple-file panel so you can navigate to a folder and select several files (shift/⌘ click); the browser version uses a multiple-selection file input. 

Each file is imported in turn, the encodings of one session fold together, and the status bar/popup reports the count or any files that failed. `−` removes a file, and with it the session unless another file of the same session remains.

### Chronograph Mappings

The shots of the session the selected target reads, as a table: shot number, velocity, time.

- **`Target 1 reads shots [n] –m of N`** — the first shot this target takes and how many follow from the holes it has. One session can serve several targets: target 1 takes 1–5, target 2 takes 6–10.
- **Drag a row** to reorder the session (the shot numbers follow the new order).
- **Press and hold a row, drag it onto the shot table (right)** and let go to bind one hole to one shot.
  While you hold and drag, a small **envelope** carrying the shot (`18 · 2795.8 fps · 09:11:45`) follows
  the mouse, and the hole you are over is outlined; letting go over another Chronograph Mappings row reorders the
  session instead.
- **Drag a Chronograph File row (left) onto the shot table (right)** to map that file's
  **first available records, one for one and in order**, onto the table's shot rows. The same
  **envelope** shows the file name and record count while you drag and the shots table is outlined
  as the drop target. Records already assigned to another target/plate using the same session are
  skipped: dropping a 10-record file on a 5-row table maps the first 5 available records in order
  (records 1–5, or records 3–7 if records 1 and 2 are already assigned elsewhere) onto rows 1–5.
  The drop needs at least as many available records as shot rows; with too few, nothing changes and
  the status bar explains why. Each row keeps its existing hit/miss or hole geometry and takes the
  file's record for its place in the table; the target then reads that file from its first record.
  This works on both paper Targets on Page and steel Plates.
- **Hover the shot table's shot, time or velocity cell** to light the matching record in the Chronograph Mappings list; the cell's tooltip names the shot and the chronograph file it comes from (`shot 3 of Rifle_session_started_at_07-44_2026-12-12_07-44-14.xlsx`).
- **Hover any shot table row** to also put a frame around the matching primary line in the **Chronograph Files** list — even when that file is not the one currently selected in the sidebar — so a reading from another chronograph file is visible at a glance.
- Click a row to highlight the hole it belongs to (or, in *Mark impact* mode, to choose the shot the
  next hole will be bound to).
- **A shot record belongs to one target/plate/hole only** within its session. Records already assigned to another target or plate using the same chronograph file are shown greyed out in Chronograph Mappings with `· locked: `<owner>`` in the row and named in the tooltip/status message; their records cannot be clicked, dragged or bound. Unticking a record on the plate that owns it frees it again immediately (the row updates before the save round-trip), so it can be ticked again unless another target/plate still maps it. A paper target's holes count as mapping their slice of the session. A target's **first shot** range cannot be moved onto records already used elsewhere, and a new paper target starts after the last shot already used in that session.
- The list **starts at the target's first shot**: choosing a target (or changing its first shot) puts that shot at the top, so shots 3, 4 and 6 are visible together instead of only the last one. Within the same slice, marking holes only scrolls far enough to keep the shot being read in sight; that row carries a blue edge.
- Which rows are lit follows the **shots the holes actually read**, not just the first-shot range: if hole 3 of Target 4 was linked to shot 15, rows 10, 11 and 15 are lit, 12 is not, and the header reads `holes read 10, 11, 15`.

---

The **Entry** name at the top (and its row in the Entry list) is white in the dark theme and black in the light theme. As soon as anything is edited it turns **red** and stays red until you save — **File ▸ Save** or **⌘S** — when it goes back to normal. (Edits also write to disk as they happen, so nothing is lost; ⌘S commits a field still being typed in and clears the mark.)

## The cards (right)

### Entry

| Field | Meaning | Needed | On disk |
|:---|:---|:---|:---|
| date | the day | yes | `entry.date` (`yyyy-mm-dd`) |
| shooter | who shot it | yes | `entry.shooter` |
| location | range or place | yes | `entry.location.name` |
| Lat / long | the place on a map; **click the label** to open Google Maps at those coordinates (or search the location name) in the browser chosen in **Settings ▸ Behaviour ▸ Browser app** (blank = system default) | no | `entry.location.latitude` / `longitude` |
| altitude | height above sea level, shown in **m** or **ft** (per-entry unit picker; always stored in metres). **lookup** sources it from the latitude/longitude using Open-Meteo's elevation service; it is also filled automatically when both coordinates are entered while altitude is blank | no | `entry.location.altitude_m` |
| note | free text for the day (three lines) | no | `entry.note` |

Changing date, location or shooter **renames the entry's folder** (ask first; a name already taken
gains `_2`).

### Conditions

The day's weather and geometry — one set for the whole day. All optional, all in the units chosen for their quantity (each measured row has its own unit picker, which applies to this entry only; humidity is a percentage):

| Field | Meaning | On disk |
|:---|:---|:---|
| Temperature | air temperature | `conditions.temperature_C` |
| Air pressure | barometric pressure | `conditions.airPressure_hpa` |
| Humidity | relative humidity % (0–100) | `conditions.humidity_percent` |
| Wind speed | at the firing point | `conditions.wind_mps` |
| Wind direction | degrees | `conditions.windDirection_deg` |
| Shooting dir | the direction the shooter faces | `conditions.shootingDirection_deg` |
| Inclination ± | up or down slope, degrees | `conditions.inclination_deg` |
| Wind ref | what the wind direction is measured against: `compass` (from north) or `shooting` (0 = from straight ahead) | `conditions.windReference` |

**Humidity and altitude notes.**

- **Humidity** is relative humidity as a percentage (0–100), typed directly in the **Humidity** row
  (`conditions.humidity_percent`). It has no unit picker; it feeds the moist-air density used for
  **speed at target**, **time to target** and the **supersonic→transonic** boundary, and prints in
  the report. Clear the box to remove the value.
- **Altitude** (height above sea level) lives on the Entry card, not under Conditions, because it
  belongs to the place: `entry.location.altitude_m`, always stored in **metres**. The row's
  **m / ft** picker is a per-entry display/input choice (`units.altitude`) and changes only how that
  entry shows it. **lookup** asks the server's Open-Meteo elevation lookup for the current
  latitude/longitude (`GET /api/elevation?lat=&lon=`); it also fills automatically when both
  coordinates are entered while altitude is blank. The lookup needs internet; if it fails the
  status bar says why and the record still saves. The report prints altitude in the entry's
  altitude unit.
- **Weather sources for Conditions.** Conditions can be filled three ways: **(1)** manual user
  entry in each row; **(2)** the **get weather** button in the Conditions heading, which calls
  `GET /api/weather?lat=&lon=&date=&time=` for the entry date and coordinates and fills
  temperature, air pressure (station pressure), humidity, wind speed and wind direction (compass)
  from Open-Meteo's free historical archive (`archive-api.open-meteo.com/v1/archive`), falling
  back to Open-Meteo's forecast endpoint for dates the archive does not cover yet. It picks the
  hourly reading nearest the first chronograph shot time, or 12:00 local when the entry has no
  chrono shots; it can also fill a blank altitude from the service's `elevation`; **(3)** an
  environmental meter log: choose the meter in the **device** row of Conditions — **Kestrel**
  (Kestrel LiNK CSV), **Calypso Mini All-in-One** (Anemotracker CSV) or **VORTEX ACE Ballistic
  Weather Meter** (GeoBallistics CSV) — then use the **Environmental** row. `+` opens an upload
  dialog where you can pick the device and optionally give the **make/model** and **version** at
  upload time, or leave them blank to use **Settings ▸ Behaviour ▸ Weather device versions** for
  the entry date; choose the `.csv`/`.txt` log in the platform's file panel (or the browser file
  input in devserver), and `−` removes it. Files are stored with the entry in
  `data/<entry>/kestrel/<file>`, `data/<entry>/calypso/<file>` or
  `data/<entry>/vortex/<file>`. Device CSV layouts vary by model, firmware and app version and
  there is no single official public spec, so the reader is tolerant: it finds the header row,
  reads the units row (or units in the headings), accepts comma/semicolon/tab exports and either a
  combined timestamp (including UTC/offset timestamps) or separate date/time columns, reads
  Temperature, Relative Humidity, Station Pressure (preferred over Barometric Pressure), Wind
  Speed, Compass Magnetic Direction / Wind Direction and Altitude (plus common aliases such as
  Temp, Wind Spd, Compass Direction), ignores gust/dew-point/wet-bulb/derived columns, and
  converts °F/°C, inHg/hPa/psi/mbar/mmHg/Pa, mph/m/s/km/h/ft/s/knots and ft/m to SI. Choose the
  file in the **Environmental** dropdown; the **reading** dropdown lists its timestamped readings
  with the one nearest the first chronograph shot time (or 12:00) preselected; **apply** fills
  Temperature, Air pressure, Humidity, Wind speed and compass Wind direction in Conditions (and a
  blank altitude if the reading has one). **Device versions:** **Settings ▸ Behaviour ▸ Weather
  device versions** records, per device, the make/model and version with the **change date** it
  took effect (adding the same date again updates it; `−` removes an entry). When a reading is
  applied, the device, model, version, version change date, file path and reading timestamp are
  stored in the entry's `logbook.json` under `conditions.weatherSource` (and printed on the
  report). Device logs are exact-time series, whereas Conditions is one set per Entry day — the
  chosen reading becomes that entry's Conditions; per-shot conditions are not stored yet. Other
  free public historical sources for the same job include **NASA POWER**, **Meteostat** and
  **NOAA ISD**, but Open-Meteo's archive (ERA5) is the one used here because it needs no API key
  and takes coordinates and a date directly.

### Target

| Field | Meaning | Needed | On disk |
|:---|:---|:---|:---|
| kind | **paper** or **steel / plate** (optional visual picture) | yes | `shotPlaces[].kind` |
| distance | firing point to paper/steel (m / yd / ft) | yes | `shotPlaces[].distance_m` |
| reference | the known length on the paper used to scale the photo | paper, for any mark | `reference.length_mm` |
| scale | derived: pixels per millimetre | paper | `shotPlaces[].pxPerMm` |
| targets on page / plates | how many Targets on Page (paper) or Plates (steel) this Target Page holds | — | `shotPlaces[].targets` |
| photo | paper only: the photograph; click the name to open it, **Replace…** to choose another | paper | `shotPlaces[].photo` (+ `photoSource`, the upload) |
| visual | steel plate only: optional visualization picture (plate or range), with **+ / −** controls in the Steel card; stored in the entry's `photos/` folder | no | `targets[].visual` |

The reference is set on the canvas: *Set reference*, click the two ends of a known length, type what it is in millimetres. Nothing can be measured until it is set.

### Steel / plate targets

A **steel / plate** target is for shooting steel with no paper target and no geometry: no measurement photo, reference, scale, aim/POI or overlay (an optional visual picture is just for reference). The target still carries its **distance** (for time to target, speed at target, Mach transition and spin) and can hold **multiple plates** (`Plate 1`, `Plate 2`, … — one target per plate or string, renamed by double-clicking its row).

- **Each plate is a full target.** It has its own **Load** card — the linked rifle/library selection, gun/calibre, bullet, powder, charge, COAL, brass, primer, units, powder fill, load file and the **copy #** dropdown from another plate on the page — exactly like a paper target. The report and RTF/Word export print each steel plate's target/load table.
- **Visual picture.** A steel plate can carry an optional picture — the plate being shot at or a reference plate — purely as a visualization: select the plate and use the **visual** row in the **Steel** card (`+` to add/replace, `−` to remove; click the filename to view). The picture is stored in that entry's **`data/<entry>/photos/`** folder as `photos/steel_<plate-id>.<ext>` (the same entry photo library as other pictures) and shown in the stage area; it is not used for geometry, the overlay or the report.
- **Pick the session and its shots.** A steel plate starts with no session. Select the plate, then **click a
  chronograph file** in the left **Chronograph File(s)** list. The **Chronograph Mappings** list then
  shows that file's shots (scrolled to the records already selected for the plate/target when you
  open it). **Click anywhere on a record row to tick/untick it** for the plate — the `☐`/`☑` glyph
  at its right is only the selected-state indicator, not a separate checkbox control. You can also
  **drag a record onto the steel shot table**: drop it on the
  **column headings** to add a new record row, or drop it on an **existing row** to replace that
  row's record. Each ticked/dragged record is stored on the plate's impact with that file's
  `dataset` id and shot number, so a plate may take shots from several files (clicking another file
  switches the list without clearing what is already ticked). Dragging a **Chronograph File** row
  onto the steel shot table maps that file's first available records in order onto the plate's
  rows (records already assigned elsewhere are skipped; at least as many available records as rows
  are needed — the same drop as paper targets).
  Clicking a linked number in the steel
  shot table's **shot** column unlinks that record from the row (the hit/miss row stays), and rows
  can be reordered by dragging them up/down as the hits were recorded. Nothing is seeded
  automatically; several plates can share one session by picking different records: a record ticked
  on one plate is greyed and locked on the others (with its owner shown as `· locked: …`) and can
  only be unticked on the plate that owns it. The shot table shows the selected shots across files
  with their shot number, time and velocity.
- **Hit / Miss per shot.** Every row has a **HIT / MISS** toggle; click it to record whether
  that shot hit the plate. The `counted` tick excludes a row from the statistics (misses stay part of
  the shot count; an excluded shot is neither a hit nor a miss). Deleting a row (`−`) removes it from
  the plate without touching any chronograph file.
- **Shots without a chronograph.** A steel plate does not need chrono data. Use the **+** in the **Steel · Plate** card heading (above the Chronograph card) or the **+** above the shot table to add a row with no chronograph record (`datasetShot: -1`), then set **HIT / MISS** (and `counted` if needed) — add one row per shot fired. These rows count in the Steel card's shots · hits · misses · hit %, count as rounds fired in the rifle's shoot history, and print in the report with blank time/velocity; the Chronograph card stays empty for them. A chronograph record can be linked later by dragging its row onto the unlinked shot row.
- **What the cards show.** The **Steel** card shows shots · hits · misses · hit %, and its visual picture; the **Chronograph** card shows the selected chronograph values; the Group card and all group statistics (ES, W/H, MR, POI, ATZ, CEP) are absent because there is no paper geometry. The canvas and toolbar are replaced by a steel summary of the page.
- **Exports.** **Tools ▸ Export ▸ Overlay** is refused for steel pages (there is no overlay picture). The report/RTF/Word export prints the page as steel: target/load tables, a hits/misses/hit % summary, the chronograph table and a shot table with a **hit** column instead of x/y.
- **Rifle shoot history** counts all non-ignored steel shots (hits and misses) as rounds fired.
- **Mix.** A single entry can contain both paper and steel pages; the two kinds coexist independently.

### Load · \<target\>

The rifle and the load that made the target's holes. Everything except the gun and calibre is optional; the fields with a unit picker are stored in the entry's units on disk and in SI in memory.

| Field | Meaning | On disk |
|:---|:---|:---|
| gun | the firearm (name) | `target.gun.name` |
| caliber | cartridge designation, e.g. `6.5CM`. When the active **caliber library** in Settings has records (ChamberSim or GRT), this is a dropdown of its calibers (current off-list values and Custom… stay possible); choosing one fills the target's bullet diameter. Changing to another cartridge when load data exists asks **Keep load / Clear load / Cancel**; without a readable library it is plain manual text | `target.caliber` |
| bullet make | projectile manufacturer. When the active **projectile library** in Settings has records (ChamberSim `data/projectiles/*.json`, GRT `projectiles/*.projectile.xml` or GRT SQLite), this is a dropdown of its manufacturers; without a readable library it is a manual text field. Custom… stays available | `load.bulletMake` |
| bullet diameter | bullet diameter. When a rifle is selected its `rifle.json` `bulletDiameter_mm` is imported; editing the caliber fills it from the active caliber library (e.g. 6.5 Creedmoor → 6.71 mm). It can be zeroed to clear it | `target.bulletDiameter_mm` |
| bullet model | projectile model. Dropdown of the chosen manufacturer's models from the active projectile library under the same conditions, filtered to bullets whose `gdia` matches the target's **bullet diameter** (0.013 mm tolerance for inch conversions/rounding). When the typed diameter is the cartridge's **bore** diameter (e.g. 6.5 mm for 6.5 Creedmoor), the active caliber library (ChamberSim `data/calibers/*.json`, GRT `calibers/*.caliber` or GRT SQLite) resolves it to the **groove** diameter (6.71 mm) so the matching 6.5 mm bullets are listed. With no bullet diameter, selected rifle or recognised caliber, all models for the make are listed so picking one fills the diameter and mass. Every option shows `model · calibre designation · weight` (e.g. `ELD Match Extremely Low Drag Match 26333 · .264 · 147 gr`), and picking one fills mass, length, G1/G7 BC, tail data and the target's bullet diameter. Without a readable library it is a manual text field | `load.bulletModel` |
| bullet mass | projectile weight (gr / g). Dropdown of the library weights for the chosen make/model when the projectile library has records (with its unit picker); otherwise the manual number entry. Choosing **— no mass —** or entering 0/blank via Custom… clears it | `load.projectileMass_gr` |
| bullet G1/G7 BC | G1 and G7 ballistic coefficients, two equal boxes either side of a `/` (label `bullet G1/G7 BC`), with a clickable **(i)** hint explaining BC and the G1/G7 models | `load.g1BC` / `load.g7BC` |
| bullet length | projectile overall length (a length with its unit picker) | `load.bulletLength_mm` |
| bullet lot | projectile lot number, listed right above powder make | `load.bulletLot` |
| powder make / model | propellant make and model. When the active propellant library has records (ChamberSim's `data/propellants/*.json` or GRT's SQLite database), these are dropdowns of its makes and models; picking one snapshots the powder record (`pcd` bulk density, `pc`, `Qex`, burn parameters, source) into `load.powder`. Without a readable library they are plain manual text fields. Custom… and an older `propellant` string still work | `load.powderMake` / `powderModel` / `powder` |
| powder charge | charge weight (gr / g) | `load.charge_gr` |
| powder lot | propellant lot or serial, listed above COAL | `load.powderLot` |
| COAL | cartridge overall length, with a clickable **(i)** hint on COAL, feeding, pressure and load data | `load.coal_mm` |
| ogive | ogive measurement (CBTO / comparator reading; a length), with a clickable **(i)** hint on ogives and CBTO | `load.headspace_mm` |
| case headspace | case headspace / shoulder datum (a length), with a clickable **(i)** hint on shoulder bumping and datum measurement | `load.shoulder_mm` |
| neck tension | neck tension / bullet-to-neck interference (a length), with a clickable **(i)** hint explaining interference fit and mandrels | `load.neckTension_mm` |
| neck wall thickness | brass neck wall thickness (mm / in), listed under neck tension, with a clickable **(i)** hint on turning necks, OBM, clearance and micrometers | `load.neckWallThickness_mm` |
| brass make | case make | `load.brassMake` |
| brass case length | case length from head to mouth (mm / in), used with bullet length and COAL to find seating depth/bullet intrusion; also imported from a `.csrload` | `load.caseLength_mm` |
| brass case volume | usable case capacity (ml / cm³ / grains of water) | `load.caseVolume_ml` |
| brass lot | case lot number, listed right above primer make | `load.brassLot` |
| primer make / model | primer make and model | `load.primerMake` / `primerModel` |
| primer lot | primer lot | `load.primerLot` |
| load source | `chambersim`, `grt`, `quickload`, `slload`, `manual`, `other`; an unchanged load from a `.csrload`, `.grtload`, `.dat` or `.slload` file shows that extension as a **link** (e.g. `.csrload`) that shows the stored file in the platform’s file manager (**Show in Finder** via `open -R` on macOS, **File Explorer** `/select,` on Windows, folder via `xdg-open` on Linux; browser fallback opens the in-page load browser at the file). Editing any load field clears the path and shows `manual` with no link | `load.source` / `load.path` |
| powder fill | estimate of how full the brass case is, directly above **load source** and the **Load…** button. `powder volume (mL) = charge_gr × 64.79891 / pcd_kg_m3`; `available volume = brass case volume − bullet volume seated inside the case`; `fill % = powder volume / available volume × 100`. Seating depth is `case length + bullet length − COAL` (fallback: the load file's `gdepth`); the bullet tail/boat-tail (or hollow base), cylindrical shank and — when the ogive/CBTO reading allows locating where the ogive starts — any ogive inside the case are subtracted. Over 100% appends **(C)** in red; the unit dropdown switches the free/over amount between **ml** and **gr** (grains of water), and hover the value for the inputs. ChamberSim reports the same ratio as its **Load ratio** in the result panel and ladder table (`charge / (bulk density × case volume left by the bullet)`). The percentage (rounded to two decimals) is stored as `load.powderFill_percent` in `logbook.json` and refreshed whenever the load/geometry changes; it is omitted when not computable | stored `load.powderFill_percent` (derived)
| file | the right-hand Load card no longer carries **Load… / Save… / Open in…** buttons. Use **Tools ▸ Import ▸ Load…** to load a `.csrload`, `.grtload`, QuickLOAD **`.dat`** or ShootersLog **`.slload`** into the selected target/plate, **Tools ▸ Export ▸ Load…** to save the current Load card as a reusable `.slload`, and **Tools ▸ Open ▸ ChamberSim / GRT / GMP / QuickLoad** to open the current load (or launch the program) — Open items are greyed out until Settings has both Home folder and Program/binary for that program | `load.path` |

A load file is a **pointer — to a local copy**: choosing a load copies the file into the entry itself,
under `data/<entry>/loads/<target>/<target or plate>/<file>` (ChamberSim, GRT, ShootersLog or another configured type),
and the record keeps that relative path plus the numbers read from it. The source can change later;
the local copy stays the version that was used. **Tools ▸ Import ▸ Load…** / **Tools ▸ Open ▸ …** resolve that path
inside the entry.

**Reusable loads (`.slload`).** **Tools ▸ Export ▸ Load…** saves the current target's complete right-hand Load card as a ShootersLog `.slload` JSON file: `format: "shooterslog.slload"`, `version`, `saved_at`, a title, the cartridge **caliber** and  **bullet diameter**, the target's **gun** (id/name), a **rifle snapshot** when a rifle profile is linked (name/make/model/calibre, bullet diameter, **barrel length `barrelLength_mm` and twist `twistLength_mm`**, barrel grooves/twist direction, action, chassis, zero range and notes — no serial numbers, licence details or photos; if no linked rifle profile, the target's gun name/calibre and barrel/twist values form the snapshot), and the full **load** (`LoadRef`: bullet make/model/lot/mass/length/BCs/tail/material, powder make/model/lot and `powder` data snapshot, charge, COAL, ogive, case headspace, neck tension, neck wall thickness, brass make/lot/case length/case volume, primer make/model/lot, seating depth, source, note, powder fill). 

**For a manual (or ShootersLog-defined) load, barrel length and twist are excluded from `load` and live only in `rifle`; a payload imported from `.csrload`/`.grtload`/QuickLoad keeps those fields as received under `load` as well.** The native save panel starts in `<logbook root>/loads/` and defaults to `<caliber>_<bullet weight>.slload` (for example `6.5_Creedmoor_147.slload`); the `title` and `load.title` are regenerated from the current calibre/bullet/powder/charge, never kept from an older file. 

The browser fallback writes a unique file there. Saved `.slload` definitions in the logbook's own `loads/` folder are automatically visible to **Tools ▸ Import ▸ Load…** without editing `loads.roots`. Loading a `.slload` replaces the target's load with the saved definition (`load.source = "slload"`, local copy path in the entry), sets the target's calibre/bullet diameter and rifle context, and keeps an existing linked rifle when the cartridge matches; a different cartridge shows the usual **Keep / Switch / Unlink** dialog. The target load's working barrel length/twist are taken from the target's active linked rifle (or the `.slload` rifle snapshot when there is none). A linked rifle with the same id in this logbook is reused when present, otherwise the saved gun name is shown. Editing any load field afterwards turns the source to `manual` as usual, while **Tools ▸ Export ▸ Load…** can store it again as a new definition. `.dat` and `.slload` files are always accepted by the load picker (`loads.extensions` gains `.dat` and `.slload` automatically) and the root `loads/` folder is ignored by git.

From a ChamberSim `.csrload` it reads — beside title, bullet, powder, charge, COAL, mass and diameter — the ballistic coefficients (`g1bc`, `g7bc`), bullet length (`glen`), case volume (`casevol`), and also keeps a few details the card does not show: case length (`caselen`), seating depth (`gdepth`), barrel length (`xe`), twist length (`twistlen`), bullet tail height/diameters/type (`gtailh`, `gTailDiaA`, `gTailDiaB`, `gTailType`), UBCS code, material and the bullet/powder lot ids (`lotid`), stored as `caseLength_mm`, `seatingDepth_mm`, `barrelLength_mm`, `twistLength_mm`, `bulletTail_mm`, `bulletTailDiaA_mm`, `bulletTailDiaB_mm`, `bulletTailType`, `bulletUBCS`, `bulletMaterial`. It also reads the `<propellant>` block beside make/model/lot — `pcd` (bulk density, kg/m³), `pc` (material density), `Qex` (energy content, kJ/kg) and the burn parameters (`Ba`, `k`, `a0`, `a1`, `z1`, `z2`, `eta`, `pt`, `tcc`, `tch`) — and snapshots them into `load.powder` (`mname`, `pname`, `pcd`, `pc`, `Qex`, …, `source: "load file"`).

When the file names its cartridge, the target's **caliber** is set to that cartridge as well (even if the target previously had another caliber), so later rifle changes compare against the loaded load.

If a rifle is linked and the file's cartridge differs from that rifle, the file is checked before it is copied into the entry and a warning offers **Keep rifle** (cancel the import), **Switch to &lt;matching rifle&gt;** (when a rifle profile with the file's cartridge exists, preferring the file's `GunName`), or **Unlink rifle & import**.

From a QuickLOAD `.dat` saved load (plain `name=value` lines in Latin-1/Windows-1252 with decimal commas; a file is a QuickLOAD load when it carries `pattyp`, `bultyp` and `pulver`) it reads the cartridge (`pattyp`, without a trailing `(CIP)` or leading inch-caliber point), the bullet description and maker from `bultyp` (the first `key=value` occurrence wins), bullet diameter (`buldia`, inches → mm), bullet mass (`bulgew`, gr), bullet length (`bullen`, inches → mm), case length (`hullen`), COAL (`patlan`), seating depth derived as `hullen + bullen − patlan`, case volume (`volful`, grains of water → ml), G1 BC (`mulbc1`), barrel length (`laflen`, inches → mm), powder (`pulver`) and charge (`powwht`, gr). It **does not read QuickLOAD's `.bul`/`.pro`/` vol` databases**: those stay QuickLOAD's own data files, and a `.dat` that is not a QuickLOAD load (e.g. a `User Data:` report export) is refused and its copied file removed.

**Load data libraries come from one active source per category.** Settings ▸ Programs holds the program base folders and binaries (with Browse… buttons) and the **Load data sources**: the active source for **Projectiles**, **Calibers** and **Propellants** (`Auto`, `ChamberSim`, `GRT`, [GMP (GRT Multi Platform)](https://github.com/XquiziT-Arms/GRTMultiPlatform/blob/master/README.md) or `Manual only`), plus optional explicit paths for ChamberSim's data folder, GRT's projectiles XML/JSON folder, GRT's plain SQLite database and **GMP's data folder**. The program/binary may be a `.app`, executable or shell script and may live outside the Home folder: a full binary path stays the launch pointer while Home is the base folder searched for data. Blank paths are found by **crawling the Home folder** (and nearby ancestors) for `projectiles`, `calibers` and `propellants` folders in either **JSON or XML**, and for GRT SQLite databases anywhere under the base — so ChamberSim's fixed layout and GRT's varying layouts both work. Only the active source is read, so the same bullet is not listed twice; without a readable library the Load card's powder/bullet/caliber fields render as plain manual entry boxes.

**ChamberSim.** Its **propellant library** is read straight from `data/propellants/*.json`, the **projectile library** from `data/projectiles/*.json` through `/api/projectiles`, and the **caliber library** from `data/calibers/*.json` through `/api/calibers` — the ChamberSim application does not need to be running. With no explicit data folder, ShootersLog walks up from the ChamberSim home folder for those folders (and also checks `../data/...` beside the logbook). The JSON records carry bullet manufacturers, model names, weights, diameter, length, G1/G7 BCs, tail data and material, plus the C.I.P./SAAMI/wildcat cartridge records with their `c_F` bore and `c_Z` groove diameters, and `G1` bullet diameter for records without `c_Z`. Picking a powder snapshots its record with `source: "ChamberSim library"` into `load.powder`; picking a bullet imports make/model, mass, length, G1/G7 BC and tail fields and sets the target's **bullet diameter**.

**GRT.** GRT's projectiles, calibers and propellants are read without starting GRT. The resolution order is: an explicit **GRT plain SQLite database** path when configured; otherwise, when GRT is running, `GordonsReloadingTool.db` (or the version's GRT database) found anywhere under the GRT base; otherwise the decrypted **`GordonsReloadingTool.plain.db`** copy (made by GRT's `grt_decrypt_db.sh`); and finally the XML/JSON exports in a `projectiles`/`bullets` or `calibers`/`calibres` folder found under the base (and a `propellants`/`powders` folder for propellants if no database is readable).

Encrypted SQLCipher databases (the stock `GordonsReloadingTool.db`) are detected by their file header and skipped safely rather than causing an error. XML values are URL-decoded; exports that contain the same record more than once are deduplicated by the **full record contents** (manufacturer, model, diameter, length, mass, BCs, tail geometry and pressure), so two records with the same name but different associated data are both kept. Projectile and powder records carry `source: "GRT projectiles"` / `"GRT database"` in the snapshot.

**GMP (GRT Multi Platform).** GMP stores its libraries as GRT's own XML files: `Database/caliber.xml`, `Database/projectile.xml` and `Database/propellant.xml`. On macOS the shipped database lives inside the app bundle at `GRTMultiPlatform.app/Contents/MacOS/Database` (the `.app` is an ordinary folder, so ShootersLog reads it directly when the GMP binary/Home points at the bundle or its executable); on Windows and Linux it is the `Database` folder next to the program. The user's own entries are the same XML files in GMP's per-user folder — `%APPDATA%\GRTMultiPlatform` on Windows, `~/.config/GRTMultiPlatform` on Linux, `~/Library/Application Support/GRTMultiPlatform` on macOS — or a `UserData` folder next to a portable GMP. If the user edited the database in GMP (Extras ▸ Edit database), GMP uses the `Database` folder inside that user folder; the **GMP data folder** setting can point directly at that copy, at `GRTMultiPlatform.app/Contents/MacOS/Database`, or at any folder holding the XML files.

ShootersLog reads the edited user `Database` first (skipping the shipped copy when it has records), adds the user's own XML entries, and turns the XML into the JSON library records the page uses.

The **bullet make**, **bullet model**, **bullet mass**, **caliber** and **powder make/model** dropdowns appear only when their active library actually has records; the model list is filtered by the target's bullet diameter as above, and when the typed value is a cartridge's bore diameter (6.5 mm for 6.5 Creedmoor) the caliber record's groove diameter (6.71 mm) is also matched. Common abbreviations such as `6.5 CM` map to `6.5 Creedmoor`; `6 mm Creedmoor` uses its `G1` bullet diameter (6.17 mm).

Calibers absent from the catalogue and records without a diameter source fall back to the rifle's `bulletDiameter_mm` when selected or to the user choosing make+diameter or make+model. There is no comparable library for **brass** or **primers** — ChamberSim's `data/physical/primers.json` only holds start-pressure constants for the nine primer types, GRT's database has no brass/primer tables — so those fields stay manual.

**Each target may show its load in units of its own.** The unit picker beside a load value normally follows the settings (`Settings ▸ Units`); changing it here is saved **for that target only**, in the record as a deviation from `config.json` (`target.units`, e.g. `{"diameter": "mm"}`) — so on one page a 6.5 CM target's bullet diameter reads `6.5 mm` while a .308 target's reads `0.3079 in`, and the report prints each target's load in its own unit. Choosing the default again removes the deviation.

A load read from a file keeps its **load source** (`chambersim`, `grt`, `slload`, `quickload`) and its file extension label as a link until it is edited. The moment any load field is edited — powder, charge, a lot number, COAL, case volume — the source becomes `manual`, the file path is cleared and the link disappears, because the numbers are no longer the file's. Editing the rifle's own rows (gun, calibre, bullet diameter) does not touch it: those are the target's, not the load's.

**Typing the rifle once.** Every target/plate after the first carries **copy from…** in its Load heading: pick another target on the **same or a previous target** (options are grouped by target label) and its rifle/load are copied — gun, calibre, bullet diameter, every load field, lots, case volume and the target's unit overrides included. Everything that is this target's own stays: its point of aim, its holes/shots and its card placements. So target 1 can be typed in full, a later target or plate on that or the next distance made a copy of it — each edited afterwards without touching the others.

### Rifles (the rifle library)

The rifle library lives in `rifles/` at the logbook root — beside `config.json` and `index.json`, not inside `data/` (which holds the entry folders). Each rifle has its own `rifles/<name>_<caliber>/rifle.json` and `rifles/<name>_<caliber>/photos/`. Open the library from **File ▸ Rifles…**, from the **Rifles** button (browser), or from the Load card's rifle dropdown (**Manage rifles…**). **Tools ▸ Import ▸ Rifle…** copies a rifle data pack (`<name>_<caliber>/` with `rifle.json` and `photos/`) from another folder/computer into `rifles/`.

The dialog lists the rifles on the left with **+** (new) and **−** (delete); clicking a name shows its profile on the right in three tabs:

| Tab | Fields |
|:---|:---|
| **Rifle** | primary photo preview (managed in Photos), name, make, model, caliber (dropdown of the active caliber library when it has records; choosing one also fills bullet diameter when known, otherwise free text/Custom…), bullet diameter, zero range (number + `m`/`yd` picker), chassis make/model |
| **Barrel & Action** | action make/model, picatinny rail make, picatinny angle (number + fixed `MOA`), barrel make, barrel length, barrel grooves, barrel twist direction, barrel twist rate, barrel contour |
| **Trigger, Sights & Muzzle** | trigger make/model/weight, scope make/model/reticle, scope tube diam, scope sight height (clickable **(i)** hint), scope units (`moa`/`mrad`, clickable **(i)** hint), scope mount make/model/height, scope mount tube diam, scope mount cant (number + fixed `MOA`, clickable **(i)** hint), suppressor make/model, brake make/model |
| **Photos** | all rifle photos as a gallery: **Add photo…** selects **multiple** photos at once (first becomes primary if there is none yet), a star overlaid on each thumbnail (**★** primary, **☆** make this the primary — swaps it into the primary slot and moves the old primary into the extras), and a small **−** overlaid on each thumbnail removes it (removing the primary promotes the next one) |
| **Registration** | barrel serial number, action serial number, gun license number, gun license issue date, gun license expiry date, created (read-only), modified (read-only), notes |

- Every numeric measurement has a **unit dropdown**: it shows the default from Settings ▸ Units; choosing another unit stores an override on that rifle field (`units`, e.g. `{"barrelLength_mm": "in"}`) and changes only that field's display; values are kept in the base unit internally. **Picatinny angle** and **scope mount cant** are numbers with a fixed `MOA` label; **zero range** has its own `m` / `yd` picker (stored in metres, remembered in `zeroRangeUnit`).
- **Clickable (i) hints:** the circle **i** beside **scope sight height** explains the difference between mount height and sight height above bore; the one beside **scope units** explains MOA vs MRAD; the one beside **scope mount cant** explains intentional MOA/MRAD cant vs accidental side tilt. Hints open on click and close on a second click, outside click, Escape, scroll or tab change.
- **created_at** is set when the rifle is added and preserved on update; **modified_at** is stamped every time the rifle is saved. Entry records (`logbook.json`) carry the same two timestamps: `created_at` when the entry is made and `modified_at` on every save.
- The dialog can be **resized** by dragging the little tab in its bottom-right corner (min 640×420).
- **Save** writes the edited rifle to its `rifles/<name>_<caliber>/rifle.json` (renaming the folder if name/caliber changed); **Close** with unsaved changes asks before discarding; **−** asks before deleting (`Targets that used it keep the values already copied into their entries`).

**How the Load card uses it.** The Load card's top row is a **rifle dropdown**; selecting a rifle copies its basics into this logbook entry — `target.gun.id`/name (the link back to `rifles/`), `target.caliber`, `target.bulletDiameter_mm`, and the barrel length/twist values — so the user can still modify the copied values afterwards; the entry and the rifle library are separate copies.

If the newly selected rifle's **caliber differs** from the target's current caliber and the target has load data, a three-way dialog explains the mismatch (e.g. `.308 Win.` vs `300 PRC` — same bullet diameter, different cases, volumes and charges) and offers **Keep load and switch** (the focused default), **Clear load and switch** (clears bullet, powder, brass, primer, lots, COAL/headspace and any `Load…` pointer), or **Cancel**. A custom/unrecognised caliber is treated as a warning and also defaults to keeping the fields. Choosing the same cartridge (including aliases such as `6.5 CM` = `6.5 Creedmoor`) preserves the load and only refreshes the rifle-specific diameter, barrel length and twist. 
The same Keep/Clear/Cancel rule applies when the Load card's **caliber** dropdown is changed while load data exists; without a link the caliber is a plain manual field. Changing the target caliber away from the linked rifle's cartridge also unlinks that rifle. The **rifle** label itself is a link that opens the linked rifle's profile in the Rifles dialog; a small **↗** button beside the rifle dropdown does the same, and **×** unlinks the rifle profile while keeping the copied caliber, diameter and load values in the target (an unlinked gun name, e.g. from a load file, is shown as a plain **gun** row). Deleting a rifle removes its folder from `rifles/` but leaves the copied values in existing entries.

**Report tab (shoot history).** The rifle dialog's **Report** tab shows the cached per-entry shoot history — `date`, `location`, `shots` and a **Total shots** row — plus `shots N of M entries · updated <date>`.

- **Update** scans `index.json` and each entry's `logbook.json` and adds only entries not yet reflected (matching targets by `target.gun.id`; only **counted** holes — ignored/unmarked holes are left out — and entries with no counted holes for this rifle are skipped).
- **Count (reset)** clears the cached rows and scans every entry again.
- Both cache their result on the rifle in its `rifle.json` (`shotCount`, `shotCountUpdatedAt`, `shotUsage`) — the counter only changes when one of these buttons is pressed.
- **Print rifle report** is a dedicated print on the rifle page: it prints the rifle's information (including its primary photo stretched across the first page, units, dates and formatted dates) and its shoot history (date · location · shots), with **Total shots · Entries** in the summary at the top and the entries listed newest first, oldest last, using the configured paper size and orientation. **File ▸ Print…** (⌘P) does the same while the Rifles dialog is open; **File ▸ Save As…** (or **Tools ▸ Export ▸ Rifle…**, which first shows the rifle list) saves the rifle report as **PDF**, **RTF** or **Word `.docx`**, starting in `data/report/`, just like the entry report. The entry report's print and Save remain separate.

**Rifle photos.** The photos live in `rifles/<name>_<caliber>/photos/`; the rifle record keeps `photo` (the primary, shown on the Rifle tab and in the printed rifle report) and `photos` (the additional gallery). **Add photo…** in the Photos tab uploads several photos at once (native multi-file dialog via `PickFiles`, or a multiple file input in a browser); with no primary yet the first uploaded photo becomes the primary. Photos keep their own file name in `photos/`: adding the same picture again is treated as already attached (no duplicate file), and a different picture with an existing name is refused as a name collision instead of being silently renamed or overwritten. 
A star over a thumbnail makes that photo primary and moves the old primary into the gallery; the small **−** over a thumbnail removes it (saving the rifle also deletes the picture file from `photos/`; removing the primary promotes the next photo). The Rifle tab shows the primary photo only, as a larger preview (up to 360×220 px) — no upload/remove buttons there; clicking it opens the Photos tab.

### Group · \<target\>

The group computed from the target's holes (holes ticked "counted" only):

| Row | Meaning |
|:---|:---|
| holes | how many holes are counted |
| ES | extreme spread (the diameter of the smallest circle holding every hole), in length and in MOA/mil at the page's distance |
| W / H | width and height of the group box |
| mean radius | average distance of the holes from the group centre |
| POI | point of impact: the group centre, right/left and up/down from the aim |
| ATZ | adjustment to zero: how far the sights must move (U/D and L/R) in MOA, mil, inches or centimetres |
| CEP | circular error probable: the radius that would hold half the holes |

Below the cards: the **shot table** — one row per hole: `#`, `time`, `velocity`, `x`, `y`, `ign`, `−`.

- **shot** — the session shot this hole reads: `3` (from the target's first shot) or a linked one (highlighted). **Click a linked number to unlink it**: the hole stays, but reads no shot, so its time and velocity go; click it again to read the target's range once more.
- **time** and **velocity** are editable. Typing one stores it on that hole (and the hole stops reading the session — the number is yours now).
- **Hover a shot record** to see a small card with the shot line and the per-shot derivatives below it: **energy**, **power factor**, **speed at target**, **time to target**, **supersonic→transonic** and **spin** — each in the unit chosen for that quantity (energy in J or ft·lb, velocity in fps or m/s, distance in m/yd/ft, …). Energy and power factor are the values the chronograph file itself carries when it has them (Garmin CSV/XLSX), otherwise calculated from the velocity and the target's bullet mass: `energy = ½·m·v²` (mass converted grains → kg), and `power factor = bullet mass (gr) × velocity (fps) / 1000`. A value with no bullet mass and no file value shows `—`. The table itself keeps its compact columns.
- **Speed at target** is the retained velocity at the target's distance, calculated from the shot's muzzle velocity, the load's **G7** ballistic coefficient (or **G1** when there is no G7; the model used is shown, e.g. `(G7)`), and the day's air density from Conditions (temperature, pressure, humidity; the standard atmosphere 15 °C / 1013.25 hPa / dry is used when they are absent). It integrates the standard G7/G1 Mach-CD drag function as a point-mass over the distance; the drop, crosswind and inclination do not change the speed at these ranges. Without a G1/G7 BC the card shows `at target — (needs G1 or G7 BC)`.
- **Time to target** is the flight time over the target's distance from the shot's muzzle velocity: the same drag integration when a G7/G1 BC is present, otherwise `distance / muzzle velocity` at constant speed. It shows `time to target — (needs a page distance)` when the page has no distance.
- **Supersonic→transonic** is where and when the bullet's speed drops to the local speed of sound (Mach 1) from the muzzle, integrating the G7/G1 drag function through the day's air; shown as `supersonic→transonic (Mach 1) <distance> (<time>)`. Without a BC it shows `— (needs G1 or G7 BC)`; a muzzle velocity already at or below Mach 1 is noted as at the muzzle.
- **Spin** is muzzle rotation in rpm: `velocity (m/s) × 60 / (twist length (mm) / 1000)` from the load's barrel twist (`twistLength_mm`, copied from the rifle or the load file).
- **Drag a row from Chronograph Mappings onto a row** to make that hole read that shot. **One shot, one hole, one target/plate**: a shot already read by another hole or assigned to another target/plate using the same session is refused with the status bar naming its owner; free it there first.
- Click the tick (`ign` column) to leave a hole out of the group: the hole turns grey on the page and stops being counted.
- `−` deletes the hole; the remaining holes are renumbered.

### Chronograph (card)

The session's numbers summarised over the speeds **this target actually uses**: one speed per counted hole (its linked chronograph shot, or a velocity typed into the hole), with ignored holes left out. Empty when the target has no session.

| Row | How it is calculated |
|:---|:---|
| `shots` | number of speeds used, `n` |
| `average` | mean: `(v₁ + … + vₙ) / n` |
| `SD (n−1)` | sample standard deviation: `√( Σ(vᵢ − average)² / (n − 1) )` — the usual "SD" of a chronograph, shown only when `n ≥ 2` |
| `SD (n)` | population standard deviation: `√( Σ(vᵢ − average)² / n )` — the same spread treated as the whole population, shown only when `n ≥ 2` |
| `spread` | extreme spread: `max(vᵢ) − min(vᵢ)` |
| `time to target` | average of the shots' flight times over the target's distance |
| `supersonic→transonic` | average distance to Mach 1 and average time to reach it (`—` without a BC) |
| `spin` | average muzzle spin in rpm |

### Overlay cards (Group and Chronograph)

The two boxes drawn on the page — and included in the exported picture and report when their tick is on — show the **Group** values (`shots`, `ES` and angle, `W / H`, `MR`, `POI`, `ATZ`, `CEP`) and the **Chronograph** values (`shots`, `average`, `sd (n−1)`, `sd (n)`, `spread`, `tof`, `s-t-s`, `spin`). The right-hand Group/Chronograph cards and the report measurement tables show the same selected rows as the overlays — all values always stay stored in `logbook.json`. Which values appear is set as a default in **Settings ▸ Overlay** (a tick box per value, saved in `config.json` as `overlay.group` / `overlay.chrono`). The **(i)** beside **Group** and **Chronograph** explains each value; the Group hint includes **ATZ**.

**A tick mark beside the Group and Chronograph headings** in the right panel shows or hides that overlay box on the open target's page. A shown box keeps its stored position and can be dragged around the page; its position is pinned per target when the drag ends. The choice is saved in `logbook.json` as `target.overlayShow` (both cards are shown when an older record has no flag).

**Right-click the Group or Chronograph box on the right — or its overlay box on the page —** to choose the values for the open target only. The choice is saved on that target as `target.overlay` (e.g. `{"group":["es","wh"],"chrono":["shots","average"]}`) in the entry's `logbook.json`, so the entry carries its own configuration; **Use defaults** there removes the override and returns to `config.json`.

The speeds are stored in m/s and displayed in the chosen velocity unit (`Settings ▸ Units`); the statistics are computed on the m/s values, so the unit only changes how they are shown. The report's session table prints the same five figures.

---

## Canvas and toolbar

| Control | What it does |
|:---|:---|
| **Look** | drag to pan; drag a statistic card by its body to place it; the targets are chosen in the sidebar, not on the page |
| **Set reference** | click the two ends of a known length on the paper, then type that length in millimetres — the scale is computed from the two points |
| **Point of aim** | one click where the rifle was pointed; uses the selected target, and makes a new one if none is selected; then returns to *Look* |
| **Mark impact** | one click per hole, numbered in the order you click; needs a target, a scale and an aim, and binds the hole to the shot chosen in *Chronograph Mappings* if one is |
| zoom `−` `%` `+` **Fit**, **wheel** | the view; *wheel* enables the mouse wheel for zoom (unticked by default; **Settings ▸ Behaviour ▸ Wheel zoom by default** sets the starting state and stores it as `wheelZoom` in `config.json`) |
| **↺ 90°** | rotates the page's photograph 90° left after it was added (or replaced), turning the reference points, aim, holes, number placement and overlay boxes with it. Useful when a portrait/landscape phone photo came in sideways |
| **Tools ▸ Export ▸ Overlay** | writes the **selected target's** overlay — the page's photograph with that target's marks and the ticked cards — to `output_artefacts/` (`<page>_t<n>_<calibre>_<powder>_<charge>_overlay.png`); needs a page and a target selected, with an aim, holes and a scale. The file appears under Photos with an `export` badge |

`Esc` leaves whatever mode is active. The page is always drawn with every target's aim, holes and group circle; the selected target's cards are drawn when their Group/Chronograph ticks are on.

**Every target also carries its number** — the same number the *Targets on Page* list shows beside it — in a small dark badge beside its aim. **Click the badge to pick it up**: its ring turns dotted and it follows the pointer; **click again (or press Enter) to place it**, or **Escape** to put it back where it was. The placement is stored as a fraction of the picture, so it is the same in the page, the exported overlay and the printed report, and is painted above the overlay cards so a card cannot cover it. Each target in the *Targets on Page* list has a **№** toggle to remove its number from the page or add it back (`hideNumber` in `logbook.json`; the placement is kept). That is what tells a Benchrest sheet's four groups apart.

---

## Menus

| Menu | Items |
|:---|:---|
| **ShootersLog** | *Settings…* (⌘,) — the settings screen · *Reload Configuration* — re-reads `config.json` · *Quit ShootersLog* (⌘Q) |
| **File** | *New Entry* (⌘N) · *Open…* (⌘O) — a **logbook folder** or one entry's folder · *Rifles…* — the rifle library dialog · *Save* (⌘S) · *Save As…* (⇧⌘S) — a copy of the record where you choose · *Print…* (⌘P) — the entry report while the Report tab is showing, or the selected rifle's report while the Rifles dialog is open |
| **Edit** | the platform's usual items |
| **Tools** | **Import** ▸ *Entries…* — copy one or more complete entry data packs into this logbook · *Rifle…* — copy a rifle data pack into `rifles/` · *Load…* — load a `.csrload`/`.grtload`/`.dat`/`.slload` into the selected target/plate (same picker as the Load card used to offer). **Export** ▸ *Entry…* — export the open entry's report (PDF, RTF or Word `.docx`) · *Rifle…* — choose a rifle from the library list, then the report format, and export that rifle's report · *Load…* — save the selected target's Load card as a reusable `.slload` · *Overlay* — write the selected target's overlay PNG to `output_artefacts/`. **Open** ▸ *ChamberSim / GRT / GMP / QuickLoad* — open the selected target's referenced `.csrload`/`.grtload`/`.dat` file in that program automatically (or launch the program with no file); each item is greyed out until its Home folder and Program/binary are set in Settings |
| **Window** | *Report* (⌘R) — the report as a tab · *Minimize* · *Zoom* · *Full Screen* |
| **Help** | *Getting Started* · *About ShootersLog* · *Open Logbook Folder* |

*Open…* takes a folder: a folder with `logbook.json` in it is one entry; a logbook folder (the one that holds `data/`, or whose own children are entries) is the logbook itself, and its newest entry is shown. Anything else is refused with the reason. In the Report tab, *Save* (⌘S) writes the report as PDF, RTF or Word `.docx` into `data/report/`, while *Save As…* (⇧⌘S) and *Tools ▸ Export ▸ Entry…* ask for the format and where to save it. *Tools ▸ Export ▸ Rifle…* first lists the rifle library, then asks for the format and where to save the chosen rifle's report. While the Rifles dialog is open, *Save* saves the rifle, *Print…* prints its report, and *Save As…* opens the format choices for the selected rifle. *Tools ▸ Export ▸ Overlay* keeps the selected target's PNG export in `output_artefacts/`.

*Tools ▸ Import ▸ Entries…* takes one or more folders that are complete **entry data packs** — a directory holding `logbook.json` together with its `source_artefacts/`, `chrono/`, `output_artefacts/` and `loads/` folders. On macOS the folder panel allows selecting several entry folders at once; on Windows/Linux, or anywhere, you can also point it at a parent folder holding several entry folders.

Each pack is validated first; a validation failure shows a popup naming the failing field/element (e.g. `entry.date: date "…" is not yyyy-mm-dd`). The imported folder is named from the entry's date/location/shooter; if that name already exists, a prompt lets you change the shooter or location and retry. Sources are untouched and the first imported entry is opened. This is how entries are backed up on one computer and restored on another.

*Tools ▸ Import ▸ Rifle…* takes one or more rifle data packs (`<name>_<caliber>/` containing `rifle.json` and optionally `photos/`) and copies them into `rifles/`.

---

## Report (Window ▸ Report)

A tab beside *Logbook* in the title bar, holding the printable report of the open entry. While the **Report** tab is showing, **File ▸ Save** (⌘S) and **File ▸ Save As…** (⇧⌘S) first ask for the format — **PDF**, **RTF** (with tables and embedded pictures) or **Word document (.docx)** — then **Save** writes `data/report/Logbook_<entry>.<ext>` and **Save As…** opens the native save panel (starting in `data/report/`) to choose the name and place. **Tools ▸ Export ▸ Entry…** does the same from anywhere in the entry view, and **Tools ▸ Export ▸ Rifle…** does it for a rifle chosen from a list. **File ▸ Print…** (⌘P) opens the platform's print dialog (with *Save as PDF* as usual). In a browser, use the browser's own *File ▸ Print*.

The heading is **ShootersLog** with the program's icon at the right of the heading line (no date — the day is in the table below). The report is rendered into the tab itself rather than into a frame, so **Print** prints the whole report — every page, picture and table — across as many sheets as it needs.

The paper — size and orientation — is the one chosen in **Settings ▸ Report** (default A4 portrait); the print dialog opens on that paper turned the right way. Page breaks are set for it (12 mm margins): a target starts a new sheet with its heading and first target together, and **every target is on one sheet of its own** — a page of four targets prints as four sheets, each holding that target's load table and its picture; no target is split across a page boundary. On a landscape sheet the load table and the picture share the row, so one target still fills one sheet.

What it prints, in order:

1. **Entry** — date, shooter, location, coordinates, note.
2. **Conditions** — temperature, pressure, humidity, wind, direction, inclination.
3. **For each target** — on paper, its settings (distance, reference, scale, targets, photo), then, for **each target on it**, the rifle and load table followed by **that target's own picture**: the page's photograph carrying its aim, holes and group, its number, and its **two overlay cards** (group and chronograph). A page of four targets is therefore printed four times — once per target — each with its own group and its own cards. A **steel** page has no photo or reference: its heading says `steel / plate` and each plate gets its target/load table only.
4. **Measurements** (on a new page) — per paper target: the group table (holes, ES, W/H, MR, POI, ATZ, CEP) and, for steel targets, a **shots · hits · misses · hit %** summary instead; then the session table (shots, average, SD n−1, SD n, spread), the **chronograph file** the target reads, and the shot table (#, **shot** in that file, time, velocity, **at target**, **energy**, **PF**, x, y or **hit** on steel, counted).

Pictures are capped at 1800 px and embedded as JPEG, so a report is a couple of megabytes.

---

## Settings (ShootersLog ▸ Settings…)

**Behaviour** also holds **Browser app**, **Date format** (`dd/mm/yyyy` or `mm/dd/yyyy`), **Time format** (`24h` or `12h`) and **Log level**. **Browser app** (`config.json` `browser`, blank = system default) names the application used to open web links: on macOS the app name or `.app` path (`Safari`, `Google Chrome`, `/Applications/Google Chrome.app`), on Windows/Linux an executable name or path (`chrome`, `firefox`). It is used by the Entry **Lat / long** Google Maps link and the About links; if the named browser cannot be launched the status bar reports the error. Dates in the entry list, entry label, Entry card, report and rifle timestamps follow the date format; chronograph times in the Chronograph Mappings list, drag envelope, hover card, time cells and report follow the time format. Stored values stay in their canonical form (dates `yyyy-mm-dd`, times 24h `HH:MM:SS`).

**Settings is the one place settings are edited.** Every setting in `config.json` has a field here — the file is only where they are stored. The screen has **seven tabs** — Logbook, Units, Load files, Programs, Behaviour, Overlay, Report — and one *Save* writes the file and the window uses it immediately, **without closing the dialog** (it stays on the current tab with the saved values so several tabs can be edited and saved in one visit). The dialog button reads **Close** while everything is saved; as soon as a change is made it becomes **Revert**, which discards the unsaved changes back to the last saved settings and stays in the dialog. **Close** is shown again after *Save*, when there is nothing unsaved, and simply closes the dialog. The window keeps one size whichever tab is showing (sized to the largest, Units) and carries the program's icon at its top right. *Help ▸ About ShootersLog* shows the version, what the application is for, the author’s contact and the Git repository as a clickable link.

| Tab | Fields |
|:---|:---|
| **Logbook** | *Root* — the folder the entries live in · *Shooter* — the name new entries start with · *Theme* — dark or light |
| **Units** | the chosen unit of every quantity (see below) |
| **Load files** | *Folders* — where `Load…` starts (one per line, `~` and paths beside the logbook work; the logbook's own `loads/` library is also searched when present) · *Extensions* — default `.csrload .grtload .dat .slload` (`.dat` and `.slload` are always accepted) · *Depth* |
| **Programs** | subtabs **ChamberSim**, **GRT**, **GMP**, **QuickLoad** and **User Config**; a green **✓** beside a program tab means that program has a configured Home + Program/binary or a configured data path. Each program tab holds that program's **Home folder** and **Program / binary** (each with **Browse…**: a folder panel for Home and a file panel for the program — a macOS `.app` bundle, executable or shell script; the program may live outside Home, in which case its full path is kept as the binary pointer and Home remains the data base), followed by its data fields: **ChamberSim** has *ChamberSim data folder*; **GRT** has *GRT projectiles folder* and *GRT plain SQLite database*; **GMP** has *GMP data folder* (may point at `GRTMultiPlatform.app/Contents/MacOS/Database`; blank = GMP user Database and program Database — on macOS the folder panel enters `.app` bundles as folders and starts from the configured GMP Home/Binary, so the bundled `Contents/MacOS/Database` can be browsed and selected); **QuickLoad** has its Home/binary only. The blank-path/auto-crawl explanations are in clickable **(i)** hints beside the field labels rather than in the entry boxes. **User Config** holds the active source choices for *Projectiles*, *Calibers* and *Propellants* (`Auto` — ChamberSim, then GRT, then GMP; `ChamberSim`, `GRT`, `GMP (GRT Multi Platform)`, `Manual only`). **GMP (GRT Multi Platform)** uses the same `.grtload` load files as GRT: **Tools ▸ Open ▸ GMP** opens the current `.grtload` load in GMP, and its `Database` XML files (`caliber.xml`, `projectile.xml`, `propellant.xml`) are a load-data source. **QuickLOAD** is Windows-only: install it in `C:\Program Files (x86)\QuickLOAD` (older versions `C:\Program Files\QuickLOAD`) with `QLOADFW.EXE` and `QLOADFW.INI` (the manual `ql_eng.pdf` sits there too); shared data on modern Windows is in `C:\Users\Public\Documents\QuickLOAD\data` (`bullets` `.bul`, `powders` `.pro`, `calibers` `.vol`), or under the program folder on older versions. Saved loads are `.dat` files wherever QuickLOAD's Save put them; `QLOADFW.INI` records the last one (`labfil`) and recent ones (`recent0`–`recent8`). Blank paths are found by crawling each program's Home folder (and nearby ancestors) for `projectiles`/`calibers`/`propellants` folders holding **JSON or XML**, and GRT SQLite `.db` files anywhere under the base; GMP reads its `caliber.xml`/`projectile.xml`/`propellant.xml` directly from the GMP folders described above. The active source only is read; no library means manual fields |
| **Behaviour** | *Reference length* — the default for the scale, a value **and its unit** (`mm` or `in`; stored in mm, shown as chosen) · *Wheel zoom step* · *Wheel zoom by default* · *Statistics* — SD convention (sample n−1 or population n) · *Group basis* — centre or point of aim · *Entry order* — date newest/oldest first, or location A–Z/Z–A then date newest/oldest first (`entrySort`) · *Show hints* — ticked (default) shows the guided field/next-step hints (`hints`) · *Browser app* — browser used for web links such as the Entry's Lat / long Google Maps link (`browser`; blank = system default) · *Weather device versions* — per device **Kestrel**, **Calypso Mini All-in-One**, **VORTEX ACE Ballistic Weather Meter**: make/model, version and change date history (`weatherDevices`); applied logs record the version in effect on the entry/reading date in `conditions.weatherSource` · *Date format* · *Time format* · *Log level* — `error`, `info`, `debug` or `trace` (applies immediately on Save and logs the new level) |
| **Report** | *Page size* — A4, A3, A5, Letter, Legal or Tabloid · *Orientation* — portrait or landscape: the paper the report prints on (stored as `report.pageSize`, `report.orientation`; default A4 portrait) |

### Units

Each quantity has its own chosen unit (the default); an entry can carry its own units for a value, and a target's load can deviate per value again (stored on the target).

In the Settings dialog the fields take half of each row, so a full unit name or program path is readable rather than clipped.

**Dialogs can be moved.** Drag the **Settings** window by its heading or tab bar, and drag the **photo viewer** by the picture itself to anywhere on screen; fields, tabs and buttons still work as usual. A dialog opens centred again the next time it is shown. Values are stored in the entry's units in the file and in SI in memory, so switching units never changes a number's meaning.

**Right panel.** The right-hand cards and shot table use the full panel width: the card grid and label/value columns are constrained with `minmax(0, 1fr)` and `min-width: 0` (including the Entry note textarea), so long values or a narrow resizer cannot push the right side of the panel past its column/window edge; everything fits inside the panel padding.

**Collapsible cards.** Click a right-hand card heading (or its **▾** arrow, matching the sidebar folds) to collapse that card to just its heading (**▸**) and click again to expand it — for example collapse **Conditions** once entered to give the **Load** card more room. When the **Entry** card is collapsed its heading shows the entry name from the left sidebar — `Entry: <date> · <location> · <shooter>` — and returns to `Entry` when expanded. Controls inside a heading (the **get weather** button, overlay ticks, **(i)** hints, **copy #**) still work without collapsing the card.

The list follows the unit pickers down the right-hand cards — Entry (altitude), Conditions, Target
Page, Load, then the Group/Chronograph displays — in the same order. Volume values keep up to six
decimal places so an entered value such as `50.74` grains of water is shown as entered rather than
rounded to `50.7`. Altitude is always stored in metres (`entry.location.altitude_m`); the unit
picker only changes how this entry shows and accepts it.

| Quantity (fields in the nav bar) | Choices | Base |
|:---|:---|:---|
| Altitude — above sea level | m, ft | m |
| Temperature | °C, °F | °C |
| Air pressure | hPa, inHg, psi, bar | hPa |
| Wind speed | m/s, fps, km/h, mph, kn | m/s |
| Wind / shooting direction / inclination | degrees, compass | degrees |
| Distance | m, yd, ft | m |
| Length — reference, bullet length, case headspace, neck tension, brass case length | mm, cm, in, m | mm |
| Bullet diameter | mm, in | mm |
| Bullet mass | gr, g | gr |
| Powder charge | gr, g | gr |
| Cartridge length (COAL) | mm, in | mm |
| Headspace — ogive, neck wall thickness | mm, in | mm |
| Brass case volume | ml, cm³, gr (water) | ml |
| Powder fill | ml, gr (water) | ml |
| Group / offsets | moa, mil | moa |
| Adjustment to zero | moa, mil, in, cm | moa |
| Velocity | m/s, fps, km/h, mph | m/s |
| Energy | J, ft·lb | J |

### Interaction log

Each time the program opens it creates a new `<logbook root>/logs/logbook_<datetime>.log` file (the `logs/` folder is ignored by git). Every interaction is timestamped and tagged with its level.

**Levels: error, info, debug, trace (severity order).**

- **error** — failed operations/HTTP 4xx–5xx and client API errors.
- **info** — lifecycle events, settings saves, log-level changes, user status messages, entry open/create/rename/delete, chrono/photo/load imports, report/export, open-in-program, non-autosave mutations.
- **debug** — HTTP request details, autosaves (`PUT /api/entry/…`), config/library reads, menu actions.
- **trace** — request URIs/content lengths, UI button clicks and field changes.

**Settings ▸ Behaviour ▸ Log level** lets the user select one of the four levels (`config.json` `logLevel`, default `info`); the current log file path is shown beneath it. Changing the level while the program runs applies immediately on *Save*, writes the change line with the new level, and then continues logging at the new level. The current log file path is also returned by `/api/config`. The page posts UI events to `/api/log` (level-filtered by the server).

---

## What is on disk

```
<logbook>/                          the logbook folder (where run.sh and config.json are)
├── run.sh                          starts the window
├── config.json                     the settings (Settings)
├── index.json                      every entry: date, location, shooter, its pages, each page's targets
├── logs/                           per-run interaction logs logbook_<datetime>.log (ignored)
├── loads/                          reusable ShootersLog .slload definitions (ignored)
├── rifles/                         the rifle library: <name>_<caliber>/{rifle.json,photos/}
├── data/                           the shoot records — one folder per entry
│   └── 12122026_Vlakplaas_GLeonard/        ddmmyyyy_<location>_<shooter>
│       ├── logbook.json           the entry: pages, targets, holes, sessions (+ created_at/modified_at)
│       ├── source_artefacts/      the photos as uploaded, never rewritten
│       ├── output_artefacts/      exported overlays
│       ├── photos/                the entry's interesting photos (+ plate visuals, not listed in Photos)
│       ├── loads/                 local copies of chosen load files: <target>/<target>/<file>
│       ├── chrono/                chronograph files (CSV, XLSX, FIT)
│       ├── kestrel/               Kestrel LiNK CSV environmental logs for this entry
│       ├── calypso/               Calypso Mini All-in-One (Anemotracker) CSV logs
│       └── vortex/                VORTEX ACE Ballistic Weather Meter CSV logs
└── app/                            the program — all source, and the built window
    ├── main.go · app.go · menu.go  the window: startup, platform panels, menus
    ├── wails.json · frontend/      the Wails configuration (the page itself is embedded in Go)
    ├── cmd/shooterslog/                the command line: ls, new, import, check, defaults
    ├── cmd/devserver/                 development-only browser server (go run ./cmd/devserver)
    ├── internal/                   store · chrono readers · group maths · renderer · web page
    ├── testdata/                   fixtures for the tests (Garmin, Labradar, MagnetoSpeed)
    ├── build/bin/                  the built program: shooterslog.app (shooterslog.exe, shooterslog)
    └── ../Makefile                 arm64 / linux / win / run
```

Keeping the records in `data/` and the program in `app/` means the two never mix: `data/` is what you back up or move to another machine, `app/` is what you replace when there is a new version. The root itself holds the settings (`config.json`), the derived index (`index.json` with `entries` and `rifles`), the rifle library (`rifles/`) and its `photos/` folder), the launcher and the documents. On first start in an empty folder the root is bootstrapped: `config.json`, `index.json` (`{"entries":[],"rifles":[]}`), `data/` (with `data/report/` for saved report PDFs) and `rifles/` are created.

**`index.json`** stays in the root (not in `data/`) and is derived: written on every save, never edited by hand, rebuilt when missing.

**`logbook.json`** holds the entry in the units it was measured in:

```json
{
  "format": 1,
  "app": "shooterslog 0.22.7.1",
  "created_at": "2026-12-12T07:30:00Z",
  "modified_at": "2026-12-12T18:05:00Z",
  "units": { "velocity": "fps", "length": "in", "pressure": "hPa", ... },
  "entry": {
    "id": "…", "folder": "12122026_Vlakplaas_GLeonard",
    "date": "2026-12-12", "shooter": "G Leonard",
    "location": { "name": "Vlakplaas", "latitude": -33.44, "longitude": 19.83 },
    "conditions": { "temperature": 68, "pressure": 1008, "wind": 20, "windDirection_deg": 90, "windReference": "compass" },
    "datasets": [ { "id": "…", "format": "garmin-xero/csv", "file": "chrono/…csv",
                    "files": ["…csv", "…xlsx", "…fit"], "summary": { … }, "shots": [ … ] } ],
    "shotPlaces": [ {
      "id": "P-…", "label": "page1 50 m", "distance": 50, "kind": "paper", "photo": "source_artefacts/P-….jpg",
      "reference": { "from": { "x": 123, "y": 456 }, "to": { … }, "length": 0.787 },
      "targets": [ {
        "id": "T-…", "label": "Target 1", "aim": { "x": 748, "y": 1015 },
        "gun": { "id": "R-1a2b3c4d", "name": "Emirates 300 PRC" }, "caliber": "300 PRC", "bulletDiameter": 0.308,
        "load": { "source": "chambersim", "path": "loads/page1 50 m/Target 1/300prc_1.csrload",
                  "powderMake": "Vihtavuori", "powderModel": "N568", "charge_gr": 72.5, "coal": 3.7,
                  "shoulder": 1.5, "caseVolume": 60, "g1BC": 0.878, "g7BC": 0.442, "bulletLot": "…", "powderLot": "…", "brassLot": "…",
                  "powderFill_percent": 102.89 },
        "impacts": [ { "n": 1, "x": -0.5, "y": 0.25, "time": "07:50:55" } ],
        "dataset": "…", "firstShot": 1,
        "panel": { "x": 0.64, "y": 0.71 }, "panelChrono": { "x": 0.05, "y": 0.71 },
        "number": { "x": 0.13, "y": 0.13 },
        "units": { "neckTension": "in" }
      } ]
    } ]
  }
}
```

Pixels (`aim`, `reference.from/to`) and card placements (`panel`, `panelChrono`) are stored as they are — pixels and fractions of the picture — never converted with the units.

A steel target has `"kind": "steel"` and no measurement photo/reference/scale; a plate's optional visualization picture is `"visual": "photos/…"` on its target and its `impacts` are shot rows with `datasetShot` and `"hit": true` (omitted = miss), for example:

```json
{ "id": "P-…", "label": "300 m", "distance_m": 300, "kind": "steel",
  "targets": [ { "id": "T-…", "label": "Plate 1", "firstShot": 1,
    "visual": "photos/steel_T-….jpg",
    "impacts": [ { "n": 1, "x_mm": 0, "y_mm": 0, "dataset": "D-…", "datasetShot": 1, "hit": true },
                  { "n": 2, "x_mm": 0, "y_mm": 0, "dataset": "D-…", "datasetShot": 2 } ] } ] }
```

A paper target's holes follow its default session (`"dataset"` on the target + `"firstShot"`), or a hole can name its own `"dataset"` and `"datasetShot"` when linked from another chronograph file. Steel plate rows always carry their own `"dataset"` and `"datasetShot"`, so one plate can mix files.

The plate `visual` path is relative to the entry; the file lives in `data/<entry>/photos/` and is only a visual reference. Older `shotPlaces[].visual` root-photos references are migrated onto the first plate on startup.

### rifles/

`rifles/` sits at the logbook root beside `config.json` and `index.json`. It is the **rifle library** managed by **File ▸ Rifles…** (the library dialog):

```json
{
  "format": 1,
  "rifles": [
    {
      "id": "R-1a2b3c4d",
      "name": "Emirates 300 PRC",
      "make": "Emirates", "model": "Custom",
      "caliber": "300 PRC",
      "bulletDiameter_mm": 7.8232,
      "zeroRange_m": 91.44, "zeroRangeUnit": "yd",
      "actionMake": "Defiance", "actionModel": "Ruckus", "actionSerialNumber": "AC-002",
      "picatinnyRailMake": "Area 419", "picatinnyAngle_moa": 20,
      "barrelMake": "Bartlein", "barrelLength_mm": 660.4,
      "twistRate_mm": 203.2, "barrelTwistDirection": "right", "barrelGrooves": 6,
      "barrelContour": "heavy palma", "barrelSerialNumber": "BR-001",
      "chassisMake": "MDT", "chassisModel": "ACC Elite",
      "triggerMake": "TriggerTech", "triggerModel": "Diamond", "triggerWeight": "2.5 lb",
      "scopeMake": "Nightforce", "scopeModel": "ATACR", "scopeReticle": "Mil-XT",
      "scopeTubeDiam_mm": 34, "scopeHeight_mm": 39, "scopeUnits": "mrad",
      "scopeMountMake": "Spuhr", "scopeMountModel": "SP-4006",
      "scopeMountHeight_mm": 32, "scopeMountTubeDiam_mm": 34, "scopeMountCant_moa": 20,
      "suppressorMake": "Pixie", "suppressorModel": "…",
      "brakeMake": "Area 419", "brakeModel": "…",
      "gunLicenseNumber": "LIC-2026-99", "gunLicenseIssueDate": "2026-01-15", "gunLicenseExpiryDate": "2027-01-15",
      "photo": "rifles/<name>_<caliber>/photos/IMG_0123.jpg",
      "photos": ["rifles/<name>_<caliber>/photos/range-bench.png"],
      "notes": "…",
      "units": { "barrelLength_mm": "in" },
      "created_at": "2026-12-15T14:11:45Z",
      "modified_at": "2026-12-15T15:02:10Z",
      "shotCount": 8,
      "shotCountUpdatedAt": "2026-12-15T19:35:34Z",
      "shotUsage": [
        { "entryId": "…", "dir": "12122026_Vlakplaas_GLeonard", "date": "2026-12-12", "location": "Vlakplaas", "shots": 6 },
        { "entryId": "…", "dir": "02012027_Second_Range_Tester", "date": "2027-01-02", "location": "Second Range", "shots": 2 }
      ]
    }
  ]
}
```

| Key(s) | Meaning |
|:---|:---|
| `id`, `name`, `make`, `model` | stable `R-…` id, display name and the rifle's make/model |
| `caliber`, `bulletDiameter_mm` | cartridge designation and default bullet diameter |
| `zeroRange_m`, `zeroRangeUnit` | the rifle's zero distance stored in metres, plus `m` or `yd` for how it is shown/entered |
| `actionMake/Model/SerialNumber`, `picatinnyRailMake`, `picatinnyAngle_moa` | action and rail details; picatinny angle is always MOA |
| `barrelMake`, `barrelLength_mm`, `twistRate_mm`, `barrelTwistDirection`, `barrelGrooves`, `barrelContour`, `barrelSerialNumber` | barrel details; twist rate is one turn in that many mm |
| `chassisMake`, `chassisModel` | chassis/stock |
| `triggerMake`, `triggerModel`, `triggerWeight` | trigger details (weight is free text, e.g. `2.5 lb`) |
| `scopeMake/Model/Reticle`, `scopeTubeDiam_mm`, `scopeHeight_mm` (sight height), `scopeUnits` (`moa`/`mrad`) | optic details |
| `scopeMountMake/Model/Height_mm/TubeDiam_mm/Cant_moa` | mount details; cant is always MOA (intentional rail cant or accidental tilt) |
| `suppressorMake/Model`, `brakeMake/Model` | muzzle devices |
| `gunLicenseNumber`, `gunLicenseIssueDate`, `gunLicenseExpiryDate` (ISO `yyyy-mm-dd`) | licence details; both dates are shown/edited in the chosen date format |
| `photo`, `photos` | paths relative to the logbook root under `rifles/<dir>/photos/`: primary photo and additional photos |
| `notes` | free text |
| `units` | per-field display overrides (e.g. `barrelLength_mm: "in"`); values themselves stay in base units (mm, metres) |
| `created_at`, `modified_at` | timestamps: created when added, modified on every profile save |
| `shotCount`, `shotCountUpdatedAt`, `shotUsage` | cached shoot history from the **Report** tab: total counted shots, when it was last updated, one row per entry (`entryId`, `dir`, `date`, `location`, `shots`). Only changed by **Update** / **Count (reset)** |

**File ▸ Rifles… functionality.** The library dialog has the rifle list on the left with **+** (new) and **−** (delete, with confirmation; entries keep the values already copied to them); picking a name shows the tabs **Rifle · Barrel & Action · Trigger, Sights & Muzzle · Registration · Photos · Report**. 
Every measured field has the Settings default unit and its own unit dropdown; the dialog can be resized by the bottom-right tab; **Save** writes to `rifles.json` (atomic, directly — no external service), **Close** asks before discarding unsaved edits.
**Photos** manages the whole gallery with multiple upload, the star to choose the primary/favourite and the small **−** to remove; the **Report** tab caches the per-entry shoot history (**Update** adds only entries not yet reflected, only counted holes are counted; **Count (reset)** clears and scans `index.json` plus every `logbook.json` again) and holds **Print rifle report**, which prints the rifle's information and its history (total shots and entry count in the top summary, newest entry first). The **Load** card's top dropdown copies a rifle's basics into the entry, its **rifle** label and **↗** button reopen the linked rifle's profile, and **×** unlinks the profile while keeping the copied values.

---

## Chronograph files

| Device / format | How it is read |
|:---|:---|
| Garmin Xero C1 — `.csv` | one session per file |
| Garmin Xero C1 — `.xlsx` | one session per sheet |
| Garmin Xero C1 — `.fit` | the binary record; times are UTC |
| Labradar — `*.csv` | Report export |
| MagnetoSpeed — `.CSV` | one session per series in the file |

The same session saved as a CSV, an XLSX and a FIT file is **one session with three files**: the richest reading is kept as the primary (the one the targets read), the others are listed as alternate encodings and clicking them changes nothing. 
(The FIT carries no energy or power factor; where the file gives none, the logbook calculates them from the velocity and the target's bullet mass.)

Each paper target reads a **slice** of its default session: `firstShot` plus one shot per hole. 
A new paper target on a page starts where the previous ones ended. A hole can explicitly linked to a record from any chronograph file (`impact.dataset` + `datasetShot`), so one target may mix files; steel plates store their own dataset on each selected shot row. 
Clicking a Chronograph File just chooses which session's shots the **Chronograph Mappings** list shows (the file is not exclusive to a target/page; it can serve any number of them), and an empty paper target takes the clicked file as its default slice.

---

## Interactions worth knowing

- **A page's photo picker** opens the platform's panel (the browser version cannot read a path).
- **Cards on the page** are dragged by their body; positions are fractions of the picture, so they survive a resize.
- **Rename** a page or a target by double-clicking it in the sidebar.
- **⌘S** commits the field you are in before saving — you never have to click away first.
- **Every change saves itself**; the status bar says what happened last.
- A question always appears as a dialog in the window (not a system alert), with the consequence spelled out and the verb on the button.

---

## Tests

```bash
cd app
go test ./...
go vet ./...
```

The chronograph readers are tested against Garmin (CSV, XLSX, FIT), MagnetoSpeed and Labradar fixtures in `testdata/`; the store against the document format (units, panels, sessions, index); the group statistics against vectors; the renderer against a page of several targets.

---
*End of Document*
