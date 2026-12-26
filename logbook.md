# ShootersLog

ChamberSim Reloaded computes what a load should do before it is fired. The logbook records **what it did** once the trigger
was pulled: the day, the gun, the load, the paper, and the chronograph.

It is built to stand on its own. ShootersLog is **its own application**, written in Go and shipped as one static binary
(§14), so a shooter who never opens the solver can still keep the record: photographs, chronograph files, groups, and the
results of a day. When the
load *was* developed here, the page points at the `.csrload` that produced it, and the two halves join up — but the pointer is
a file on disk, not a database key, so the same page can point at a GRT `.grtload`, at a named QuickLoad record, or at nothing
at all (§5.4). One system used before and after, or just the after.

A **Logbook** is a collection of range days. A day is one **entry**: one date, one location, one shooter, one set of
conditions. A day has **shot places**: one page per distance, each with **its own gun, calibre and load**, its own photo, its
own reference scale and its own targets. A page holds **targets**, each with **its own point of aim** and **its own impacts**,
and each target is mapped to **its own chronograph dataset**, so every hole carries the speed — and the time — of the shot
that made it. The entry closes with what a chronograph file knows and what the paper knows, side by side.

The relationship to a load is **optional, and always a pointer to something outside this document**: a page may name a load
developed in ChamberSim, in GRT or in QuickLoad, several pages and several days may name the same one, and a page may name
nothing at all — a box of factory ammunition, someone else's rifle, a borrowed load. Nothing is required, nothing is enforced,
and nothing is rewritten behind the user's back (§5.4, §6.3).

Folder naming, source and output artefacts, and the JSON document are in §4.1 and §5. The interface is §9, the phases and
tests §11, and the decisions — settled and open — §12.

This is the specification of a **new Go program** (§14), so nothing here is the current Qt code; where the arithmetic, a file
format or a field ID is already fixed by ChamberSim Reloaded v0.20, the reference implementation is cited with file and line
and the Go side must match it (§2). Ballistic-side formulas live in [Ballistics_math.md](../Ballistics_math.md), the screen map in
[Mapped.md](../Mapped.md), the data layers in [Data_stack.md](../Data_stack.md).

---

### 1. What the record has to capture

A shot group is four things at once: **where** the holes are on paper, **how fast** each bullet was going, **what** was
loaded, and **when and where** it happened. A program that captures only the first gives a group size; one that captures all
four gives a result you can act on — a load that is accurate *and* consistent, or one that is neither, and the difference
between a bad load and a bad day.

The workflow below is therefore a requirement, not a description of anybody's product: it is the order in which the four
facts can be captured without being lost. It was settled by working through a set of reference screens kept locally in
`diagrams/b-x/` (provenance in §13); those screens are cited here as evidence for *why* each step exists, and every label is
ours.

#### 1.1 The flow, step by step

| # | Step | Our screen | What it is for | Evidence |
|---|---|---|---|---|
| S0 | New entry | **Entry** — date, location, shooter, conditions | the four facts that belong to the whole day, typed once | the reference set opens a session before anything else |
| S1 | Choose the page | **Shot places** — one per piece of paper, each at one distance | 100/200/300 m is three pages; two rifles on one sheet is still one page | the reference set carries a preset per distance and gun |
| S2 | Start the page | **Place** — target distance and photograph | what the paper is: how far away it was, and what it looked like | a photo is the first artefact of a page |
| S3 | Add the photo | **Upload photo** | one page, one photograph of the paper | a photo, taken or chosen, is the first artefact |
| S4 | Set the reference | **Set reference** — a length, then two points on it | the pixels-per-millimetre that makes every later number a measurement | a 2.0 cm segment is placed, then spanned |
| S5 | Add targets | **Targets** — one per aim, each with its **gun, calibre, bullet, load** | a sheet with three bulls is three measurements, and may even be three calibres | a second aim is a first-class action |
| S6 | Mark the holes | **Mark impact** — one click per hole, into the selected target | the geometry, in the order the shots were fired | a running count of marks, and undo |
| S7 | Map the chronograph | **Map** — target ↔ dataset, first shot | the speed and time of each hole | — (the reference set has no chronograph) |
| S8 | Read the results | **Results** — group, MR, W/H, ATZ, offsets, distance; average, SD, spread, KE, PF | the four facts joined up | a flat card of group figures |
| S9 | Compose | **Compose** — drag and scale the card, add labels | an artefact a shooter will keep and share | a panel placed by hand, resized by gesture |
| S10 | Save | **Save** — overlay to `output_artefacts/` | the record, and the picture of it | a saved record and an album image |

Six properties follow from that order, and each of them is a design constraint rather than a preference:

- **The aim comes before the holes.** Every hole is measured from a point of aim, so the aim has to exist first. Marking
  holes and re-referencing them later is possible, but it is the exception, not the flow.
- **A page may carry several targets.** Each is its own aim, its own holes, its own group, its own card and its own
  chronograph mapping (§5).
- **The distance belongs to the page, and is stated once.** Every angle — MOA, MIL, ATZ — is computed from it. No second
  distance exists to contradict it.
- **The reference is a length chosen first, then placed.** Two clicks with a known span; the length is re-openable later.
- **The composition is data.** The card is dragged and resized by the user, so where it sits is part of the record and the
  export is reproducible from the document alone.
- **A session may be marked private.** The reference set calls it `Guest Mode`: a shoot that must not count towards history
  statistics. Ours is `ShotPlace.Guest`.

#### 1.2 The pipeline, in the order the maths happens

```mermaid
flowchart LR
    PROF["page identity<br/>gun . calibre . distance . load"] --> IMG["photo<br/>uploaded"]
    IMG --> REF["reference<br/>A then B, length preset<br/>2.0 cm or 1.0 in"]
    REF -->|"pxPerMm = AB / mm"| MM["millimetre frame<br/>origin = each target's aim"]
    AIM["targets<br/>one aim each"] --> MM
    IMP["impacts<br/>marked in firing order"] --> CONV["px to mm<br/>about that target's aim"]
    MM --> CONV
    CONV --> ST["group statistics<br/>ES (longest pair), W/H, MR,<br/>POI, MOA/MIL, ATZ"]
    CHR["chronograph dataset<br/>speed + time per shot"] --> SESS["session statistics<br/>average, SD, spread, KE, PF"]
    ST --> CARD["results card<br/>draggable, resizable"]
    SESS --> CARD
    CONV --> OVER["overlay<br/>rings, numbers, aims, ES circle, POI dot"]
    CARD --> OVER
    OVER --> SAVE["save<br/>composite image"]
    SAVE --> HIST["the day's record"]
```

There are four transformations and nothing else: `pxPerMm`, pixels to millimetres about an aim, the group statistics, and
the millimetre-to-angle conversion for the card. That is why the maths we already have (§8) is enough, and why adding the
chronograph costs us no geometry at all.

#### 1.3 What the reference screens decided

| # | Question | Answer |
|---|---|---|
| 1 | rotation | no turn inside the marking flow: the photo is taken square to the sheet. We keep an explicit `Rotate 90°` because a desktop app reads files from anywhere, and the index once rotated a JPEG behind the user's back |
| 2 | reference | a **preset length placed before the click**, re-openable afterwards; the segment is kept, not just its result |
| 3 | order | **the aim before the impacts**, always |
| 4 | holes | a running count and an undo; no exclude-from-statistics in the reference set, so `ignored` is our addition |
| 5 | group basis | **centre to centre.** `ES 27.97 mm = sqrt(23.69² + 14.87²)` with no calibre term, and a second sheet gives `ES 34.21 mm` below its own box diagonal `sqrt(26.87² + 33.26²) = 42.76` — so ES is the **longest pair of centres**, not the box diagonal, and no bullet diameter is added anywhere |
| 6 | several aims | several per sheet, each with its own impacts; **distance and calibre are per sheet**. Our model names that level **target** and stores its aim as the origin of its own frame |
| 7 | rounding | shown: cm 3 dp, MOA 3 dp, inch 2 dp. Stored: not observable, so ours keeps full precision and rounds only on the card |
| 8 | CSV | not in the reference flow; ours writes it (§7.1) |
| 9 | "3×3" | a **sheet type**, not three photos: a printed three-bull sheet marked by hand |

Still open, and closed by whoever answers first:

1. **`Card` vs bare text** (S9): two renderings of the same numbers, or the card and a text-only variant? We render both
   (`panelStyle`, §7.4) and the manual shows the pair.
2. **Labels**: free text with a size, or a fixed vocabulary? Ours: free text, position, size, colour.
3. **The report screen** exists in the reference set and is not among the screens kept. Ours is §10.

---

### 2. What the app must reproduce, and where the reference behaviour lives

This is a new program, in Go, so there is no code to inherit — but the arithmetic and the file formats are not open to
re-invention. Three things are fixed by the C++ core that already ships in ChamberSim Reloaded, and the Go implementation has
to match them to the last digit. The table is the parity contract: the behaviour, where the reference implementation lives
today, and what Go must produce.

| Behaviour | Reference today (C++ core) | Go must produce |
|---|---|---|
| per-shot statistics: count, mean, **sample** SD (n−1), extreme spread | `csr::statistics()` `src/core/measurement.cpp:167`, `ShotStatistics` `measurement.h:79-88` | identical figures; the vectors are §8.3 |
| group geometry: ES as the longest pair, W/H, MR, CEP, POI, MOA, MIL, ATZ | not in the C++ core — specified here, §8 | §8.2's two sheets, to 3 decimals |
| chronograph readers: Garmin FIT, Garmin CSV, Garmin XLSX, Labradar CSV, MagnetoSpeed CSV | `readChronograph()` `chronograph.cpp:251` (FIT), `:371` (CSV), `:551` (xlsx) | one `Session` per file: per-shot time, speed, Δavg, energy, power factor, bore, note, plus the device's own summary (§2.1) |
| load file readers: `.csrload` and `.grtload` | `LoadFile::read()` `src/core/loadfile.h:104`, `kOriginalSuffix` `:83` | title, propellant, charge, bullet mass — best effort, only to fill the load picker (§5.4) |
| unit conversions: mm ↔ in, m/s ↔ fps, J ↔ ft·lb, MOA/MIL/click | `Quantity` `src/core/units.h:33-49`, `UnitPreferences` `unitprefs.cpp:40-57` | the same factors and the same rule that the document stores SI; **and the user's own choices are inherited** from `units/system` + `units/field/…` when ChamberSim is paired (§9.3) |
| JSON reading with unknown keys preserved, atomic save | `readJsonObject()` `src/core/lazyfile.h:37`, `QSaveFile` `loadfile.cpp:367` | `encoding/json` plus a raw-message map for unknown keys; temp file, `fsync`, `os.Rename` |
| photo import: copy, uuid name, keep original name | `Logbook::importPhoto()` | identical, §4.1 |
| field IDs for the help system (`entry/date`, `place/distance`, …) | `panel/key` `propertypanel.cpp:391` | the same strings as `data-field` attributes (§9.2) |

What the Go app adds — the actual feature — is everything the C++ core does not have: the **entry store** and its directories,
the **chronograph dataset** with times and energies, the **target geometry**, the **impact ↔ shot junction**, the **overlay
renderer** and the **interface**.

#### 2.1 The chronograph formats it must read

Five sources, one normalised result. Everything is converted on import to **m/s** for speed, **joules** for energy, and the
device's own summary is kept **verbatim** beside ours, never recomputed (that is the whole point of §8.3).

| Source | `Dataset::format` | Files | What we take | Parser status |
|---|---|---|---|---|
| **Garmin Xero — FIT** | `garmin-xero/fit` | `.fit` | the Xero writes **manufacturer-specific** messages: `388` per shot (speed mm/s, timestamp, shot number) and `387` for the session summary. Standard `record`/`session` are the fallback for other devices (§2.1) | C++ reads it today (`readGarminFit`); Go parser new, and now specified against a real file |
| **Garmin Xero — CSV** | `garmin-xero/csv` | `.csv` | the same session as a table: `SPEED (MPS)` **or** `Speed (FPS)`, `Δ AVG`, `KE`, `Power Factor`, `Time`, bore flags, notes, summary lines | C++ reads speeds only; Go reads the whole table |
| **Garmin Xero — Excel** | `garmin-xero/xlsx` | `.xlsx` | one sheet = one session, same columns as the CSV, typed as numbers | C++ reads speeds only; Go reads the whole sheet |
| **Labradar** | `labradar/csv` | `SRxxxx Report.csv` per series, from the card's `LBR/` folder | per-shot `V0` (and `Vx` at the configured distances), the shot's date/time, and the series summary (min, max, avg, SD, ES, PF) | new; the report is **semicolon-delimited** with a `sep=;` first line (§2.1.1) |
| **MagnetoSpeed** | `magnetospeed/csv` | `Magnetospeed-<date>-LOG.CSV` | blocks of `Series,<n>, Shots:, <count>` + a `Series,Shot,Speed` table, with the unit **in each row** | new, and now specified against a real file (§2.1.2) |
| **typed by hand** | `manual` | — | the numbers the user types, plus a summary they type | trivial |

Two rules keep five parsers honest:

1. **Sniff before parsing.** A FIT file starts with a 12- or 14-byte header whose bytes 8–12 are `.FIT`; an `.xlsx` is a ZIP
   (`PK\x03\x04`) with `xl/workbook.xml` inside; everything else is text, and the header line decides whether it is a Garmin,
   Labradar or MagnetoSpeed table. The extension is a hint, never the decision.
2. **Fill only what the file has.** A format that carries no time leaves `time` empty; one that carries no energy leaves
   `energy_J` empty and the app computes it from the bullet mass when it can. Nothing is fabricated, and the summary's
   `sdConvention` says which side of §8.3 the figures came from.

##### The Garmin session, column by column

`diagrams/100m.xlsx`, one sheet = one session ("Rifle session started at 09:41", 9 December 2026):

| Column | Example | Today (C++) | Go must read it | Note |
|---|---|---|---|---|
| `#` | 1…5 | ✔ implicit | ✔ | shot number |
| `Speed (FPS)` | 2632.9 | ✔ → m/s | ✔ | the CSV says `SPEED (MPS)`: same column, other unit |
| `Δ AVG (FPS)` | −9.1 | ✘ | ✔ | signed deviation from the session mean |
| `KE (FT-LB)` | 2262.3 | ✘ | ✔ | the device's own energy: `m·v²/450436` (§8.3 reproduces it exactly) |
| `Power Factor (kgr·ft/s)` | 387.0 | ✘ | ✔ | `m_gr·v_fps/1000`, exact |
| `Time` | 10:01:52 | ✘ | ✔ | **the shot time** — what tags a hole to a moment |
| `Clean Bore`, `Cold Bore` | tick | ✘ | ✔ | per-shot flags |
| `Shot Notes` | text | ✘ | ✔ | per-shot remark |
| summary `AVERAGE SPEED 2641.9`, `STD DEV 6.6`, `SPREAD 19.3`, `AVERAGE POWER FACTOR 388.4`, `PROJECTILE WEIGHT 147.0`, `AVG KINETIC ENERGY 2277.9`, `SESSION NOTE`, `DATE` | | ✘ | ✔ verbatim | computed by the device with **population σ** `6.62`, where our sample SD gives `7.40` |

##### The FIT reader, against a real file

The sample session settles this: `12122026_Matroosberg_GLeonard/chrono/` holds the same 20 shots as `.fit`, `.csv`
and `.xlsx`, and the FIT does **not** use the standard `record` message for shots. It writes Garmin's own message numbers.

The file, decoded:

```
header   14 bytes: size 14, protocol 0x10, profile 21147, data 415, ".FIT", crc 0x92a8
messages file_id (0), file_creator (49), device_info (23),
         session summary (387) × 1,
         shot (388) × 20
```

| Message | Field | Meaning in this file | Value, shot 1 |
|---|---|---|---|
| `388` (shot) | `253` | timestamp, u32, **seconds since 1989-12-31 UTC** | `1165989055` → 2026-12-12 05:50:55Z |
| | `0` | speed, u32, **millimetres per second** | `855368` → 855.368 m/s |
| | `1` | shot number, u16 | `1` |
| `387` (session) | `0`, `1`, `2` | min, max, **average** speed, mm/s | 841.297 / 863.829 / 852.819 m/s |
| | `6` | **SD**, mm/s | `5264` → 5.264 m/s (population σ, §8.3) |
| | `3`, `5` | shot count, projectile weight ×10 | `20`, `2500` → 250.0 gr |
| | `4` | flags | `1` |

So the reader is definition-driven with a documented Garmin mapping, and a standard fallback:

1. **Header** — 12 bytes, or 14 with a CRC: header size, protocol version, profile version, data size (u32 LE), `.FIT`, CRC.
   Validate the signature; a wrong size or a bad CRC is an error, not a guess. The data area ends at `size + dataSize`; the
   last two bytes of the file are its CRC.
2. **Definition messages** — header byte with `0x40` set: local type in bits 3–0, developer flag in bit 5, then a **reserved
   byte**, architecture (0 = little-endian), global message number (u16), field definitions (number, size, base type), and —
   when the developer flag is set — the developer field definitions. Definitions are per local type and are re-sent when the
   shape changes.
3. **Data messages** — `0x40` clear. If bit 7 is set it is a **compressed timestamp** header: local type in bits 6–5, the time
   offset in bits 4–0, and no timestamp field in the payload. Otherwise the local type is bits 3–0. Decode each field per its
   definition, applying the base type's scale and offset (a speed field in km/h is `uint16` with scale 1000 — the definition
   decides, never the field number).
4. **Garmin's messages** — `388` → a shot (`0` speed, `253` time, `1` number); `387` → the summary (`0` min, `1` max, `2` avg,
   `6` SD, `3` count, `5` weight ×10). Both are in mm/s, so `×1e-3` gives m/s.
5. **Standard fallback** — for a device that writes the standard profile: `record` (`20`) fields `253` timestamp, `9` speed,
   `73` enhanced speed; `session` (`18`) for the totals. A file may hold both shapes; the reader takes whichever it finds.
6. **Ordering** — shots ordered by timestamp, then by shot number, then by file order; the number in the file is kept when it
   is there, because it is the device's own count.

Everything else in the file — GPS, heart rate, developer fields, unknown message numbers — is skipped without error. A reader
that throws on an unknown message is a reader that breaks on the next firmware.

##### The three files of one session, compared

The same 20 shots, imported from each format:

| Shot | FIT (mm/s) | CSV (fps) | CSV → m/s | XLSX (fps) | FIT clock (UTC) | CSV/XLSX time |
|---|---|---|---|---|---|---|
| 1 | 855.368 | 2806.3 | 855.360 | 2806.3 | 05:50:55 | 07:50:55 |
| 6 | 863.829 | 2834.1 | 863.834 | 2834.1 | 06:12:03 | 08:12:03 |
| 10 | 841.297 | 2760.2 | 841.309 | 2760.2 | 06:50:35 | 08:50:35 |
| 20 | 854.047 | 2802.0 | 854.050 | 2802.0 | 07:14:35 | 09:14:35 |

and the summaries agree too: FIT `min 841.297 · max 863.829 · avg 852.819 · SD 5.264 m/s · 20 shots · 250.0 gr`, CSV
`2798.0 fps · SD 17.3 · spread 73.9 · avg PF 699.5 · 250.0 gr` — `852.819 × 3.28084 = 2798.0`, `5.264 × 3.28084 = 17.27`, and
`73.9 / 3.28084 = 22.5 m/s = 863.829 − 841.297`. Three formats, one session, no contradictions.

Three facts fall out of that table and change the importer:

- **The FIT is the precise source.** It carries mm/s; the CSV and XLSX carry fps rounded to one decimal. Where both exist,
  the FIT's value wins and the CSV's is kept for the record; where only the CSV exists, 0.3048 does the rest.
- **The FIT is UTC; the CSV and XLSX are local wall clock.** The two differ by exactly two hours here — the session was shot
  in South Africa. So the importer stores a **wall clock plus the session's offset**, and derives the offset by comparing the
  two files when both are imported (`05:50:55Z + 120 min = 07:50:55`). Nothing is invented when only one file exists: the
  offset comes from the config, or from the machine, and the field says which (§5.3).
- **The XLSX stores every cell as text.** The sheet is `A1:I32` with all values in `sharedStrings.xml` — `"2806.3"`, not
  `2806.3` — so the Go reader must handle shared strings *and* parse numbers out of them, and must not assume numeric cells.
  The CSV, for its part, starts with a UTF-8 BOM and a quoted title line.

The sample also gives the importer its first regression fixture: three files, twenty shots, one expected result.

**Fixture status, honestly:** the twenty-shot CSV is the real file, byte for byte. The `.fit` and `.xlsx` in `testdata/` are
**reconstructions** written to the same shapes by `testdata/make-fixtures.py`, because the originals were lost while the first
version of the importer was being tested — it copied a file onto itself and truncated it. The reconstructions carry the true
numbers (the FIT's mm/s speeds, UTC timestamps and summary; the XLSX's shared-string table), so they exercise the parsers
exactly where it matters, but they are not the device's bytes. The four original chronograph files need to be copied from the
Garmin and the MagnetoSpeed card again.

##### 2.1.1 Labradar: the report file

A Labradar writes to its SD card, not to a download: one folder per series under `LBR/`, holding `SR0001 Report.csv`, and a
`TRK/` subfolder with one `Shot0001 Track.csv` per shot (the whole flight, a velocity every ~1 yard). We read the **report**;
the track files are a later, separate idea — they would give a ballistic coefficient, not a group.

What is known and specified:

- **Delimiter** — `;`, and the file starts with a `sep=;` line (a spreadsheet hint). A comma-split reader sees one column.
- **Preamble** — `key;value` lines before the table: `Device ID`, `Series No`, `Shot No` (the track files show exactly this
  shape, and the report carries the same header style).
- **Columns, by name, not position** — the report carries, per shot, the shot number and time and `V0` (muzzle velocity) plus
  `Vx` at the distances configured on the unit, with `KE` and `PF` beside them; then a series summary of min, max, average,
  SD, ES and PF. Column *names* differ between firmware generations and between the classic and the LX, so the reader matches
  names (`Shot`, `V0`, `Vel`, `Speed`, `Time`, `SD`…) and ignores what it does not recognise.
- **Units** — the unit is a preference on the device (`fps` or `m/s`, `yd` or `m`); the report says which, and the reader
  trusts the file rather than a guess.
- **Series, not file** — one report = one series = one string, which is exactly our `Dataset`.

Two honest caveats: the **exact column list of the report** is unconfirmed here (no Labradar file in hand), and the LX's
firmware 1.4.3 "enhanced CSV export" adds meteorological data and a ballistic coefficient. So the Labradar parser is written
defensively — delimiter and `sep=` detected, columns by name, unknown columns preserved as extra — and it will need one real
file to be frozen, exactly as the Xero did.

##### 2.1.2 MagnetoSpeed: the log file, against a real file

`11022023_xxx_GLeonard/chrono/Magnetospeed-11022023-LOG.CSV` — ASCII, CRLF, trailing spaces, and **seven series in one
file**:

```
Series,11, Shots:, 5
Min,2274, Max,2670
Avg,2534 ,S-D, 167
ES , 396

Series,Shot,Speed
11, 1, 2670, ft/s
11, 2, 2457, ft/s
...
----,----,----,----
```

| Line | Meaning | Example |
|---|---|---|
| `Series,<n>, Shots:, <count>` | starts a series block | `11`, 5 shots |
| `Min,<v>, Max,<v>` | the block's summary | 2274 / 2670 |
| `Avg,<v>,S-D,<v>` | average and **standard deviation** | 2534, 167 |
| `ES ,<v>` | extreme spread | 396 |
| `Series,Shot,Speed` | the column header of the table that follows | — |
| `<series>, <shot>, <speed>, <unit>` | one shot; **the unit is in the row** (`ft/s` here, `m/s` on a metric unit) | `11, 1, 2670, ft/s` |
| `----,----,----,----` | ends the block | — |

Three consequences, all of them things a parser gets wrong on the first try:

- **One file, several datasets.** A MagnetoSpeed log is a whole session of strings, so the importer produces **one `Dataset` per
  series**, all pointing at the same file and distinguished by `Dataset.Series` (`"11"`, `"12"`, …). A ladder shot as seven
  strings becomes seven datasets, each mapping to its own target — which is exactly the model of §5.2.
- **There are no timestamps.** The format has a shot number and nothing else, so `time` stays empty and the impact mapping
  relies on order. Nothing is invented.
- **The SD is the sample SD, not the population.** Series 14 declares `S-D 10.7`; recomputed from its six speeds the sample SD
  is `10.7` and the population σ is `9.8`. Series 11 declares `167`, sample `168.0`, population `150.2`. So MagnetoSpeed and
  Garmin **disagree about what SD means**, and the document records which device said what (§8.3).

> **Still useful to have:** a **Labradar** report file (`SRxxxx Report.csv`). It is the one format specified here from
> documentation rather than from a file, and the Xero exercise showed how much a real file corrects. Everything else in this
> section is now written against something real.

---

### 3. Cross-reference with Todo.md

| Todo line | Here | Note |
|---|---|---|
| `Shot history → Name, Date, Location (GPS), General conditions` | §5 `Entry` | the **day**: date, **one location**, GPS (opt-in), conditions — and the **shooter** |
| `→ targets → Direction (from platform), Elevation (up/down degree)` | §5 `Entry::conditions` | stored now, used when exterior ballistics arrives |
| `Shot history → Name, Date, Location` and the shot page in one place | §4, §5 | the logbook is the history; a shot place is the page for one sheet at one distance; the chronograph rides along |
| `Load per Gun Profile, per Load (shots per gun, per load, averages)` | §5 `Target.Gun`, `Target.Load` | each target names its gun and its load, so *shots per gun* and *shots per load* are the same query over targets — and a page, let alone a day, may hold several guns |
| `Garmin Speed readings (Excel, CSV or fit file) or Labradar (CSV) or Magneto speed (CSV)` | §2.1, §6.2 | five formats, one `Dataset`: speed, time, Δ AVG, KE, power factor and the device's own summary. All five parse; Labradar waits for a real file |
| `Load photos` | §6.3 | sheet photos in `source_artefacts/`; a load photo gallery is the same folder, other owner |
| `Ballistic-X like Functionality` | §1.1, §6, §7, §8 | the marking flow, the marks, the results, the composition, the statistics — ours, written from the workflow, not borrowed: §13 |
| `per Load`, `averages` | §6.8 | the day's summary pools its shot places (`guest` ones excepted); per-load averages are a query |
| `Gun Profile's (GunLib)` | §5, §6.3 | `Target.Gun` is name+id, and the presets stand in for a profile; the profile itself — chamber, brass, trigger, scope ([Todo.md](../Todo.md)) — is ChamberSim's GunLib job, and the logbook only ever reads a name |
| `field by field metric/imperial` | §9.3 | everything reads the unit set, which is inherited from ChamberSim when paired; group angle and ATZ have their own picks |
| `control/command mouse over … unique ID` | §9.2 | `entry/*`, `place/*`, `target/<n>/*`, `impact/<n>/*`, `dataset/<id>/*` in the [Mapped.md](../Mapped.md) scheme |

---

### 4. The logbook, and the words for its parts

The hierarchy is the one you described. A **Shot Place** is the page where the shots of one sheet are recorded — one photo,
one distance, one scale, one gun, one load, and as many targets as the paper carries; a **target** is one aim on that page
with its own holes and its own chronograph data.

| Word | Is | Owns |
|---|---|---|
| **Logbook** | the whole collection — a root folder of day folders (§4.1), openable with or without ChamberSim | one folder per shooting event |
| **Entry** | **one shooter's session**: date, **one location**, shooter, conditions | datasets, shot places, note |
| **Dataset** | one chronograph string as imported or typed: file, format, imported at, shots, the device's own summary | shots with time, speed, Δ AVG, KE, power factor, bore flags, notes |
| **Shot Place** | **one page**: one photo, one distance, one scale — the paper | its targets, the page's labels |
| **Target** | **one aim on that page**: its point of aim, the holes that went into it, and the chronograph string behind them | its aim (`POA`), its impacts, **its dataset and first shot**, its group, its card |
| **Impact** | one hole on the page, numbered **in the order it was tagged** — the firing order shared by the whole page | x/y in mm **from its target's aim point**, its shot, ignored flag, remark |

A session with three distances is one entry and three pages. A session with two loads at the same distance is two pages. A
session with **two rifles** is also two pages and still one entry: the entry owns the place, the weather and the shooter, and
each target owns the gun it was shot with. The **gun and the load are properties of the target**, not of the entry, because
that is how a ladder is shot, how two rifles share a bench, and how one sheet can hold three calibres.

**Two shooters on one day at one range are two entries, not one.** A logbook may well hold a club's records: the same
`ddmmyyyy` and the same location, several times over, each with its own guns, loads, photographs and chronograph files. The
folder name carries the shooter for exactly that reason (§4.1), and the root index keeps date, location and shooter so the
list can group them by the day without opening a single document.

A page may hold **several targets** — a three-bull sheet, a sheet with a group at each corner, a load ladder drawn on one
sheet, or the same sheet used by two rifles. Each target has **its own point of aim**, **its own impacts**, **its own gun,
calibre, bullet and load**, and **its own chronograph data**. Every impact's millimetres are measured **from its own target's
aim**, so three groups on one photo are three independent measurements rather than one mixed cloud. A target is a set of
impacts grouped around a common point of aim; the POA is a coordinate inside it.

**The firearm and the bullet belong to the target, not to the page**, because a page is a piece of paper and paper does not
care what shot it: one sheet can hold a .223 group and a .300 PRC group, three different calibres, or five charges of one
load. So `gun`, `caliber`, `bulletDiameter_mm` and the load pointer live on `Target`, and the page keeps only what is genuinely
shared — the distance, the photograph and its scale. That also means **each target exports its own overlay image** (§7.3): a
page with five targets produces five output files, each with the marks, the card and the numbers of its own POA.

A preset — gun, calibre, target distance ([`IMG_0516.PNG`](../diagrams/b-x/IMG_0516.PNG)) — has no separate object here: it is
our **gun profile** plus the page's target distance, offered as a preset that fills the form (§6.3). We are not adding a third
profile store beside the loads and the guns.

#### 4.1 The folders

```
<root>/                                   # the logbook folder, or any folder `--root` names
├── run.sh                                # starts the window (the program lives in app/)
├── config.json                           # settings, presets, the remembered root (§9.3)
├── index.json                            # every entry: date, location, shooter, its pages, and
│                                         # each page's targets beneath it (§4.2)
├── app/                                  # the program: sources, and build/bin/Logbook.app
└── data/                                 # the shoot records, one folder per entry
    ├── 09122026_Bisley_Range_G_Smit/     # <ddmmyyyy>_<location>_<shooter>, spaces -> _
    │   ├── logbook.json                  # the entry: its shot places, targets, datasets
    │   ├── source_artefacts/             # PRE: the photos as uploaded, never rewritten
    │   │   ├── 3d1f7c2e-….jpg
    │   │   └── 81aa50d4-….png
    │   ├── photos/                       # interesting entry photos (+ hidden plate visuals, not listed in Photos)
    │   ├── output_artefacts/             # POST: one overlay per target, plus exports
    │   │   ├── 100m_t1_300PRC_N55542.5_overlay.png
    │   │   ├── 100m_t2_223Rem_55gr_overlay.png
    │   │   └── 100m_shots.csv
    │   └── chrono/                       # the chronograph files themselves
    │       ├── 100m.xlsx                 # Garmin Xero
    │       ├── labradar_100m.csv         # Labradar
    │       └── magnetospeed_100m.csv
    ├── 09122026_Bisley_Range_J_Van_Wyk/  # same day, same range, another shooter: another entry
    │   └── …
    └── 13122026_Krokodilspruit_Range_G_Smit/
        └── …
```

The root holds only the two settings files (`config.json`, `index.json`), the launcher and the two folders: `data/` is the
logbook itself (the records) and `app/` is the program. `index.json` stays in the root, outside `data/`, because it is
derived from everything in `data/` and belongs to the folder rather than to the records.

Each entry directory is self-contained: the document plus every artefact that document mentions. Copy it to another machine,
zip it, put it on a stick — it still opens, because every path inside is relative to the directory it sits in.

| Rule | Why |
|---|---|
| folder name = `ddmmyyyy_` + the **location** + the **shooter**, spaces replaced by `_` | sorts chronologically, reads like the label on the box, and survives every file system |
| the shooter is part of the name because **one day at one range may hold several shooters' entries**; it also means adding a second entry never renames the first | a folder that has to be renumbered when a club-mate arrives is a folder that breaks every path pointing at it |
| the location is used **exactly as typed**, case preserved; only what a file system forbids is replaced (`\`, `/`, `:`, `*`, `?`, `"`, `<`, `>`, pipe → `_`), leading/trailing dots and blanks trimmed, empty → `Range` | the folder is the label the shooter typed. No case folding, no canonical list: `Bisley Range` and `bisley range` are two folders, which is what "as typed" means |
| renaming the entry's location or shooter renames the folder, with everything inside it | the folder and the entry can never disagree about which day, place and person they are |
| **one location per entry**, so the location is written once and every page inherits it | that is what a range session is; a second location is a second entry |
| the combo of past locations is a **convenience**, not a merge: it offers the spellings already used and writes back whatever is typed | "as typed" stays true, and the same range still tends to be spelled the same way twice |
| **the photos are copied** into `source_artefacts/`, never referenced in place | Camera Roll and Downloads move; a shot place that loses its picture is a broken record |
| source files are named by the shot place's uuid (+ the original suffix); the original name is kept in the JSON | two `IMG_4821.JPG` never collide, renames never break a link |
| **outputs are named after what they show**: `<distance>_t<n>_<calibre>_<propellant><charge>_overlay.png` | a page of five targets is five images; a folder of `overlay.png` is useless in Finder, and `100m_t2_223Rem_55gr` needs no app to explain itself |
| the chronograph file is copied into `chrono/` on import, and `Dataset::file` points at it | the JSON keeps the numbers, the folder keeps the evidence, and both travel together |
| the document is plain `logbook.json` **inside its own directory** | the directory already says which day, place and shooter it is; the document inside it does not need to repeat that |
| `index.json` at the root is **derived**: written on save, never hand-edited, rebuilt by scanning the sub-directories when missing | it lists every entry with its pages and their targets, so a listing needs no document opened; it is the only thing in the root that is not an entry |
| `config.json` lives **inside the root**, not in a system config directory | the whole logbook — settings, entries, photographs — is one folder that can be copied, zipped or moved intact |
| the document and the three folders resolve **relative to each other** | copying or syncing one entry directory keeps that entry intact, on any machine |
| a load pointer resolves **relative to the entry directory when it can**, absolute otherwise | a load that was shot from a project folder still resolves after the entry is copied, if the two travel together |
| saving writes the whole document to a temp file, `fsync`s it and renames it into place | a crash mid-save leaves the previous file, never half of one; `os.Rename` is atomic on every platform we ship |
| unknown keys are kept in `Entry::extra` and written back | a newer version's fields survive an older version's save, the courtesy `readMeasurements()`/`writeMeasurements()` (`measurement.h:96-105`) show to `<Measurement>` |
| nothing here enters a load file or a `.grtload` | so there is nothing to strip on export, and no risk of teaching the original program a new element |

```mermaid
flowchart LR
    subgraph DAY["<root>/09122026_Bisley_Range_G_Smit"]
        JSON["logbook.json<br/>entry + shot places + targets + datasets"]
        SRC["source_artefacts/<br/>3d1f….jpg"]
        OUT["output_artefacts/<br/>100m_…_overlay.png"]
        CHR["chrono/<br/>100m.xlsx"]
    end
    CHR -->|"readChronograph()<br/>chronograph.cpp:551"| DS["Dataset<br/>shots + summary"]
    PH["photo"] -->|"store.ImportPhoto()"| SRC
    SRC --> SP["Shot Place<br/>reference, aims, holes"]
    DS -->|"firstShot"| SP
    SP --> ST["statistics<br/>ES, W/H, MR, POI, ATZ"]
    DS --> ST
    ST -->|"renderOverlay()"| OUT
    SP --> JSON
    DS --> JSON
    OUT --> REP["report"]
    JSON -.->|"on save"| IDX["<root>/index.json<br/>entry -> pages[] -> targets[]"]
```

---

### 5. The data model

**new** `internal/model` — the document, in Go, no dependencies beyond the standard library and `civil` for dates.
Geometry lives in **new** `internal/groupmath` (pure functions, testable without an image). Every struct is the JSON contract:
the tags are the field names of §5.1, and anything this version does not know is kept in `Extra` and written back untouched.

```go
package model

import (
    "encoding/json"
    "time"

    "cloud.google.com/go/civil"
)

// One hole, in its target's frame: millimetres, x right (windage), y up (elevation), origin = that target's aim.
type Impact struct {
    N           int     `json:"n"`                      // 1..m WITHIN ITS TARGET: tagging order = firing order of that string
    Xmm         float64 `json:"x_mm"`                   // measured from this target's aim point
    Ymm         float64 `json:"y_mm"`
    DatasetShot int     `json:"datasetShot,omitempty"`  // 1-based in that target's dataset, 0 = not linked
    VelocityMps *float64 `json:"velocity_mps,omitempty"`// only when typed in
    Time        *Clock  `json:"time,omitempty"`         // "10:01:52", wall clock, no zone invented
    Ignored     bool    `json:"ignored,omitempty"`      // a flyer kept for the record, out of the statistics
    Remark      string  `json:"remark,omitempty"`
}

// The two points that give the photo its scale, and what they are apart on paper.
type Reference struct {
    From     Point   `json:"from"`      // pixels in the stored image
    To       Point   `json:"to"`
    LengthMm float64 `json:"length_mm"` // what the user says A and B are apart: 20.0, 25.4, 50.8, ...
    Preset   string  `json:"preset"`    // "20 mm" | "1 in" | "10 mm" | "custom"
}

// A placement in fractions of the image, so it survives a crop, a resize and a re-render.
type Placement struct {
    X     float64 `json:"x"`               // top-left corner, 0..1 of width and height
    Y     float64 `json:"y"`
    Scale float64 `json:"scale,omitempty"` // 1.0 = natural size for this image width
}

// Free text the user adds to the composition ("147 gr ELD-M · 42.5 gr N555").
type Label struct {
    Text   string    `json:"text"`
    At     Placement `json:"at"`
    Colour string    `json:"colour,omitempty"`
}

// A load, by reference. Every field may be empty; the pointer is what matters, and it is never required.
type LoadRef struct {
    Source       string   `json:"source"`                 // "chambersim" | "grt" | "quickload" | "manual" | "other" | ""
    Path         string   `json:"path,omitempty"`         // a file, relative to the entry directory when it can be
    Name         string   `json:"name,omitempty"`         // a record inside another program's store (QuickLoad)
    Title        string   `json:"title,omitempty"`        // what the card and the report print
    Propellant   string   `json:"propellant,omitempty"`
    ChargeGr     *float64 `json:"charge_gr,omitempty"`
    MassGr       *float64 `json:"projectileMass_gr,omitempty"` // KE when the chronograph does not report it
    Model        string   `json:"model,omitempty"`        // the solver profile (ChamberSim only)
    Note         string   `json:"note,omitempty"`         // free-text provenance
}

// One target: a set of impacts fired at one point of aim, from one firearm, with one bullet and one load.
type Target struct {
    ID        string   `json:"id"`         // "T1", "T2", ... within the page
    Label     string   `json:"label"`      // "Top left", "300 PRC sighters", ... the user's own name
    Aim       Point    `json:"aim"`        // the point of aim: origin of this target's millimetre frame
    Gun       Gun      `json:"gun"`
    Caliber   string   `json:"caliber"`    // this target's, not the page's
    BulletMm  float64  `json:"bulletDiameter_mm"`
    Load      *LoadRef `json:"load,omitempty"`
    Impacts   []Impact `json:"impacts"`
    Dataset   string   `json:"dataset"`    // dataset id for THIS target, "" = every impact carries its own speed
    FirstShot int      `json:"firstShot"`  // impact n -> dataset shot firstShot + n - 1, within this target
    Manual    *Summary `json:"summaryManual,omitempty"` // typed SD / spread / average for this target
    Panel     Placement `json:"panel"`
    Style     string   `json:"panelStyle,omitempty"` // "card" (default) | "bare"
    Outputs   []string `json:"outputs,omitempty"`    // "output_artefacts/100m_t1_…_overlay.png"
    Ignored   bool     `json:"ignored,omitempty"`    // kept for the record, out of the page's pooled group
    Remark    string   `json:"remark,omitempty"`
}

// A ShotPlace is one piece of paper at one distance: a photo, its scale, and whatever was shot at it.
type ShotPlace struct {
    ID          string    `json:"id"`             // uuid, also the base name in source_artefacts/
    Label       string    `json:"label"`          // "100 m · sheet 1"
    DistanceM   float64   `json:"distance_m"`     // the one distance this paper was at
    Photo       string    `json:"photo"`                   // the image we render: "source_artefacts/3d1f….jpg"
    PhotoSource string    `json:"photoSource,omitempty"`   // the original as uploaded, which may be HEIC
    PhotoName   string    `json:"photoOriginalName"`       // "IMG_0539.HEIC"

    Crop        *Crop     `json:"crop,omitempty"` // nil = the whole photo
    Reference   Reference `json:"reference"`
    PxPerMm     float64   `json:"pxPerMm"`
    RotationDeg float64   `json:"rotation_deg,omitempty"`
    Kind        string    `json:"kind,omitempty"` // "standard" | "auto" | "paper" | "grid" | "steel"
    Targets     []Target  `json:"targets"`
    Labels      []Label   `json:"labels,omitempty"`
    Guest       bool      `json:"guest,omitempty"` // Guest Mode: kept in the entry, out of pooled averages
    Remark      string    `json:"remark,omitempty"`
}

// One row of a chronograph session; units normalised to m/s and J on import.
type ChronoShot struct {
    N        int      `json:"n"`
    Time     *Clock   `json:"time,omitempty"`      // "10:01:52"
    Velocity float64  `json:"velocity_mps"`
    DeltaAvg *float64 `json:"deltaAvg_mps,omitempty"`
    EnergyJ  *float64 `json:"energy_J,omitempty"`  // the device's own value
    PowerFact *float64 `json:"powerFactor,omitempty"` // kgr·ft/s, as reported
    Bore     string   `json:"bore,omitempty"`      // "" | "cold" | "clean"
    Note     string   `json:"note,omitempty"`
}

// The session's own summary, kept verbatim: "this is what your chrono said".
type Summary struct {
    Count        int      `json:"count"`
    AverageMps   *float64 `json:"average_mps,omitempty"`
    SdMps        *float64 `json:"sd_mps,omitempty"`
    SpreadMps    *float64 `json:"spread_mps,omitempty"`
    AverageJ     *float64 `json:"averageEnergy_J,omitempty"`
    AveragePF    *float64 `json:"averagePowerFactor,omitempty"`
    WeightGr     *float64 `json:"projectileWeight_gr,omitempty"`
    SDConvention string   `json:"sdConvention,omitempty"` // "population" | "sample" | "manual" | ""
    Note         string   `json:"note,omitempty"`
    Date         *time.Time `json:"date,omitempty"`
}

type Dataset struct {
    ID          string       `json:"id"`
    Name        string       `json:"name"`        // the session name from the file
    Format      string       `json:"format"`      // "garmin-xero/fit" | ".../csv" | ".../xlsx" | "labradar/csv" | "magnetospeed/csv" | "manual"
    File        string       `json:"file"`        // "chrono/…", relative to the entry document
    Series      string       `json:"series,omitempty"` // "11" — one file may hold several series (MagnetoSpeed, §2.1.2)
    ImportedAt  time.Time    `json:"importedAt"`
    TZOffsetMin *int         `json:"tzOffsetMin,omitempty"` // FIT is UTC, CSV/XLSX are local: the session's offset (§2.1)
    OffsetFrom  string       `json:"offsetFrom,omitempty"`  // "paired" | "config" | "machine" — where the offset came from
    Summary     Summary      `json:"summary"`
    Shots       []ChronoShot `json:"shots"`
}

type Entry struct {
    ID         string     `json:"id"`
    Folder     string     `json:"folder"` // "09122026_Bisley_Range_G_Smit" — from date, location and shooter
    Date       civil.Date `json:"date"`
    Shooter    string     `json:"shooter"`
    Note       string     `json:"note,omitempty"`
    Location   Location   `json:"location"`
    Conditions Conditions `json:"conditions"`
    Datasets   []Dataset  `json:"datasets"`
    Places     []ShotPlace `json:"shotPlaces"`
}

// The document as it sits on disk: one per entry directory.
type Document struct {
    Format int             `json:"format"` // 1
    App    string          `json:"app"`    // "logbook 0.1.0"
    Entry  Entry           `json:"entry"`
    Extra  json.RawMessage `json:"-"`      // unknown top-level keys, written back untouched
}
```

Why millimetres and not pixels: the same impact list has to survive a re-crop, a rotation, a better scan; and MOA is a
function of millimetres and distance, not of the camera. Only the aim point and the two reference clicks stay in pixels,
because they belong to that one image. Go's `float64` is a C double, so the arithmetic matches the C++ core bit for bit as
long as the **order of operations** matches too — which is what the parity vectors in §8.2 exist to check.

Why the page holds the distance and the target holds the firearm: **the distance is a property of the paper, the firearm is a
property of the shots.** Two rifles can shoot the same sheet at the same distance; the same rifle can shoot three sheets at
three distances. Putting either on the wrong object forces duplication — and duplicated data is data that will disagree.

Why a **target** is an object and not two fields on the page: each aim has its own group, its own card, its own numbering and
its own chronograph mapping, so it earns a struct. One target is the ordinary case and costs nothing.

Why placements are fractions: the card and the labels belong to the composition, not to the pixels. A `Placement` survives a
re-crop, a 90 degree turn and an export at another resolution, and it is what makes the export reproducible from the document
alone.

Why the entry carries copies of the numbers instead of pointing at the load: an entry is a **record of a day**. Refitting the
load, re-measuring a string or correcting a shot must not silently rewrite what was shot last Saturday. `Target.Load.Path`
and `Dataset.File` say where the numbers came from, so the app can offer `Refresh` when the source still exists — a deliberate
action, never automatic.

One thing the Go structs make explicit that the C++ sketch left implicit: **`time` is a `Clock`, not a `time.Time`.** A
chronograph writes `10:01:52` with no zone and no date; the date comes from the entry. Storing a wall clock and formatting it
next to the entry's date is honest; storing the moment as an instant in UTC is inventing information (§5.3).

---

#### 5.1 The document

One JSON **per entry**, called `logbook.json` inside that entry's directory, indented so it is diffable and hand-editable. The
directory is the unit of work — its photographs, its chronograph files and its document travel together — and the directory's
own name says which day, location and shooter it holds, so the document inside it does not have to repeat that (§4.1).

The alternative — one `logbook.json` at the root holding an array of day documents — was considered and rejected: it makes a
single mutable file the only copy of every day, so one bad save or one sync conflict loses the lot, two machines cannot hold
two days offline, and the day's photographs would live in a different tree from its record. A small `logbook/index.json` at
the root gives the benefit that alternative was after: written on save, it holds date, location, shooter and counts per entry
(nothing else), so the list needs no document opened and a search across entries has an obvious place to start.

The chronograph numbers are the real session; the impact coordinates are illustrative (the photo's own millimetres come out
of the marks):

```json
{
  "format": 1,
  "app": "ChamberSim Reloaded 0.22.0",
  "entry": {
    "id": "5f0c9a2e-6b1d-4c8f-9f3a-2d7e4b1c8a90",
    "folder": "09122026_Bisley_Range_G_Smit",
    "date": "2026-12-09",
    "shooter": "G. Smit",
    "note": "",
    "location": { "name": "Bisley Range", "latitude": null, "longitude": null, "altitude_m": null },
    "conditions": { "temperature_C": 21.0, "airPressure_hpa": 1013.0, "humidity_percent": 48.0,
                    "wind_mps": null, "windDirection_deg": null, "elevation_deg": 0.0 },
    "datasets": [
      {
        "id": "0b7e4c11-2a6d-4f2e-9d0a-71c33e5b8f42",
        "name": "Rifle session started at 09:41",
        "format": "garmin-xero/xlsx",
        "file": "chrono/100m.xlsx",
        "importedAt": "2026-12-13T20:10:00",
        "summary": { "count": 5, "average_mps": 805.3, "sd_mps": 6.62, "spread_mps": 5.9,
                     "averageEnergy_J": 3088, "averagePowerFactor": 388.4,
                     "projectileWeight_gr": 147.0, "sdConvention": "population",
                     "note": "", "date": "2026-12-09T09:41:00" },
        "shots": [
          { "n": 1, "time": "10:01:52", "velocity_mps": 802.5, "deltaAvg_mps": -2.77, "energy_J": 3067, "powerFactor": 387.0 },
          { "n": 2, "time": "10:02:15", "velocity_mps": 803.8, "deltaAvg_mps": -1.43, "energy_J": 3077, "powerFactor": 387.7 },
          { "n": 3, "time": "10:02:41", "velocity_mps": 805.3, "deltaAvg_mps": 0.06,  "energy_J": 3089, "powerFactor": 388.4 },
          { "n": 4, "time": "10:03:09", "velocity_mps": 806.3, "deltaAvg_mps": 1.01,  "energy_J": 3096, "powerFactor": 388.8 },
          { "n": 5, "time": "10:03:35", "velocity_mps": 808.4, "deltaAvg_mps": 3.14,  "energy_J": 3112, "powerFactor": 389.9 }
        ]
      }
    ],
    "shotPlaces": [
      {
        "id": "3d1f7c2e-5a44-4b02-9c11-77c0e5a1b3d2",
        "label": "100 m · sheet 1",
        "distance_m": 100.0,
        "photo": "source_artefacts/3d1f7c2e-5a44-4b02-9c11-77c0e5a1b3d2.jpg",
        "photoOriginalName": "IMG_4821.JPG",
        "crop": null,
        "reference": { "preset": "20 mm", "from": [812.5, 1640.0], "to": [946.7, 1655.1], "length_mm": 20.0 },
        "pxPerMm": 6.7134,
        "rotation_deg": 90.0,
        "kind": "standard",
        "targets": [
          {
            "id": "T1",
            "label": "Target 1",
            "aim": [1240.5, 890.25],
            "gun": { "id": "", "name": "Bergara B14 HMR" },
            "caliber": "300 PRC",
            "bulletDiameter_mm": 7.82,
            "load": {
              "source": "chambersim",
              "path": "../../loads/300prc_1.csrload",
              "name": "",
              "title": "300 PRC · N555",
              "propellant": "VV N555",
              "charge_gr": 42.5,
              "projectileMass_gr": 147.0,
              "model": "Physical Model",
              "note": "developed 2026-11-28, shot as loaded"
            },
            "dataset": "0b7e4c11-2a6d-4f2e-9d0a-71c33e5b8f42",
            "firstShot": 1,
            "summaryManual": null,
            "panel": { "x": 0.62, "y": 0.06, "scale": 1.0 },
            "panelStyle": "card",
            "impacts": [
              { "n": 1, "x_mm": -18.4, "y_mm": -5.5 },
              { "n": 2, "x_mm": -42.0, "y_mm": -20.3 },
              { "n": 3, "x_mm": -30.2, "y_mm": -12.9 },
              { "n": 4, "x_mm": -30.2, "y_mm": -10.0 },
              { "n": 5, "x_mm": -34.0, "y_mm": -14.0 }
            ],
            "outputs": [ "output_artefacts/100m_t1_300PRC_N55542.5_overlay.png" ],
            "ignored": false,
            "remark": ""
          }
        ],
        "labels": [ { "text": "147 gr ELD-M · 42.5 gr VV N555", "at": { "x": 0.05, "y": 0.02, "scale": 1.0 }, "colour": "" } ],
        "guest": false,
        "remark": ""
      },
      {
        "id": "81aa50d4-2c19-4e77-b3a0-4c2f8f1d6b55",
        "label": "200 m · sheet 2",
        "distance_m": 200.0,
        "photo": "source_artefacts/81aa50d4-2c19-4e77-b3a0-4c2f8f1d6b55.png",
        "photoOriginalName": "scan-02.png",
        "crop": { "x": 0.05, "y": 0.08, "w": 0.9, "h": 0.84 },
        "reference": { "preset": "1 in", "from": [812.5, 1640.0], "to": [983.1, 1640.0], "length_mm": 25.4 },
        "pxPerMm": 6.7134,
        "rotation_deg": 0.0,
        "kind": "grid",
        "targets": [
          {
            "id": "T1", "label": "Top left · Howa", "aim": [612.0, 664.0],
            "gun": { "id": "", "name": "Howa 1500 .223" },
            "caliber": ".223 Rem",
            "bulletDiameter_mm": 5.7,
            "dataset": "", "firstShot": 0,
            "summaryManual": { "count": 3, "average_mps": 801.6, "sd_mps": 3.9, "spread_mps": 9.8,
                               "sdConvention": "manual", "note": "read off the chrono display" },
            "panel": { "x": 0.62, "y": 0.06, "scale": 1.0 }, "panelStyle": "card",
            "impacts": [
              { "n": 1, "x_mm": -12.4, "y_mm": 3.1, "velocity_mps": 799.0, "time": "10:31:02" },
              { "n": 2, "x_mm": -8.1,  "y_mm": -6.7 },
              { "n": 3, "x_mm": 4.9,   "y_mm": 1.2 }
            ]
          },
          {
            "id": "T2", "label": "Top right · Bergara", "aim": [959.0, 668.5],
            "gun": { "id": "", "name": "Bergara B14 HMR" },
            "caliber": "300 PRC",
            "bulletDiameter_mm": 7.82,
            "load": { "source": "grt", "path": "../loads/300prc_grt.grtload", "name": "",
                      "title": "300 PRC · N555 42.5", "propellant": "VV N555", "charge_gr": 42.5,
                      "projectileMass_gr": 147.0, "model": "",
                      "note": "GRT 1.9.9, exported 2026-12-02" },
            "dataset": "5c2a8e77-9f10-4b3e-8a61-2f0d4c7e9b13", "firstShot": 1,
            "summaryManual": null,
            "panel": { "x": 0.62, "y": 0.32, "scale": 1.0 }, "panelStyle": "card",
            "impacts": [
              { "n": 1, "x_mm": 5.2,  "y_mm": -2.0 },
              { "n": 2, "x_mm": -1.7, "y_mm": 7.4 }
            ]
          }
        ],
        "labels": [],
        "guest": false,
        "remark": "second distance, two rifles on one sheet"
      }
    ]
  }
}
```

`panel` (per target) and each label's `at` are fractions of the image, so the composition is reproducible from the document
alone; the export is the photo plus exactly these placements (§7.3).

Three things in that document are worth reading twice.

**The page carries no firearm, calibre or load at all** — only the distance, the photograph and its scale. Those belong to
each target, which is why the 200 m sheet holds a .223 group and a .300 PRC group side by side: same paper, same distance, two
rifles, two bullets, two loads. Nothing on the page had to be duplicated or overridden to allow it.

**`T1` of the 100 m page points at a `.csrload`; `T2` of the 200 m page points at a `.grtload`; `T1` of the 200 m page points
at nothing.** Three sources in one document, all optional: `source` says where the numbers came from, `path` resolves relative
to the entry directory, and each target renders correctly if the file has since moved or vanished (§5.4).

**Only one target has been exported yet.** `T1` of the 100 m page carries an `outputs` entry; the others have none, because an
overlay is written when that target is finished. A page with five targets ends with five images in `output_artefacts/`, one
per POA, each named for the target that produced it.

**Its two targets have two different sources of speed.** `Top left` has no chronograph file — its first hole was read off a
display, the rest were not recorded — so it carries `dataset: ""` plus a typed `summaryManual` of three shots. `Top right` is
mapped to another session entirely (`firstShot: 1`). Each target numbers from 1 because each is its own string, and each
target's millimetres are measured from its own aim. Nothing is shared but the photo, the scale, the distance and the gun.

A page whose five targets all belong to one chronograph session says so five times — `dataset` the same, `firstShot` `1, 6,
11, 16, 21` — and the app offers that as the default when the next target is created (§5.2).

#### 5.2 How a target gets its speeds

Every target is one group, so every target carries its own source of speed:

| Mode | `target.dataset` | `target.firstShot` | Per impact |
|---|---|---|---|
| **mapped** — 5 holes ↔ shots 1–5 of a session | a dataset id | `1` | nothing: speed and time come from shot `firstShot + n − 1` |
| **continued** — the next target of the same string | the same dataset id | `6` (or `11` for the third) | nothing |
| **manual** — no chrono file, or a shot it missed | `""` | `0` | `velocity_mps` and/or `time` typed per impact |

`firstShot` is the only link, so renumbering holes moves the pairing and never the geometry, and a target may use any
contiguous slice of a session. A hole with no partner is drawn `#n —`, counted in the group, absent from the velocities.
The tab reports *"5 holes, 5 shots — mapped"* or *"7 holes, 5 shots — shots 6 and 7 have no speed"*; it never guesses.

A **file is not a session**: a MagnetoSpeed log holds seven series in one file, so importing it creates seven `Dataset`s that
share a `File` and differ by `Series` (§2.1.2). Garmin's three formats each hold one session, Labradar's report holds one per
file, and the mapping works on datasets — which is why it never has to know which device wrote them.

Because the mapping is per target, a page with five targets can be five sessions (one chronograph string per group — the
usual way a ladder is shot), five slices of one session (`1, 6, 11, 16, 21`), or any mixture. It also means a target may
legitimately have no speeds at all while its neighbours do: an unrecorded string, a borrowed chronograph, a hole found later.

`Add target` therefore prefills the new target's mapping by continuing the previous target's session where it stopped, and
prefills it with `""` when the previous target was manual. The group of each target is computed from its own holes; the page's
pooled group from all of them.

**The summary comes last, as it does on a chronograph.** After the last hole of a target is marked, that target's card shows
the three blocks of §6.8: the device's summary if a dataset is mapped, otherwise `summaryManual` — `SD`, `max spread`,
`average` typed from the readout, marked `"sdConvention": "manual"`. Typing it is always an option, even with a file, because
a chronograph can print one thing and export another.

#### 5.3 Time

A chronograph writes a **time of day**, not an instant, and the three Garmin formats disagree about whose day it is: the CSV
and XLSX print local wall clock (`07:50:55`), the FIT stores UTC (`05:50:55Z`). The importer therefore stores a **wall clock
plus the session's offset**, and never a bare instant:

| Field | Meaning |
|---|---|
| `ChronoShot.Time` | the wall clock the shooter saw: `07:50:55`, from the CSV/XLSX verbatim, or from the FIT after applying the offset |
| `Dataset.TZOffsetMin` | the session's offset, `+120` for this one |
| `Dataset.OffsetFrom` | `paired` when a FIT and a CSV/XLSX of the same session let the importer *measure* the offset, `config` when the user set it, `machine` when it fell back to the local zone |

The pair (entry date, wall clock, offset) is the shot's timestamp, and the display is always the wall clock, because that is
what the shooter wrote in the notebook. Nothing is silently shifted into the user's timezone — a logbook entry read in
London still says the session started at 07:44 where it was shot.

When only the FIT is imported, the offset comes from the config (default: the machine's zone) and `OffsetFrom` says so; when
the CSV arrives later, the importer compares the two and corrects the FIT-derived times if the offset was wrong. That is the
only reconciliation in the whole program, it is deterministic, and it is recorded rather than assumed.

A manual entry can tag an impact instead (`Impact.Time`). The time is shown next to the shot number in the table and, in the
overlay, next to the speed — so "shot 5 at 07:50:55" is a sentence a user can read off the picture.

#### 5.4 The load, which lives somewhere else

The logbook is its own application, so it cannot assume the load was developed in this program. It keeps a **pointer**, in
`LoadRef`, and the pointer may address five different things:

| Where the load came from | `source` | What is stored | Which app can open it |
|---|---|---|---|
| **ChamberSim Reloaded** | `chambersim` | `path` to the `.csrload`, plus the numbers as they were | ours; `Open in ChamberSim` when the file still exists |
| **Gordon's Reloading Tool** | `grt` | `path` to the `.grtload` — the original's own file, which our core already reads (`loadfile.cpp`) | either; we take the title and the charge from it on request, never on open |
| **QuickLoad** | `quickload` | `path` to the saved `.dat` (copied into the entry) plus the numbers read from it (`pattyp`, `bultyp`, `pulver`, `buldia`, `bulgew`, `bullen`, `hullen`, `patlan`, `volful`, `mulbc1`, `laflen`, `powwht`) | QuickLOAD (`Open in QuickLoad` / Tools ▸ Open ▸ QuickLoad) when the file is present |
| **typed by hand** | `manual` | the numbers only: propellant, charge, bullet mass, title | n/a |
| **unknown / other** | `other` | whatever the user types, plus `note` | n/a |

The picker behind the `Load` button is driven by `loads.roots` in `config.json` (§9.3): it walks the configured directories to
`loads.maxDepth`, lists the files whose extension is in `loads.extensions`, and reads a title, propellant and charge from each
on request — never on start, because a folder of four hundred loads should not cost four hundred file reads to open a window.
An entry that points at a file outside every root is still valid; it simply is not offered when the next target is created.

Three rules make that safe, and they are the whole of §5.4:

1. **The pointer is never resolved to draw the page.** Title, charge and bullet mass are copied into the document when the
   pointer is created, so a page renders identically whether or not the file it names still exists. Re-reading is an explicit
   `Refresh from file…` action, offered only when the path exists and only for the two sources we can parse.
2. **Nothing is ever written back.** The logbook does not edit a `.csrload`, `.grtload` or QuickLOAD `.dat`, does not add elements to one, and
   does not care whether the load was later changed. `note` can say `"load since revised, shot as 42.5 gr"` — a sentence, not
   a synchronisation protocol.
3. **The relationship is many-to-many and entirely optional.** One load, thirty pages, three seasons; one page, no load at all.
   Nothing in `logbook.json` is required to exist for the document to be valid.

That is also why each target stores its own `caliber` and `bulletDiameter_mm` rather than reading them out of the load: the
bullet diameter drives the millimetre geometry (§8.1) and the ring drawn on each hole, and it must be right even when the load
is gone, foreign, or was never recorded. Nothing on a target is derived from the pointer at render time.

---

### 6. Making an entry and its shot places

Per **day** there is a step bar; per **shot place** and **target** the order of §1.1 is repeated, and enforced:
the scale needs the photo, millimetres need the scale, MOA needs the distance, a hole needs an aim to hang off.

```mermaid
stateDiagram-v2
    direction LR
    [*] --> Day
    Day --> Datasets: date, location, shooter, conditions
    Datasets --> Place: import chronograph (optional)
    Place --> Photo: gun, distance, calibre, load
    Photo --> Reference: photo copied to source_artefacts/
    Reference --> Aim: preset length, point A, point B
    Aim --> MoreTargets: one click = Target 1's POA
    MoreTargets --> MoreTargets: Add target
    MoreTargets --> Shots: done aiming
    Shots --> Shots: one click per hole, numbered within its target
    Shots --> Map: holes marked
    Map --> Card: this target's dataset + first shot
    Card --> Compose: three blocks of numbers
    Compose --> Output: drag and resize the panel, add labels
    Output --> [*]: output_artefacts/ + report
    Reference --> Reference: redo (wrong length)
    Shots --> Shots: drag, Del, Ignored
    Compose --> Shots: more holes found
```

| # | Step | The user does | What is kept | Needs before it |
|---|---|---|---|---|
| 1 | `New entry` | date, location, shooter, conditions | `Entry` header | — |
| 2 | `Import chronograph…` | picks the `.xlsx` / `.csv` / `.fit` (or types the speeds) | `datasets[]{shots, summary}`, the file in `chrono/` | — (optional) |
| 3 | `Add shot place` | target distance, then `Upload photo…` — the paper, nothing else | `shotPlaces[]{distance_m, photo}` | — |
| 4 | `Set reference` | picks the length (`20 mm` default, `1 in`, custom), clicks **A**, then **B** | `reference{preset,from,to,length_mm}`, `pxPerMm` | a photo |
| 5 | `Add target` | names it, picks its **gun, calibre, bullet and load**, clicks its point of aim; `Add target` again for the next bull | `targets[]{label, gun, caliber, bulletDiameter, load, aim}` | the scale |
| 6 | `Mark impact` | one click per hole, in firing order, **into the selected target**; the button carries a running count | `targets[].impacts[]{n,x_mm,y_mm}` | scale + a target |
| 7 | `Map…` | picks the selected target's dataset and first shot (continues where the previous target stopped) | `target.dataset`, `target.firstShot` | a dataset |
| 8 | `Results` | after the last hole of a target: reads or types its summary — avg, SD, spread, KE, PF — next to ES / W/H / MR / ATZ | the three blocks (§6.8) | holes or shots |
| 9 | `Compose` | drags and scales the panel, adds labels, chooses card or bare | `panel`, `labels`, `panelStyle` | holes + distance |
| 10 | `Save` | `Save overlay` / `Copy overlay` / report | `output_artefacts/…png`, `outputs[]` | holes + distance |

The step bar in the tab is these ten steps, dimmed until reachable — the same linearity as the reference flow, minus the ban
on going back.

#### 6.1 Step 1 — The entry

`Logbook` tab → `New entry`: **date** (today), **location** (free text — it becomes the folder, §4.1), **shooter** (default
from the config's `shooter`, so it is typed once in a lifetime; GPS behind a checkbox, default **off**), conditions
(temperature, pressure, humidity, wind, wind direction, target elevation — all optional). Nothing else: **the gun is not a
property of the day.** A day at one range with a .22 for practice and a .300 PRC for the load is one entry and two shot
places, each naming its own rifle.

Changing the location or the date renames the folder. That is the only destructive-looking operation in the tab, and it
asks first: *"Bisley Range → Bisley 100 m bank: rename the folder 09122026_Bisley_Range_G_Smit?"*. The location and the
shooter are written **exactly as typed** and the folder takes them verbatim, case included — the fields offer the names already
used as a convenience, but never normalise, merge or lower-case what they write back.

The **shooter** is what separates two entries for the same day and range (§4). It defaults from the config's `shooter`,
and a second entry on the same date and location is simply another directory — nothing is merged, nothing is renumbered, and
neither entry knows the other exists.

#### 6.2 Step 2 — Import the chronograph session

The import accepts `*.fit *.csv *.xlsx` (and Labradar or MagnetoSpeed `.csv`), sniffs the format rather than trusting the
extension (§2.1), and returns a **session**, not a velocity list — which is the one place the Go app goes beyond what
ChamberSim reads today:

```cpp
// chronograph.h today
struct ChronographSeries { QString name; std::vector<double> velocities_ms; };

// new: everything the format has, unit-normalised, with the device's own summary untouched
struct ChronographSession
{
    QString name;                         // "Rifle session started at 09:41"
    std::vector<ChronographShot> shots;   // n, time, velocity, Δavg, energy, power factor, bore, note
    ChronographSummary summary;           // average, SD, spread, avg KE, avg PF, weight, note, date
    QString sdConvention;                 // "population" for Garmin (§8.3)
};
```

The unit comes from the header (`SPEED (MPS)` vs `Speed (FPS)`), `KE` is normalised to joules, `Power Factor` is kept as
reported. `readGarminCsv`'s KE and time columns, unread today (`chronograph.cpp:388-389` reads only field 1), are read now;
Labradar and MagnetoSpeed fill what they have. The file is copied into `chrono/` so the numbers in the JSON always have
their source beside them.

Typing the speeds by hand stays a first-class path (`Edit shot`): a shoot without a chronograph is still a shoot, and a
printed readout is still data. Summary values may then be typed too, marked `"sdConvention": "manual"`.

#### 6.3 Step 3 — The shot place: a distance and a photograph

The reference set's profile bundles gun, calibre and **zero distance** ([`IMG_0516.PNG`](../diagrams/b-x/IMG_0516.PNG),
[`IMG_0518.PNG`](../diagrams/b-x/IMG_0518.PNG)) into a preset, and auto-sets the calibre from it — a fine shortcut when one rifle
shoots one sheet. Ours splits the two, because the sheet does not know what shot it:

```
Target distance [100.0] m      Photo [ Upload photo… ]      ← a file from disk; there is no camera on a laptop
```

That is the whole page. `Upload photo…` copies the file into `source_artefacts/` under the page's uuid and records the original
name. Several photos at once create several pages, and the distance is then asked once for the batch and adjusted per page.

**HEIC is accepted, but the working image is not HEIC.** Go cannot decode HEIC without cgo, and we agreed no cgo, so the
importer keeps the uploaded original byte for byte (`photoSource`, e.g. `source_artefacts/<uuid>.heic`) and writes a JPEG
working copy beside it (`photo`), using the platform's own converter — `sips` on macOS, `heif-convert` when libheif is
installed, `magick` otherwise. If none of the three exists the import says so and asks for a JPEG rather than failing
silently. What the app draws, marks and exports is always the JPEG; the HEIC is the evidence, kept exactly as the phone wrote
it. That matters because a phone photographs in HEIC by default, and a 2.5 MB HEIC beside a 294 KB JPEG is the normal case in
`source_artefacts/`.

The **target distance** is a property of the page, and the page is the only place a distance is entered. Every angle on it —
group MOA, offsets, ATZ — uses that one number, and the photo is the sheet that was at that distance. There is no second
distance to disagree with (the 100 m/200 m mix in the reference screenshots is just two sample sheets, not a rule).

**What was fired belongs to the target** (§6.5): the gun, the calibre, the bullet diameter and the load. A page might hold one
target and look exactly like the reference flow, or five targets with three calibres between them. The **gun profile preset**
still exists, and it fills the *target* form rather than the page: gun, calibre, bullet, load — the four things that travel
together. The preset list lives in `config.json` (§9.3); a shared profile store is a later, separate question.

#### 6.4 Step 4 — The reference: a length, then two points on it

This is the step the screenshots corrected. Their order is **choose the length, then place both ends** ([`IMG_0524.PNG`](../diagrams/b-x/IMG_0524.PNG) →
[`IMG_0525.PNG`](../diagrams/b-x/IMG_0525.PNG)), not the reverse: *"Place the crosshair on one end of a 2.0cm segment on your paper target (grid line, factory
square, etc.), then tap Next"* … *"Move the crosshair to the other end so the green line spans exactly 2.0cm. That distance
sets scale for all measurements."*

1. `Set reference` puts the view in marking mode and shows the current length as a **preset picker**, both in the toolbar and
   in the instruction strip: `20 mm` (default, this session's two pen marks in cells `5R`/`4R`), `1 in (grid square)`,
   `10 mm`, `25 mm`, `Custom…`. The choice is remembered as `referenceLength_mm` in `config.json`.
2. The first click drops **A**; the second drops **B**. A line joins them, the two ends carry the same round handles their
   app draws, and a live readout says the pixel length (`438 px`) and the millimetres it implies (`65.2 mm`). `Clear` removes
   both points and starts over — exactly the two buttons they offer.
3. `pxPerMm = |B − A| / length_mm`. The frame turns by the angle of `AB`, so `+y` is the top edge of the sheet rather than
   the camera's top edge; the manual is explicit that the two ends must be the same pair of real marks, since a diagonal
   between grid corners is longer than the square.
4. Two checks are shown back and catch a typo immediately: `6.7134 px/mm`, and the **field of view** the photo covers
   (`152 mm × 102 mm` for a phone shot of an A4 sheet). A sheet claiming to be 3 m wide means the length was mistyped.
5. `Rotate 90°` turns the view in steps, and `rotation_deg` records it. Their app rewrites the photo instead (`Edit Photo`,
   [`IMG_0535.PNG`](../diagrams/b-x/IMG_0535.PNG)); ours keeps the pixels and rotates the marks, so the original stays untouched in `source_artefacts/`.

The two points are stored with the shot place, not just their result, because they are the *derivation* of `pxPerMm`:
reopening a day lets the user check or redo the scale instead of staring at an unarguable number — the same re-entry their
`1.0" Reference Measurement` button offers at the target step. Re-scaling later is deterministic: impacts are millimetres from
the aim point, so they scale by `newPxPerMm / oldPxPerMm` and rotate by the change in `rotation_deg` — the marks stay on the
same pixels, the millimetres they mean change with the scale.

#### 6.5 Step 5 — The targets on the page, and their points of aim

`Add target` creates **Target 1** and asks what it is: **gun**, **calibre**, **bullet diameter**, an optional **load pointer**
(§5.4), and then its **point of aim** — one click on the bull, or wherever the sights were held. A crosshair with fine lines is
drawn and becomes the origin of that target's millimetre frame: `+x` right, `+y` up. Everything inside the target is stored
relative to it, so moving the crosshair re-references that target's geometry without re-marking a hole.

```
Target 1      Gun [ Bergara B14 HMR v ]   Caliber [ 300 PRC v ]   Bullet [ 7.82 ] mm
              Load [ 300 PRC · N555 42.5 gr  v ]  [ none ]   ← optional, any source (§5.4)
              Point of aim  [ click the bull ]
```

Because the bullet diameter is the target's, the ring drawn on each hole is that target's diameter — so a .223 group and a .300
PRC group on the same sheet are drawn at their true sizes, and the ring keeps working as the scale check of step 4.

`Add target` again (the reference set's `Add additional POA`, [`IMG_0527.PNG`](../diagrams/b-x/IMG_0527.PNG)) creates **Target 2** with its own aim, and the list in the tab shows
`Target 1`, `Target 2`, … with a count of holes each. Selecting one makes it the receiver of `Mark impact`. Each target gets
its own group statistics, its own card and its own card position; the page keeps one dataset mapping for all of them (§5.2).

A page with one target is the ordinary case and costs nothing: `targets` has one element.

Targets are named, and the names are the user's: `Top left`, `POA #2`, `Sighter`, `Group A`. The default is `Target n`; the
label appears in the list, on the card beside the group (`POA #1` in the reference output) and in the report table.

#### 6.6 Step 6 — The holes, in firing order

`Mark impact` puts the view in marking mode **for the selected target**. Numbering restarts at 1 in each target, because each
target is one string of shots and one chronograph record: its holes are in the order they were fired, and that order is its
dataset's.

- the cursor carries a **ring of the bullet's true diameter** (`bulletDiameter_mm × pxPerMm`) with the four registration
  ticks the reference app draws — the size the hole should be, which is also the free check on step 4: if the rings are
  twice the holes, the scale is wrong;
- each click centres a ring on a hole and it becomes that target's next number — **1, 2, 3 …** — drawn in the middle; once
  step 7 is done, the speed and time of its shot appear beside it;
- the millimetres are measured from **this target's aim**, so the same picture holds three groups, each reported against its
  own centre of aim — which is the whole reason for having more than one target;
- a hole marked into the wrong target is moved, not retyped: the table's `target` cell is a picker, and moving a hole moves
  its millimetres with it (they are recomputed against the new aim);
- the button says what they say — `(3) Mark impact` — and `Undo` pops the last one ([`IMG_0529.PNG`](../diagrams/b-x/IMG_0529.PNG) … [`IMG_0531.PNG`](../diagrams/b-x/IMG_0531.PNG));
- a magnifier lens follows the cursor so the click lands on the centre of the hole (a second canvas, drawn at 4× from the
  same pixels);
- `Esc` or a right-click ends the mode; rings stay draggable, `Del` removes one, `Ignored` takes a flyer out of the
  statistics while keeping it on the picture, `remark` attaches a note per hole.

Numbering is the marking order, so the shot table (`#`, target, time, velocity, x, y, ignored, remark) is where a mistake is
fixed:
drag a row or type a number and the pairing follows. Geometry and numbering are independent — a wrong number changes which
speed prints next to which hole, not where the hole is. Zoom with the wheel, pan with the middle button or space-drag,
`Fit` and `100 %` — as in any image viewer. `Detect holes` (M4, §8.5) offers candidates accepted one at
a time and numbered as accepted, and never writes one alone.

#### 6.7 Step 7 — Map each target to its chronograph data

```
Target      [ Target 1 · Top left v ]   (5 holes)
Dataset     [ Rifle session started at 09:41 v ]   (5 shots, 10:01:52–10:03:35, av 805.3 m/s, SD 6.6)
First shot  [ 1 ]   → hole 1 = shot 1 … hole 5 = shot 5
[ ] this target has no chronograph data — I will type the speed per hole
```

`dataset` + `firstShot` is the whole mechanism (§5.2), and it is **per target**, so a page of five targets can be five
sessions, five slices of one (`1, 6, 11, 16, 21`), or a mixture. A target may map some shots and type others (a chrono miss,
a hole on another sheet); its card counts what it has and the overlay prints `—` where a speed is missing.

`Add target` prefills the mapping by continuing the previous target's session where it stopped, and prefills `""` when the
previous target was manual — so five strings of five shots are mapped without five dialogs, and the case that needs thinking
is the only one that asks.

#### 6.8 Step 8 — The results, which are the point of the whole thing

The reference `Results` screen ([`IMG_0532.PNG`](../diagrams/b-x/IMG_0532.PNG)) is a flat card of eight lines and one count. Ours keeps that shape — same
order, same wording where it is standard — and puts a second and third block beside it:

| Block | Content | Source |
|---|---|---|
| **Group** (one card per target) | `Impacts (n)`, `Group Size` in mm and the chosen angle, `Mean Radius`, `Overall Width`, `Overall Height`, `ATZ (unit) U/R`, `Elevation Offset`, `Windage Offset`, `Distance` — and, ours: CEP, σx/σy, POI, MIL; then the page's pooled group over all its targets, and the day's over its pages | `groupmath` (§8) |
| **Chronograph, as reported** | average, SD, spread, avg KE, avg power factor, projectile weight, session note, session date | the file's own summary, verbatim (`ChronoSummary`), with its SD convention |
| **Chronograph, ours** | count, mean, sample SD, spread, avg KE, avg PF, elevation-on-velocity slope | computed from the shots this target uses, by `groupmath` — the same sample SD (n−1) ChamberSim reports (§8.3) |

When the two SDs disagree — they will: Garmin says `6.6`, ours says `7.40` for the same five shots, because it reports
population σ (§8.3) — both are shown, labelled `SD (n)` and `SD (n−1)`, and `statisticsConvention` decides which
one leads in the overlay and the report. Nothing is silently reconciled.

**The summary is entered after the last shot of a target**, which is the order a chronograph works in: shoot, then read the
display. `Add manual value` (average, SD, max spread, avg KE, group size) therefore does double duty — it fills a target
whose chrono printout is lost, and it overrides a single figure the file got wrong — and anything typed is marked `manual`
everywhere it appears, report included. With a dataset mapped, the block is prefilled from the file's own summary and stays
editable.

`Guest Mode` ([`IMG_0517.PNG`](../diagrams/b-x/IMG_0517.PNG)) becomes `ShotPlace.Guest`: the page is kept and printed, and left out of the day's pooled
averages.

---

### 7. The composition — the picture that goes with the record

The output is a composition: the photo, the marks, and the card that explains them. The reference set's overlay screen
([`IMG_0533.PNG`](../diagrams/b-x/IMG_0533.PNG), [`IMG_0534.PNG`](../diagrams/b-x/IMG_0534.PNG)) does exactly that — the panel is
dragged and resized by hand — and its save produces
[`composed-export-1797187581402.JPG`](../diagrams/b-x/composed-export-1797187581402.JPG), the sheet cropped to a square with the
card clipped at the edge. We keep the composition and fix the clipping (§7.4).

#### 7.1 What the composition contains

`diagrams/postBallistic-x_100_1.JPG` and the reference screens, read at magnification, define the *idea* of the composition —
not its artwork. Left column: what has to be on the picture. Right column: how we draw it.

| Element | In the reference composition | Ours |
|---|---|---|
| photo | the sheet, square to the frame; `Edit Photo` can crop and rotate it ([`IMG_0535.PNG`](../diagrams/b-x/IMG_0535.PNG)) | same, but the original is never rewritten: crop and rotation are stored, applied at render time |
| point of aim | **blue thin crosshair** with ticks, in the bull | **kept** — same colour, plus the target's label beside it when the page has more than one |
| each impact | **green ring at bullet diameter** + four registration ticks outside, **shot number centred** | **kept**, and the ring is drawn from `bulletDiameter_mm × pxPerMm`, so it is a scale check as well |
| number | marked order, in a coloured disc | **kept**, but colour carries **velocity deviation** (§7.5) as well as the index |
| group | **red circle** through the extreme impacts | **kept** as the ES circle, with an optional 1 σ ellipse |
| point of impact | **solid red dot** at the centroid | **kept**, plus a thin arrow to the aim point when the offset is drawn |
| card | translucent card, a line of identification, the group figures in a fixed order, **draggable and resizable** | **same shape and same behaviour**, one card **per target** (so a three-target page has three), our header and footer, and three more lines: **speed + time per shot**, **chrono block**, **load block** |
| labels | free text placed on the photo | free text anywhere, with position, size and colour |
| footer | — | scale bar (`20 mm`), app name and version, entry date and shooter |
| export | flattened JPEG, cropped square, card clipped at the edge | PNG by default, the photo's own aspect (square on request), nothing clipped: a card that would fall outside is pulled back in |
| CSV | toolkit export | `output_artefacts/…_shots.csv` (M4) with `#`, time, velocity, Δavg, KE, PF, x, y |

What we *add* is the reason to do this at all: the speed and the time of each hole, the session's own statistics next to the
group, and the load that produced them.

#### 7.2 The shape of it

```
+---------------------- 100 m . 300 PRC . N555 42.5 gr ----------------------+
|                                                                            |
|  (1) 802.5 m/s  10:01:52             Sheet 1 . Bisley Range . 9 Dec 2026   |
|  (2) 803.8 m/s  10:02:15             Shooter G. Smit                       |
|  (3) 805.3 m/s  10:02:41                                                   |
|  (4) 806.3 m/s  10:03:09             Group  27.97 mm (0.962 MOA)           |
|  (5) 808.4 m/s  10:03:35             W / H  23.69 / 14.87 mm               |
|                                      ATZ (MOA)   U 0.44   R 1.04           |
|  o point of aim    * POI                    (INCH) U 0.51   R 1.19         |
|  ( ) ES circle   [====] 20 mm        MR     8.48 mm (0.291 MOA)            |
|                                      av 805.3 . SD 6.6 (n) . 5.9 m/s       |
|                                      KE 3088 J . PF 388.4                  |
|                                      ChamberSim Reloaded 0.21              |
+----------------------------------------------------------------------------+
```

#### 7.3 The renderer

Two renderers, one rule: **the export is drawn in Go, the interaction is drawn in the browser.** The browser canvas is what the
user drags; the PNG in `output_artefacts/` is produced by the server, so a saved overlay never depends on a screen, a zoom
level or a device pixel ratio.

**new** `internal/render` — pure Go, `CGO_ENABLED=0`, drawing on an `image.RGBA`:

```go
package render

// What the composition shows. Defaults on; the settings file turns things off (§9.3).
type Options struct {
    Numbers    bool `json:"numbers"`    // the shot number in each ring
    Speeds     bool `json:"speeds"`     // speed + time beside each hole
    Ellipse    bool `json:"ellipse"`    // 1 sigma ellipse as well as the ES circle
    Card       bool `json:"panel"`
    Chrono     bool `json:"chronoBlock"`
    Caption    bool `json:"caption"`    // distance, calibre, load, shooter, date
    Footer     bool `json:"footer"`     // scale bar, app version
    Square     bool `json:"square"`     // the reference export crops to a square; ours does not, by default
}

// One target's numbers, computed before drawing: its own group, its own session statistics.
type Result struct {
    Group   groupmath.Statistics
    Session groupmath.Session // zero when this target has no speeds
}

type Renderer struct {
    Opts  Options
    Units units.Set
    Angle units.Angle // MOA | MIL
    ATZ   units.ATZ   // MOA | MIL | IN | CM
}

// One image per target: the page's photo with this target's marks, ES circle, POI dot and card.
// A page of five targets is five calls and five files in output_artefacts/.
func (r *Renderer) Target(photo image.Image, p model.ShotPlace, t model.Target,
                          e model.Entry, res Result) (image.Image, error)

// The preview the browser shows under the marks: every target, every card, each at its own placement.
func (r *Renderer) Page(photo image.Image, p model.ShotPlace, e model.Entry,
                        results []Result) (image.Image, error)
```

Drawing is plain `image/draw` for the photo, rings and lines, and `github.com/fogleman/gg` for anti-aliased circles, ticks,
text and the card — a pure-Go 2D library, so nothing in the build needs a C toolchain. Fonts are embedded with `embed`
(`golang.org/x/image/font/opentype` + two `.ttf`s), because a binary that renders differently depending on what the host has
installed is not reproducible.

The interactive path is the browser: the page image plus an overlay `<canvas>` that draws the same geometry from the same JSON
(§9.2), with pointer events for click, drag and pinch. The export path is `Renderer.Target(...)`. Both read `Target.Aim`,
`Place.PxPerMm` and the impact list, so the two can only disagree if the *geometry* disagrees — and that is one test
(§11) that renders the same target twice and compares the ring positions in pixels.

`Save overlay` renders the **selected** target alone, writes
`output_artefacts/<distance>_t<n>_<calibre>_<propellant><charge>_overlay.png`, and appends the relative path to
`Target.Outputs`. `Export all targets` walks the page and writes one file per target.

That is the thing a single-target flow cannot express: **one page of paper, five targets, five output images**, each with its
own marks and its own card, each named for the target that produced it.

#### 7.4 Composing it: the card, the labels, the frame

The `Overlay` step is a mode on the same view, not a separate screen:

| Action | Widget | Stored as |
|---|---|---|
| select the target whose card you are moving | click it in `targetList`, or click its aim on the photo | `selected target` |
| drag the card | mouse drag inside `placeView` while the target's `panelStyle` is `card` | that target's `panel.x`, `panel.y` (fractions) |
| resize the card | corner grip, or `Ctrl` + wheel | that target's `panel.scale` |
| switch card / bare | `panelStyleBox` = `Card` / `Overlay` | that target's `panelStyle` |
| hide one card | `Show card` toggle on the target | `OverlayOptions::panel` is page-wide; the per-target switch is the target's own |
| add a label | `Add label`, then type; drag to place; wheel to size | `labels[]` |
| which numbers show | the options menu: ticks for numbers, speeds, ellipse, chrono block, caption, footer | `overlay` in `config.json` |
| export one or all | `Save overlay` (selected target) / `Export all targets` (one file each) | `Target.Outputs` |
| crop / rotate | `Crop…`, `Rotate 90°` | `crop`, `rotation_deg` |
| square export | `Square` checkbox in the save dialog | `OverlayOptions::square` |

Two decisions follow, and both are ours:

- **The card is content, not chrome.** Because the user places it, the stored geometry *is* the artwork, and the export is
  reproducible from the document alone with no rendering step to redo.
- **Nothing is clipped.** The reference export cuts the card at the frame edge. Ours pulls it back inside and says so in the
  status bar, because a panel with half a number is a worse artefact than a panel in an unexpected place.

#### 7.5 Colour, which no group-measuring app can do

Velocity is shown in the user's unit and coloured by deviation from the mean of **that target's** shots:
`Δ = (v_i − v̄) / σ_v`, clamped to ±2, through a five-step ramp (deep blue, blue, neutral, orange, red). Slow shots blue,
fast shots red. On the session's own photo that reads immediately: shot 5 is the fastest, prints highest, and the string
runs up-and-right with velocity — the thing a bare group size cannot say.

Ignored holes are drawn hollow and grey, still numbered, and not counted. A hole without a speed prints `#4 —`. An ignored
**target** keeps its marks and its card but drops out of the page's pooled group; its own card says `(excluded)`.

---

### 8. The statistics

All in millimetres **in a target's frame** (x right, y up), its point of aim at the origin. One target is one group: a page
with three targets has three of everything below, each from its own holes and its own aim. The page's pooled group is the same
formulas over every hole on the page — but only when the page asks for it, because pooling three groups aimed at three
different points is a different question from measuring one. The day pools its pages the same way, and never pools a `guest`
page or an ignored target.

Because `Impact::x_mm` is stored against its own target's aim, the per-target numbers need no correction: a hole in target 2
already reads as its offset from target 2's centre. Only pooling needs a common origin, which `groupmath` gets by
translating each target's holes by its aim before measuring — stated once, in one function, so the two answers can never
disagree.

#### 8.1 The group

```
centroid        x̄ = Σx/n ,  ȳ = Σy/n                     (ignored shots excluded)
offset (POI)    Δx = x̄ ,  Δy = ȳ                          signed; +x = right, +y = high
group size ES   max over pairs i<j of hypot(x_i − x_j, y_i − y_j)      centre to centre
                -- the longest pair of centres, NOT the bounding-box diagonal (§1.3 #5)
group basis     config groupBasis = centre (default) | edge
                a caliper on paper gives edge-to-edge:  ES_centre = ES_edge − d ,  d = bulletDiameter_mm
width / height  max x − min x ,  max y − min y
mean radius     MR = Σ hypot(x_i − x̄, y_i − ȳ) / n
sigma           σx = √( Σ(x_i − x̄)² / (n−1) ) ,  σy likewise       sample, like the measurements tab
radial sigma    σr = √(σx² + σy²)
CEP (50 %)      σ = (σx + σy)/2  ->  CEP = 0.5887 · (σx + σy)     Rayleigh model; == σ·√(2 ln 2)
angle (MOA)     moa = atan(offset_mm / distance_mm) · 3437.75      (1 MOA = 29.0888 mm at 100 m)
angle (MIL)     mil = offset_mm / distance_mm · 1000               (1 mil = 1 mm at 1 m)
ATZ             the correction to dial = −(POI offset), magnitude + direction word:
                a POI 12.9 mm low is "Up 0.44 MOA";  30.2 mm left is "Right 1.04 MOA"
ATZ clicks      clicks = round(|offset| / (clickMoa · 0.290888 · distance_m))   default 0.25 MOA per click
group MOA       atan(ES / distance) · 3437.75
```

#### 8.2 The session we have, checked

Two marked sheets, the reference figures, our formulas:

| Quantity | Their value | Our formula | Result |
|---|---|---|---|
| group, 100 m | `2.797 cm` | longest pair of centres = `sqrt(23.69² + 14.87²)` | `27.97 mm` ✔ (here the extreme pair happens to be the box diagonal) |
| group in angle | `0.962 MOA` | `27.97 / 29.0888` | `0.9616` ✔ |
| mean radius | `0.848 cm (0.291 MOA)` | `8.48 / 29.0888` | `0.2915` ✔ |
| elevation offset | `−1.29` cm | `ȳ` | `−12.9 mm`, 1.29 cm low ✔ |
| windage offset | `−3.02` cm | `x̄` | `−30.2 mm`, 3.02 cm left ✔ |
| ATZ (inch) | `U 0.51 R 1.19` | `12.9/25.4`, `30.2/25.4` | `0.508 in`, `1.189 in` ✔ |
| ATZ (MOA) | — | `12.9/29.0888`, `30.2/29.0888` | `U 0.44`, `R 1.04` |
| POI dot | the solid red dot | centroid `(x̄, ȳ)` | the dot sits between holes 3, 4 and 5 — the centroid ✔ |
| group, 200 m [`IMG_0532.PNG`](../diagrams/b-x/IMG_0532.PNG) | `3.421 cm (1.176 MOA)` | `34.21 / 29.0888` | `1.176` ✔ |
| W / H, 200 m | `2.687 / 3.326 cm` | the box, not the group | `sqrt(26.87² + 33.26²) = 42.76 mm` — **≠ 34.21** |
| ATZ, 200 m | `U 0.46 R 2.83` in | `11.6/25.4`, `71.9/25.4` | `0.457 in`, `2.83 in` ✔ (POI was `(−71.9, −11.6)` mm) |

The 200 m row is the decisive one for the group definition: `34.21 < 42.76`, so **ES is the longest pair of centres**, not
the box diagonal. (The reference card also prints `Distance 100m` for a sheet hand-written `200m`, because its distance comes
from a profile — a behaviour we do not copy: our page states its own distance and there is no second one to disagree with.)

That is M2's geometry acceptance test: a photo with known millimetres must give the reference numbers back.

#### 8.3 The session's own numbers, and the SD trap

| The device's line | Formula | Check: 2632.9, 2637.3, 2642.1, 2645.2, 2652.2 fps, 147.0 gr |
|---|---|---|
| `AVERAGE SPEED 2641.9` | `Σv/n` | `2641.94` ✔ |
| `STD DEV 6.6` | **population** `√(Σ(v−v̄)²/n)` | `6.62` ✔ — a sample SD says `7.40` (n−1) |
| `SPREAD 19.3` | `max v − min v` | `19.3` ✔ |
| `KE (FT-LB) 2262.3` | `m_gr · v_fps² / 450436` | `2262.3` ✔ (`450240` would give `2263.3`: the device uses `2·g·7000`, `g = 32.174`) |
| `Power Factor 387.0` | `m_gr · v_fps / 1000` | `387.0` ✔ |
| `AVERAGE POWER FACTOR 388.4` | mean of the above | `388.4` ✔ |
| `AVG KINETIC ENERGY 2277.9` | mean of the per-shot KE | `2277.9` ✔ |
| `Δ AVG −9.1` | `v_i − v̄` | `−9.04` ✔ |

In SI, which is what the document stores: `E = ½ m v²` with `m = 0.147/1000 kg` gives `3067 … 3112 J` (mean `3088 J`);
the speeds are `802.5 … 808.4 m/s`, mean `805.3 m/s`, spread `5.9 m/s`, and the two SDs `2.02 m/s` (n) and `2.26 m/s`
(n−1). `100m.xlsx` keeps fps and ft·lb: the importer is where the conversion lives, and nowhere else.

**Devices disagree about what "SD" means**, and the files prove it — which is why `Summary.SDConvention` is a field and not a
constant:

| Device | Declares | Verified against |
|---|---|---|
| Garmin Xero | **population** σ (n) | `STD DEV 6.6` for five shots whose sample SD is `7.40` (§8.3 above); the FIT carries `5264` mm/s = `17.27` fps where the CSV says `17.3` |
| MagnetoSpeed | **sample** SD (n−1) | series 14 declares `10.7`; sample `10.7`, population `9.8`. Series 11 declares `167`; sample `168.0`, population `150.2` |
| Labradar | unknown — recorded as read | no file yet; the report's SD is stored with `sdConvention: "device"` until a file shows which |

Three consequences:

1. The importer keeps the device's `summary` **and** the per-shot columns; it normalises units but never recomputes what
   the device already computed.
2. The sample SD (n−1) is the right estimator for a sample of shots, and is what both implementations use internally
   (`csr::statistics()` in C++, `groupmath` in Go). The logbook prints both, labelled, and `statisticsConvention` says which
   leads.
3. `E` from the device is kept when present (a measurement with a known formula), and computed from
   `projectileMass_gr` when absent.

#### 8.4 One extra line: elevation on velocity

```
slope  b = Σ(v_i − v̄)(y_i − ȳ) / Σ(v_i − v̄)²        [mm per m/s]
r²     = 1 − Σ(y_i − ŷ_i)² / Σ(y_i − ȳ)²
```

A steep positive slope means the group strings vertically with velocity — the classic sign that the load sits on a velocity
node (see `OBT` in [Ballistics_math.md](../Ballistics_math.md) §8) and that the next ladder step should be chosen by node, not
by charge. Printed when `r² > 0.3` and `n ≥ 5`.

#### 8.5 Automatic hole detection (M4)

No OpenCV and no ML: plain image arithmetic, explainable in the manual and testable against a generated sheet:

1. Downscale to ≤ 2000 px for the search, keep full resolution for the centroid.
2. Estimate the paper colour from the border band (median) and its noise `σ_paper`.
3. Binary mask by target kind (`ShotPlace.Kind`, guessed from the border, editable):
   `paper`/`grid` → holes `gray < paper − 4·σ_paper` (the open/close swallows grid lines);
   `shootNsee` → splash `value > field + 3σ` and `saturation < 0.5·field`;
   `steel` → not attempted: chipped paint has no reliable shape, and the manual says so.
4. Open + close with a kernel ≈ 0.3 × bullet diameter in px.
5. Connected components (two-pass union-find): area, perimeter, circularity `4πA/P²`, intensity-weighted centroid.
6. Keep `0.35·A_bullet ≤ A ≤ 2.5·A_bullet`, `circularity ≥ 0.55`, outside the aim point's and the reference points'
   neighbourhood.
7. Offer **candidates**, accepted one at a time or all at once, numbered as accepted. Detection never writes a hole alone.

---

### 9. The interface

#### 9.1 Where

One window, in the browser, served by the binary on `127.0.0.1` (a random free port, printed and opened on start). No tab
strip from another application, no toolkit to install, and the same page on all three platforms — which is exactly what makes
the standalone build cheap (§14). ChamberSim is a separate program by a separate author, so there is no tab to embed and no
`QWebEngineView` to add: if the two are used together, they are two windows, or a launcher that starts both.

```
┌─ Logbook ──────────────────────────────────────────────────────────────────>
│ [Entry: 09.12.2026 Bisley Range · G. Smit ▾] [New] [Delete]                │
│ [Import chronograph…] [Add shot place] [Upload photo…] [Set reference]     │
│ [Add target] [Mark impact] [Map…] [Results] [Compose] [Save]               │
│  1 Entry  2 Chrono  3 Place  4 Ref  5 Tgt  6 Shots  7 Map  8 Res  9 Comp   │
├──────────────────────────┬─────────────────────────────────────────────────┤
│ Shot places              │ Target distance [ 100.0 ] m  Photo sheet1.jpg   │
│  100 m · sheet 1 ▣       │                                                 │
│  200 m · sheet 2 ▢       │ Target 1   Gun [ Bergara B14 HMR ▾ ]            │
│                          │            Caliber [ 300 PRC ▾ ] Bullet [7.82]  │
│ Targets                  │            Load [ N555 42.5 · chambersim ▾ ]    │
│  T1 · 300 PRC · 5 holes  │                                                 │
│  T2 · .223 · 3 holes     │        photo + marks + cards (canvas)           │
│                          │                                                 │
│                          │                                                 │
│                          │                                                 │
├──────────────────────────┴─────────────────────────────────────────────────┤
│ #  time     v[m/s] dAvg  x[mm]   y[mm]   tgt  ign remark                   │
│ 1  10:01:52 802.5  -2.8  -18.4   -5.5    T1                                │
│ 2  10:02:15 803.8  -1.4  -42.0   -20.3   T1                                │
│ 3  10:02:41 805.3  0.1   -30.2   -12.9   T1                                │
│ 4  10:03:09 806.3  1.0   -30.2   -10.0   T1   ign                          │
│ 5  10:03:35 808.4  3.1   -34.0   -14.0   T1                                │
├────────────────────────────────────────────────────────────────────────────┤
│                                                                            │
│ Group  ES 27.97 mm (0.962 MOA) · W/H 23.69 / 14.87 · MR 8.48 (0.291 MOA)   │
│ ATZ    U 0.44 MOA / R 1.04 MOA     Chrono av 805.3 · SD 6.6 (n) 2.26 (n-1) │
│        U 0.51 in / R 1.19 in            spread 5.9 · KE 3088 J · PF 388.4  │
└────────────────────────────────────────────────────────────────────────────┘
```

The page is exactly what you specified: **distance and photo, then each target's gun, calibre, load, point of aim, numbered
holes and chronograph data**, and after the last hole, the summary. The entry's fields — date, location, shooter, conditions
— sit in the left-hand properties panel above the page list; the gun, calibre and load sit on the **selected target**, because
the page is only the paper and only the target knows which rifle made these holes.

The action bar follows the reference order (`Set reference` → the aim → `Mark impact` → `Results` → `Compose`), because that is
the order that cannot be got wrong, and `Compose` is that last step: it turns the view into a drag-the-card mode rather than
opening a new screen.

The page holds **targets**, and the target list is where a page with three bulls becomes three measurements: `Target 1`,
`Target 2`, `Target 3`, each with its gun, calibre and count, and the impacts table below naming which target each hole belongs
to.

#### 9.2 The routes, the elements and the IDs

The server is one binary with an embedded `index.html`, a small JS bundle and the canvases; everything is same-origin on
`127.0.0.1`, so there is no CORS and no build step beyond `go build`.

| Route | Method | What it does |
|---|---|---|
| `/` | GET | the page, with the current entry inlined as JSON |
| `/api/entries` | GET | the root index: `[{dir, date, location, shooter, pages, targets}]` |
| `/api/entry/:dir` | GET / PUT | read the document; write it atomically (temp file, `fsync`, rename — §4.1) |
| `/api/entry` | POST | create a new entry directory from `{date, location, shooter}` |
| `/api/photo` | POST | `multipart/form-data`, copied into `source_artefacts/<uuid>.<ext>` |
| `/api/chrono` | POST | the same for `chrono/`, returns the parsed `Dataset` |
| `/api/render/:dir/:place/:target` | GET | the exported PNG for one target (the download button) |
| `/media/:dir/:file` | GET | the stored photo, and the rendered outputs |
| `/report/:dir` | GET | the print view (§10) |
| `/api/shutdown` | POST | closes the process (the window's own close button) |

| Part | Element | Note |
|---|---|---|
| entry selector | `select#entry-selector` | one option per directory, newest first; the label carries date, location and shooter |
| new / delete entry | `button#new-entry`, `button#delete-entry` | creates `ddmmyyyy_<location>_<shooter>/` |
| shooter | `input#shooter` | default from the config file (§9.3) |
| preset | `select#preset`, `button#save-preset` | gun + calibre + bullet + load, saved once and reused on a target |
| actions | `button#import-chrono`, `#add-place`, `#upload-photo`, `#set-reference`, `#add-target`, `#mark-impact`, `#map`, `#results`, `#compose`, `#save` | `title` carries the hover ID |
| page identity | `input#distance`, `button#photo` | what the page *is*: the target distance and the photograph |
| target identity | `select#target-gun`, `#target-caliber`, `input#target-bullet`, `#target-load` | what the *target* is (§5.4) |
| step bar | `nav#steps` (9 steps) | which step is done; a click reopens it |
| reference picker | `select#reference` + `Custom…` | `20 mm` (default), `1 in`, `10 mm`, `25 mm` |
| mapping | `dialog#map` | one target at a time: dataset, `firstShot`, "continue at n", "no chronograph data" |
| page list | `ul#places` | distance + target count; the overlay thumbnail |
| target list | `ul#targets`, `button#add-target` | `T1 · 300 PRC · 5 holes`; selects the receiver of the next clicks; double-click renames |
| impacts | `table#impacts` | the whole page: `#`, target, time, velocity, x, y, ignored, remark — the target cell is a picker |
| statistics | `section#group-stats`, `#chrono-stats`, `#entry-stats` | §6.8 |
| the picture | `canvas#page`, `canvas#marks` | photo under, marks over; pointer modes for reference, aim, holes, compose |
| panel style | `select#panel-style` | `Card` / `Bare` |
| labels | `button#add-label`, `input#label-text` | free text, `Placement`, colour |
| export | `button#save-overlay`, `button#copy-overlay`, `button#export-all` | PNG to `output_artefacts/`, or the clipboard |
| entry properties | `fieldset[data-section="entry"]` | date, location, shooter, GPS, conditions |
| shot place properties | `fieldset[data-section="place"]` | target distance, reference length, rotation, kind |
| target properties | `fieldset[data-section="target"]` | label, gun, calibre, bullet, load, aim, dataset, first shot, ignored, card position |

Field IDs use the scheme [Mapped.md](../Mapped.md) established for ChamberSim (`panel/key`, `propertypanel.cpp:391`), carried over
unchanged so one help document can describe both programs: each input carries `data-field="entry/date"`, `"place/distance"`,
`"target/gun"`, `"impact/3/x"` and so on, and the same string is the `title` of the control, so a hover tooltip and a help
lookup are the same identifier.

| Section | Fields |
|---|---|
| `entry` | `date`, `location`, `shooter`, `latitude`, `longitude`, `temperature`, `airPressure`, `humidity`, `wind`, `windDirection`, `elevation` |
| `place` | `label`, `distance`, `reference`, `referenceLength`, `scale`, `rotation`, `kind` |
| `target` | `label`, `gun`, `caliber`, `bulletDiameter`, `load`, `aim`, `dataset`, `firstShot`, `ignored` |
| `impact` | `x`, `y`, `time`, `velocity`, `target`, `ignored` |
| `dataset` | `summary` |

Every string in the page comes from the Go side as a translation key with a US English default, and the `Accept-Language`
header picks the catalogue — the same split ChamberSim uses with `.ts` files, so a translation is a file, not a rebuild.

#### 9.3 Units and settings

| Value | Quantity | Note |
|---|---|---|
| offsets, group, hole diameter, distance, reference length | length | mm ↔ in, per-field overrides honoured |
| velocities | velocity | m/s ↔ fps |
| energy | energy | J ↔ ft·lb |
| power factor | none | kgr·ft/s is a divisor-defined number, shown as the chrono reports it |
| group / offsets in angle | `angular` = `moa` or `mil` | the user's pick, shown beside the millimetres |
| ATZ | `atzUnit` = `moa`, `mil`, `in` or `cm` | a **separate** pick: this session shows the group in cm and the ATZ in inch |
| SD emphasis | `statisticsConvention` = `sample` or `population` | which SD leads (§8.3) |
| group basis | `groupBasis` = `centre` or `edge` | centre matches the reference figures; `edge` for a caliper on paper |

Settings live in one JSON file, not in the registry and not in a hidden store — a logbook a user can inspect:

```json
{
  "root": ".",
  "shooter": "GLeonard",
  "units": {
    "length": "mm", "velocity": "m/s", "energy": "J",
    "angular": "moa", "atz": "moa",
    "temperature": "C", "pressure": "hPa", "wind": "m/s", "direction": "deg"
  },
  "loads": {
    "roots": ["../ChamberSim-Reloaded/loads"],
    "extensions": [".csrload", ".grtload", ".dat", ".slload"],
    "maxDepth": 4
  },
  "apps": {
    "chambersim": { "home": "../build/debug", "binary": "ChamberSimReloaded.app" },
    "grt": { "home": "../grt_win", "binary": "GordonsReloadingTool.exe" },
    "quickload": { "home": "", "binary": "" }
  },
  "dataSources": {
    "projectiles": "auto", "calibers": "auto", "propellants": "auto",
    "chambersim": "", "grtProjectiles": "", "grtSQLite": ""
  },
  "zoomStep": 1.15,
  "referenceLength_mm": 20,
  "statisticsConvention": "sample",
  "groupBasis": "centre",
  "logLevel": "info",
  "listen": "127.0.0.1:0"
}
```

Every quantity is named by id and every choice is one id, so the file stays readable and the app can offer the list. The
full set, with the factors the app uses (§16 shows it live):

| Quantity | Ids | Base |
|---|---|---|
| length | `mm`, `cm`, `in`, `m` | mm |
| distance | `m`, `yd`, `ft` | m |
| bullet diameter | `mm`, `in` | mm |
| bullet mass, charge | `gr`, `g` | grain |
| cartridge length (COAL, headspace) | `mm`, `in` | mm |
| velocity | `m/s`, `fps`, `km/h`, `mph` | m/s |
| energy | `J`, `ft·lb` | J |
| group and offsets in angle | `moa`, `mil` | computed from mm and distance |
| adjustment to zero | `moa`, `mil`, `in`, `cm` | computed from mm and distance |
| **temperature** | `C`, `F` | °C |
| **air pressure** | `hPa`, `inHg`, `psi`, `bar` | hPa |
| **wind speed** | `m/s`, `fps`, `km/h`, `mph`, `kn` | m/s |
| **wind direction** | `deg`, `compass` | degrees from the firing point |

The environment units are not decoration: the day's temperature, pressure, wind speed and wind direction are stored in SI
(°C, hPa, m/s, degrees) and typed and shown in whatever the user picked, so a shooter who reads the range board in °F and mph
and one who reads it in °C and m/s keep the same file. Group, offsets and ATZ are independent choices — the reference output
itself shows the group in cm and the ATZ in inches.

It is read from `./logbook/config.json` — **inside the logbook root**, next to the binary, the entries and this document, so
the whole record is one folder that can be copied, zipped or moved to another machine with its settings intact.

**`config.json` is a default, not a law.** Each entry's `logbook.json` carries its own `units` block, and any quantity named
there wins for that entry: changing a unit in the Conditions card writes the choice into the entry, so reopening it shows what
it was measured in, and the numbers in the file are in those units. A new entry starts from `config.json`; an old one keeps
what it recorded. The `Units…` dialog edits the default. `--config` and
`--root` override both for a single run, and `root` defaults to the directory the binary was started in. A user who wants the
data elsewhere sets `root` once.

**`loads` is where the loads come from.** The logbook is a separate program and does not know where ChamberSim keeps its work,
so it is told: a list of directories to search, the file extensions to look for, and how deep to walk. The `Load` picker
browses those roots — one row per file, showing the title, the propellant and the charge it can read from it — and writes the
pointer back **relative to the logbook root** whenever the file lives inside or beside it, so the entry stays portable. An
empty list is a valid configuration: the picker then offers only "typed by hand" and "none". The logbook's own `loads/`
library (holding reusable `.slload` definitions) is searched automatically when it exists, and `.dat` (QuickLOAD) and
`.slload` are always accepted as extensions.

**`apps` is where the other programs live: a home/base folder and a binary pointer.** Each program
(`chambersim`, `grt`, `quickload`) is stored as `{"home": "...", "binary": "..."}`; the binary is the
executable, shell script or macOS `.app` bundle and may be stored as a full absolute path outside
`home` (the `Browse…` button keeps the entire chosen path in `binary`, while `home` is the base
folder searched for data files). Older `config.json` files stored a single command string
(`"open ../build/debug/ChamberSimReloaded.app"`, a path, or a folder like `"../grt_win"`).
`Config.Load` migrates those into `home` + `binary` in memory and the next save writes the
two-field form.

| Platform | Example `apps.chambersim` |
|---|---|
| macOS | `{"home": "/Applications", "binary": "ChamberSimReloaded.app"}` |
| Windows | `{"home": "C:\\Program Files\\ChamberSimReloaded", "binary": "ChamberSimReloaded.exe"}` |
| Linux | `{"home": "/usr/local/bin", "binary": "chambersim-reloaded"}` |

QuickLOAD is Windows-only. Its Home folder is normally `C:\Program Files (x86)\QuickLOAD` (older
versions `C:\Program Files\QuickLOAD`), holding `QLOADFW.EXE`, `QLOADFW.INI` and the manual
`ql_eng.pdf`; its shared data on modern Windows is `C:\Users\Public\Documents\QuickLOAD\data`
with `bullets` (`.bul`), `powders` (`.pro`) and `calibers` (`.vol`) subfolders, while older versions
keep the data under the program folder. Saved loads are `.dat` files where QuickLOAD's Save put them
(often the QuickLOAD folder, a `Load data` folder or the Public Documents QuickLOAD folder);
`QLOADFW.INI` records the last load in `labfil` and recent ones in `recent0`–`recent8`. Settings ▸
Programs carries these paths in the QuickLoad **(i)** hint.

The load's path is appended when the action runs. On macOS a `.app` bundle is opened with
`open -a <app> <load>` (falling back to `open -n -a <app> --args <load>`), so an already-running copy
comes to the front; plain executables run directly with the load path. A blank binary looks for the
program's usual name in the home folder; a bare binary with no home is resolved through `PATH`. The
`Open in …` button chooses the program from the load's source/extension (`.csrload` → ChamberSim,
`.grtload` → GRT, `.dat` → QuickLoad). `.slload` files belong to ShootersLog and have no external
program; an empty program field means that program cannot be launched, and the action reports its missing Settings entry.

**`dataSources` chooses and locates the load-data libraries.** `projectiles`, `calibers` and
`propellants` each pick one **active source**: `auto` (readable ChamberSim first, then GRT),
`chambersim`, `grt`, or `none` (manual fields only). Only the active source is read — libraries are
not merged across sources, avoiding duplicate bullets with different naming conventions. The path
fields are optional and browsable: `chambersim` is ChamberSim's `data/` folder (blank: crawl the
ChamberSim base and its ancestors), `grtProjectiles` is GRT's projectiles XML/JSON folder (blank:
crawl the GRT base), and `grtSQLite` is an explicit GRT plain SQLite database file (blank: use GRT
discovery below). `Programs`' Home/base folder is crawled recursively (bounded, skipping `.app`
bundles and dependency folders) for `projectiles`/`bullets`, `calibers`/`calibres` and
`propellants`/`powders` directories holding JSON or XML files, and for GRT database files under
the base; ancestor folders are also checked so a build directory finds a repository `data/` folder.

**`zoomStep`** is the wheel's sensitivity: one notch multiplies the view by this factor (`1.15` is the default, and anything
outside 1.01–3 is refused — a notch that doubles the page is a jump, not a zoom). The `+` and `−` buttons use the same value,
so the two agree. **`logLevel`** (`error`, `info`, `debug` or `trace`, default `info`) is the minimum level
written to `logs/logbook_<datetime>.log`; changing it in Settings applies immediately and logs the
new level. The `logs/` folder is created under the logbook root on each program start (ignored by git).

Both blocks are **optional and inert**: an empty `loads.roots` means no browsing, an empty
`apps.chambersim` means no launch, and `dataSources` entries with no readable library leave the Load
card fields as manual entry boxes. Neither is required for a single entry to be created, marked and
exported. Paths accept `~` and environment variables; relative paths resolve against the logbook
root, because that is where `config.json` sits.

`root` is the only setting that has to be right for the app to be useful, and it is the first thing the first-run screen
asks. Everything under it is ordinary files: `config.json`, `index.json`, and one directory per entry (§4.1).

##### Where the units come from

The two programs are usually used by the same person on the same day, and a logbook that shows m/s while the solver shows fps
is a logbook that gets misread. So the units are **inherited from ChamberSim when it is paired, and configured here when it is
not** — with `config.json` as the fallback in both cases:

| Order | Source | When it applies |
|---|---|---|
| 1 | **ChamberSim's own preferences** | `apps.chambersim` (home/binary) is set and its settings are readable — the system preset *and* every per-field override |
| 2 | **`units` in `config.json`** | no pairing, or ChamberSim's store is unreadable, or `units.source` is `"config"` |
| 3 | **built-in default: Metric** | neither of the above has a value |
| 4 | a unit chosen **in the logbook** for one field | always wins for that field, and is written to `units.fields` so it survives the next start |

`units.source` decides which of 1 and 2 leads: `"auto"` (the default) takes ChamberSim when it can, `"chambersim"` insists on
it and reports an error if it cannot be read, `"config"` ignores ChamberSim entirely. The settings screen shows the answer in
one line — *"Units: from ChamberSim — Original (mm, grain, bar, m/s)"* — so the inheritance is never invisible.

ChamberSim's preferences are ordinary Qt settings for the organisation and application `ChamberSimReloaded`, and the keys are
the ones `UnitPreferences` writes (`src/app/unitprefs.cpp`):

| Key | Value | Example |
|---|---|---|
| `units/system` | `metric` / `imperial` / `original` | `original` |
| `units/field/<section>/<name>` | a unit id, e.g. `fps` | `units/field/load/velocity` = `fps` |

and the three presets mean what `csr::units::systemUnit()` says they mean (`src/core/units.cpp:82`):

| Preset | Length | Bullet mass | Pressure | Velocity | Energy | Temperature |
|---|---|---|---|---|---|---|
| `metric` | mm | g | bar | m/s | J | °C |
| `imperial` | in | grain | psi | ft/s | ft·lb | °F |
| `original` | mm | grain | bar | **m/s** | J | °C |

So "fps for speed, metres for distance" is not a fourth preset — it is `metric` (or `original`) with a **per-field override** on
velocity, and the reader takes the overrides as well as the preset. That is exactly why the logbook reads
`units/field/…` and not just `units/system`.

The platform stores, in the order the reader tries them:

| OS | Where | How it is read |
|---|---|---|
| macOS | `~/Library/Preferences/com.ChamberSimReloaded.ChamberSimReloaded.plist` | `defaults export` to XML, parsed with a plist reader; the file name is matched on the organisation name if the exact one is absent |
| Linux | `~/.config/ChamberSimReloaded/ChamberSimReloaded.conf` | INI, keys `units/system`, `units/field/...` |
| Windows | `HKCU\Software\ChamberSimReloaded\ChamberSimReloaded` | `x/sys/windows/registry`, values `units/system`, `units/field/...` |

If a future ChamberSim gains a `--print-settings` switch, the reader prefers it — asking the program is always better than
parsing what it wrote — but the logbook must work without any change to the other program, so the store is read directly
today. Reading is **read-only and best effort**: no key, no value, a locked file, a permissions error — the next source in the
table applies, and `units.source` in the settings line says which one won.

Their `1.0"` reference default and ours (`20 mm`) differ because our photos are metric paper; both are just the remembered
value of `referenceLength_mm`, and the preset picker makes the difference visible rather than silent.

---

### 10. The report

One page per entry, at `/report/:dir`, designed to be printed by the browser — so "export the record" means `Ctrl-P → Save as
PDF`, with no PDF library in the binary. A print stylesheet hides the toolbar, breaks before each page and each target, and
sizes the images to the printable width.

The shape is the one ChamberSim's report already uses for its measurements: a header, then a table, then the pictures.

```
Logbook — 9 December 2026 · Bisley Range · G. Smit
conditions: 21 °C · 1013 hPa · 48 % · wind —
guns: Bergara B14 HMR (.300 PRC), Howa 1500 (.223 Rem)

[ T1 overlay: 100 m · .300 PRC · N555 42.5 gr ]      [ T2 overlay: 100 m · .223 · 55 gr ]

| Gun   | Cal | Load       | Dist | Target | Holes | ES   | W/H   | MR  | CEP | POI      | ATZ      | v̄      | SD(n−1) | spread | KE   |
|-------+-----+------------+------+--------+-------+------+-------+-----+-----+----------+----------+--------+---------+--------+------|
| B14   | 300 | N555 42.5  | 100  | T1     | 5     | 27.97| 23.69 | 8.48| ... | −30.2/−12.9 | U .44 R 1.04 | 805.3 | 2.26 | 5.9 | 3088 |
| Howa  | .223| —          | 200  | T1     | 3     | ...  | ...   | ... | ... | ...      | ...      | —      | —       | —      | —    |

T1  # time     v[m/s] Δavg  x[mm] y[mm]   remark
    1 10:01:52 802.5  −2.8  −18.4  −5.5
    ...
```

and per target, its summary line — the device's own figures, ours, and `manual` where typed — in the user's units. A page with
one target is one row and one image; a page with five targets is five rows, five summary lines and five images, and if the
targets differ, five guns and calibres named in the row.

The gun, calibre and load columns carry their weight on a two-rifle day: read top to bottom, the table is *how did each rifle
do* — which is the `Load per Gun Profile` line of [Todo.md](../Todo.md) — and the load column says which recipe each row belongs
to: `chambersim`, `grt`, `quickload` or `—`.

The images in the report are the **same PNG files** the export wrote to `output_artefacts/`, served from `/media/…`, so paper
and screen cannot disagree. If a target has never been exported, the report view renders it on the fly with the same
`Renderer.Target(...)` call and caches the result — one code path, as in §7.3.

---

### 11. Phases and tests

Four milestones, each shippable on its own, and the first two are headless — which is the main reason to have a CLI at all.

| Milestone | Scope | Packages |
|---|---|---|
| **M1 — the store** | document model, entry directories, `index.json`, photo and chrono import, atomic save, the CLI (`logbook ls`, `logbook new`, `logbook import`, `logbook check`) | `internal/model`, `internal/store`, `internal/chrono`, `cmd/logbook` |
| **M2 — the numbers** | `groupmath` (ES, W/H, MR, CEP, POI, MOA/MIL/ATZ), the unit set, the parity vectors of §8.2 and §8.3, and the renderer with golden PNGs | `internal/groupmath`, `internal/units`, `internal/render` |
| **M3 — the page** | the web UI: entry and page lists, upload, reference, targets, marking, mapping, results, compose, export — the full §6 flow in a browser | `internal/httpserver`, `web/` (embedded) |
| **M4 — the record** | print view, CSV export, three-bull assistance (auto grid scale), orphan sweep of `source_artefacts/`, steel targets, load gallery | `internal/report`, `internal/httpserver`, `web/` |

| Test | Kind |
|---|---|
| folder naming: date + location + shooter → `ddmmyyyy_<location>_<shooter>`, spaces to `_`, illegal characters, rename | `store` |
| two entries, same date and location, different shooters → two directories, neither renamed by the second | `store` |
| reference: preset + two points → px/mm, and back; rotation turns windage into elevation | `groupmath` |
| the 100 m sheet: ES 27.97, W/H 23.69/14.87, MR 8.48, POI (−30.2, −12.9), 0.962 MOA, ATZ U 0.51 in R 1.19 in | `groupmath` **parity** |
| the 200 m sheet: ES 34.21 < box diagonal 42.76, 1.176 MOA at 100 m, ATZ U 0.46 R 2.83 in — the ES definition test | `groupmath` **parity** |
| SD (n) vs (n−1), spread, Δ AVG, KE, power factor against `100m.xlsx` verbatim | `groupmath` **parity** |
| the 20-shot sample, three formats: 20 shots from each, FIT mm/s vs CSV fps within 0.02 m/s, summary `avg 852.819 · SD 5.264 · max 863.829`, weight 250.0 gr | `chrono` **parity** |
| FIT timestamps are UTC and CSV/XLSX are local: importing both yields `TZOffsetMin = +120`, `OffsetFrom = "paired"`, and identical wall clocks | `chrono` **parity** |
| Labradar csv and MagnetoSpeed csv → the same session shape, with the fields those formats actually carry | `chrono` |
| a FIT file with an unknown message type, a bad CRC, and a truncated trailer: error or skip, never a panic | `chrono` |
| dataset mapping: 5 holes ↔ shots 1–5 of a target; five targets ↔ five sessions, and five targets ↔ one session at 1, 6, 11, 16, 21; a missing shot; an extra hole | `store` |
| document round-trip in a temp entry directory: unknown keys kept, photo copied, relative paths resolved, per-target `panel`, `dataset` and `labels` survive, `index.json` rebuilt | `store` |
| a target with no load, and each `LoadRef` source, round-trip; rendering never touches the file a pointer names | `store` |
| a two-gun page: two targets, different calibres and bullet diameters, rings drawn at their own size, cards printing their own gun and calibre | `render` (golden) |
| five targets on one page → five files named `…_t<n>_…`, each listed in its target's `outputs` | `render` |
| the same target rendered by `Renderer.Target` and by the canvas overlay agree on every ring centre to ≤ 1 px | `render` + browser test |
| a click at a known pixel becomes the expected millimetres, numbered 1..m within the selected target | `httpserver` |
| a hole moved between targets keeps its pixel position, takes the next number, and its millimetres are re-expressed | `store` |
| the print view contains every target image, the table row per target, and the shot times; empty entry renders without error | `report` |
| units precedence: a fake ChamberSim store (`units/system=original`, `units/field/load/velocity=fps`) beats `config.json`; an unreadable store falls through to `config.json`; neither falls through to Metric; a logbook-side field override beats both | `units` |
| the three presets resolve to the units `csr::units::systemUnit()` gives (`metric` mm/g/bar/m-s, `imperial` in/grain/psi/ft-s, `original` mm/grain/bar/m-s) | `units` **parity** |

`diagrams/100m.xlsx` is the fixture for the importer, and a generated sheet (`maketarget`, §13) is the fixture for the
geometry. The reference screens in `diagrams/b-x/` are **not** committed: they are another program's screens and output.

**Parity is the point of the `groupmath` tests.** The three vectors marked *parity* are the numbers the C++ core and the
reference session already produce; they are checked into the repository as a small `testdata/vectors.json` and asserted on
every build. If the Go implementation ever rounds differently, or sums in another order, one of those three fails — which is
the only defence a second implementation has against quiet drift (§14).

---

### 12. Decisions

Settled:

| # | Question | Answer |
|---|---|---|
| 1 | name | **Logbook**; a day is an **entry**, a page at a distance is a **shot place**, an aim on that page is a **target** (its aim point is the POA) |
| 2 | what a day holds | date, **one location**, shooter, conditions; the `chrono/` files. **No gun** — a day may hold several |
| 3 | what a shot place holds | **target distance**, photo, reference — the paper. **Not** the gun: the firearm, calibre, bullet and optional load belong to each target |
| 4 | folders | `<root>/data/<ddmmyyyy>_<location>_<shooter>/` with `logbook.json`, `source_artefacts/` (pre), `output_artefacts/` (post) and `chrono/` |
| 5 | photos | copied into `source_artefacts/`, uuid names, original name kept, never rewritten |
| 6 | outputs | **one per target**, named `<distance>_t<n>_<calibre>_<propellant><charge>_overlay.png`, written into `output_artefacts/`, listed in that target's `outputs` |
| 7 | speeds | mapped **per target** by `dataset` + `firstShot`, or typed per hole; a page of five targets may use five sessions, five slices of one, or a mixture |
| 8 | time | from the chronograph file, or typed per hole |
| 9 | results | the reference card's shape (group, MR, W/H, ATZ, offsets, distance) + the device's numbers + ours |
| 10 | shooter | a field of the day, defaulted from settings |
| 11 | units | group/offsets `moa` or `mil`; ATZ `moa`/`mil`/`in`/`cm`, separately |
| 12 | reference | a preset length (default **20 mm**) chosen **before** the two points, re-openable after |
| 13 | order | reference scale → target(s) and their aims → impacts → map → results → compose → save, as the reference flow does |
| 14 | output look | the post image's elements (green rings + ticks + numbers, red ES circle, red POI dot, blue aim crosshair, card) + our speed/time/chrono/load blocks |
| 15 | composition | the card is draggable and resizable and stored as fractions; labels are free text; nothing is clipped |
| 16 | group definition | longest pair of centres, no calibre term; `groupBasis` offers `edge` as a caliper convenience |
| 17 | `Guest Mode` | `ShotPlace.Guest`: printed, excluded from the entry's pooled averages |
| 18 | folder name | `ddmmyyyy_<location>` — **eight-digit year**, and the location **exactly as typed**, case preserved; only characters a file system forbids are replaced |
| 19 | targets per page | a page may hold any number, **even of different calibres**; each target has its own gun, calibre, bullet, load pointer, aim, holes, chronograph mapping, group, card and output image |
| 20 | numbering | **1..m within each target**, in tagging order — one string, one run of numbers, one dataset |
| 21 | pooling | per target always; per page and per entry only on request; `guest` pages and ignored targets stay out |
| 22 | the document | one **`logbook.json` per entry directory**, plus a derived `index.json` at the root listing date, location, shooter and each page with its targets. Not one monolithic file: a single mutable document would be the only copy of everything |
| 23 | the load | **a pointer, never a key**: `LoadRef` with a `source` of `chambersim`, `grt`, `quickload`, `manual` or none, a path or a name, and the numbers copied in beside it. Optional everywhere, shared by many pages and many entries, never resolved to draw a page, never written back |
| 24 | the application | **Go, standalone, one static binary** (§14), its own project and possibly its own repository. It shares no code with ChamberSim — only files (`logbook.json`, `.csrload`, `.grtload`) and the *numbers*, enforced by the parity vectors of §11 |
| 25 | who an entry is | **one shooter's session**: date + location + shooter. Several entries may share a date and a location (a club day), so the folder carries the shooter and the root index groups by date |
| 26 | calibre | **per target**, with the gun and the bullet diameter; a page can hold three calibres. Every row, list entry, card and report line prints the target's own gun and calibre |
| 27 | where the loads and the other apps are | `config.json` carries `loads.roots` / `loads.extensions` / `loads.maxDepth` for the picker, `apps.chambersim` / `apps.grt` / `apps.quickload` as home + binary for "Open in…", and `dataSources` for the active load-data libraries and their explicit paths. All optional; empty means the feature is simply absent, never disabled-but-present |
| 28 | units | **inherited from ChamberSim when paired** (its `units/system` preset *and* its `units/field/…` overrides), **`units` in `config.json` as the fallback**, Metric when neither has a value; a field changed in the logbook wins for that field and is remembered. `units.source` = `auto` / `chambersim` / `config` makes the choice visible |

Still open — small, and all answerable in one line each:

1. **Photo originals**: kept byte for byte (recommended — evidence, and pre/post must stay distinguishable) or re-encoded to
   a max width to keep the directory small?
2. **Time zone**: wall clock plus the session's offset (§5.3) — settled by the sample files, but worth confirming that the
   display should stay in the range's local time rather than the viewer's.
3. **Shooter on a shared overlay**: shown by default (recommended) with a per-entry `hideShooter` switch, or never?
4. **`Card` vs bare text** (§7.4): two renderings of the same numbers — confirm that reading.
5. **One page per photo?** Today yes: one photo, one page, one distance, any number of targets. A photo of three separate
   sheets at three distances would be three photos and three pages.
6. **QuickLoad references**: a typed name is what we can record. If QuickLoad can export a file, a path beats a name; worth
   checking before M1 freezes `LoadRef`.

Answer those and M1 is self-contained: no change to the solver, nothing added to the load format, nothing the original
program would ever see.

---

### 13. Provenance, and the numbers we check against

This document is the design of a feature of **ChamberSim Reloaded**, not of a separate program. It began from a practical
problem — the solver can produce a load, and there was nowhere to record what that load did — and the marking workflow in §1
was worked out against a set of screens from a phone shot-group app, kept locally in `diagrams/b-x/` and not committed.

What that reference set gave us is the **shape of the interaction**: that a scale is set before a distance, that an aim
precedes the holes, that a panel is placed by hand. Those are decisions about how the work is done, and they were worth
learning from a tool that already had them. What it did not give us, and what we did not take, is any code, binary,
artwork, target template, colour palette, UI string or file format: the models in §5, the renderer in §7.3 and the maths in
§8 are ours, written in Go for this program (§14), and the photographs the feature works on are the user's own.

The modules apply that distinction consistently: no string, layout or colour from the reference app reaches the UI, and the
test sheets are generated by us — **new** `tools/csr_maketarget.cpp`, a page with a known grid, known dot
spacing and known hole positions — so the geometry tests have exact expected values instead of a screenshot.

The reference set is still worth exactly one thing: **acceptance numbers.** A workflow whose arithmetic is wrong is worse
than no workflow, so the two marked sheets of that session are kept as fixtures of the maths, and every figure below is
reproduced by §8 to the last digit:

| # | The number | What it proves | Status |
|---|---|---|---|
| A | `Group 3.421 cm` with `W/H 2.687/3.326` | ES is the longest pair of centres, not the box diagonal | **reproduced** (§8.2) |
| B | `2.797 cm` for the 100 m sheet, no calibre term | the group is centre to centre; `d` is not subtracted | **reproduced** (§1.3 #5) |
| C | `ATZ (INCH) U 0.51 R 1.19` for a `(−30.2, −12.9)` mm POI | ATZ is the opposite of the POI, magnitude + direction word | **reproduced** (§8.2) |
| D | `Mean Radius 0.848 cm` | mean radius is the arithmetic mean of the centre distances | **reproduced** (§8.2) |
| E | `0.962 MOA` and `1.176 MOA` on the two sheets | MOA = `atan(mm / distance) · 3437.75`, not a fixed 29.09 mm | **reproduced** (§8.2) |

Two things cannot be checked that way: the **SD convention**, which the reference output does not show — hence both
`SD (n)` and `SD (n−1)` are printed (§8.3) — and the reference app's **stored precision**, which is not observable, so ours
keeps full precision and rounds only on the card.

On fixtures: `diagrams/100m.xlsx` is the committed one for the importer, and the target sheets the geometry tests use are
generated by `csr_maketarget`. A real marked photograph stays a fixture only with its owner's consent, since a published
sheet is somebody's own target and somebody's own range.

---

### 14. Language, module layout and build

**Decision: Go.** It is the language you maintain, it cross-compiles with `CGO_ENABLED=0` into one static binary per target,
and native builds for macOS/ARM and Windows/AMD64 are one command each (§14.3). Python was the other candidate; it loses on
distribution (an interpreter plus a GUI toolkit per platform, 60–120 MB, slow start) more than it loses on anything technical.

**Two projects, not one.** The Logbook is its own program, maintained separately, quite possibly in its own repository, and
ChamberSim Reloaded is somebody else's. They meet in exactly two ways: **files** — `logbook.json`, and the load files each
program writes (`.csrload`, `.grtload`) — and **numbers**, which are kept identical by the parity vectors of §14.4. There is no
shared library, no embedded tab, no build-time dependency in either direction. A user may run both, either, or neither.

The cost is real and is stated once: **the arithmetic is implemented twice**, here and in the C++ core. §11's parity vectors
are the answer to that, and §14 is where the answer is maintained.

#### 14.1 The UI: embedded web, not a GUI toolkit

The binary serves one page on `127.0.0.1` and opens the default browser. That choice is what makes the build matrix cheap:

| Option | Cross-compile | Cost |
|---|---|---|
| **embedded web UI** (`net/http` + `embed`, canvas in the browser) | `CGO_ENABLED=0`, no toolchain per OS — **chosen** | depends on a browser being present, which every desktop has; file picking is an `<input type=file>` and the photo is uploaded, not read in place |
| Fyne | needs cgo and a C toolchain per platform (MinGW, Xcode CLT, gcc + X11 headers) | native window; the matrix becomes three build images plus three SDKs |
| Gio | same cgo problem | native window, lower-level |
| Wails | needs a platform webview and cgo | native window, web UI, still three toolchains |

So: **Go + `net/http` + `embed` + browser canvas.** No cgo anywhere, no per-OS image, and the UI is HTML/JS/CSS, which is
also the most maintainable thing to hand over.

#### 14.2 The module

```
logbook/                          # module github.com/<you>/logbook — its own repository, not a subtree of ChamberSim
├── cmd/logbook/main.go           # flags, config, server start, browser open
├── internal/model/               # the document (Go structs, json tags) — §5
├── internal/store/               # entry directories, index.json, atomic save, photo/chrono import
├── internal/chrono/              # fit.go, garmin_csv.go, garmin_xlsx.go, labradar.go, magnetospeed.go — §2.1
├── internal/groupmath/           # ES, W/H, MR, CEP, POI, MOA/MIL/ATZ, SD conventions — §8
├── internal/units/               # mm/in, m/s/fps, J/ft·lb, the angular picks
├── internal/render/              # image + gg drawing, one PNG per target — §7.3
├── internal/httpserver/          # routes, JSON handlers, uploads — §9.2
├── internal/report/              # the print view — §10
├── web/                          # index.html, app.js, style.css, fonts (embedded)
└── testdata/
    ├── session/                  # the 20-shot Matroosberg session: .fit, .csv, .xlsx (copied from the sample)
    ├── 100m.xlsx                 # the 5-shot Garmin session
    ├── vectors.json              # the parity numbers — §11
    └── maketarget.go             # generates the geometry fixture sheet
```

Dependencies are deliberately few: the standard library, `cloud.google.com/go/civil` for dates, `github.com/fogleman/gg` for
drawing, `golang.org/x/image` for fonts, and one xlsx reader (`github.com/xuri/excelize/v2` or `tealeg/xlsx`) — everything
else is written here, including the FIT reader, because a 200-line parser we control beats a dependency that does not know
what a Xero writes.

#### 14.3 The build: native, with the matrix one flag away

These are **native binaries for native use** — no Docker in the loop, no container at runtime, and no container needed to
produce them. Two targets matter day to day, and the rest are a `GOOS`/`GOARCH` pair away:

| Priority | Target | Command | Where it runs |
|---|---|---|---|
| **primary** | macOS on Apple silicon | `go build ./cmd/logbook` | the developer's own machine |
| **primary** | Windows on AMD64 | `GOOS=windows GOARCH=amd64 go build ./cmd/logbook` | the range laptop |
| secondary | macOS on Intel | `GOOS=darwin GOARCH=amd64 …` | older Macs |
| secondary | Linux AMD64 | `GOOS=linux GOARCH=amd64 …` | a desktop or a VM |
| secondary | Linux ARM64 | `GOOS=linux GOARCH=arm64 …` | a Pi or an ARM server |
| secondary | Windows ARM64 | `GOOS=windows GOARCH=arm64 …` | rare, but free |

Because the program is pure Go (§14.1), every one of those is a **cross-compile from either primary machine** — no toolchain,
no SDK, no VM. A `Makefile` keeps the six in one place and the two primaries on top:

```make
VERSION ?= $(shell git describe --tags --always --dirty)
LDFLAGS  = -s -w -X main.version=$(VERSION)
BUILD    = CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)"

# what we actually ship today
mac-arm64:      ; $(BUILD) -o dist/logbook-darwin-arm64        ./cmd/logbook
win-amd64:      ; GOOS=windows GOARCH=amd64 $(BUILD) -o dist/logbook-windows-amd64.exe ./cmd/logbook

# the rest of the matrix, when it is wanted
mac-amd64:      ; GOOS=darwin  GOARCH=amd64 $(BUILD) -o dist/logbook-darwin-amd64   ./cmd/logbook
linux-amd64:    ; GOOS=linux   GOARCH=amd64 $(BUILD) -o dist/logbook-linux-amd64    ./cmd/logbook
linux-arm64:    ; GOOS=linux   GOARCH=arm64 $(BUILD) -o dist/logbook-linux-arm64    ./cmd/logbook
win-arm64:      ; GOOS=windows GOARCH=arm64 $(BUILD) -o dist/logbook-windows-arm64.exe ./cmd/logbook

all: mac-arm64 win-amd64 mac-amd64 linux-amd64 linux-arm64 win-arm64
```

The result is one file per platform, 15–25 MB, no runtime, no installer, no registry keys:

- **macOS** — `logbook-darwin-arm64`, double-click or `./logbook`. An unsigned binary downloaded from the internet needs
  `xattr -d com.apple.quarantine dist/logbook-darwin-arm64` once, or a signed `.app` wrapper later; built locally, it simply
  runs.
- **Windows** — `logbook-windows-amd64.exe` in a folder; a shortcut if wanted. No DLLs beside it.
- **Linux** — the binary, `chmod +x`, run.

Two things the build deliberately does **not** do: it does not bundle the logbook data (the data lives in the `logbook/` folder
of the project, §9.3), and it does not install anything. Copy the binary, point it at a root, done. If a checksum list or a
`.zip` per platform is wanted later, `goreleaser` reproduces the same six artefacts from the same Makefile targets.

#### 14.4 Keeping the two implementations honest

The risk I raised against Go — a second set of formulas — is managed, not ignored:

1. **`testdata/vectors.json` is checked in** and asserts the three sheets of §8.2–§8.3 to three decimals: ES 27.97, W/H
   23.69/14.87, MR 8.48, POI (−30.2, −12.9), 0.962 MOA, ATZ U 0.51/R 1.19 in; the 200 m sheet's 34.21 < 42.76; and the Garmin
   column of §8.3 line by line.
2. **The vectors are generated, not typed.** A small `chamberSim`-side utility (or a spreadsheet) prints them once; the file is
   the contract from then on, and both implementations are tested against it.
3. **If the two ever disagree, the vectors decide** — not the code that is easier to change. A change to ChamberSim's
   `csr::statistics()` that alters a documented figure means updating the vector deliberately, in one commit, with a note.
4. **The document format is the other contract.** `logbook.json` is versioned by `format: 1`, and §5.1 is the schema; if
   ChamberSim's database ever learns to read a logbook entry, it reads this file, not a Go struct.

That is the honest position: two implementations, one set of numbers, checked by machine. It is weaker than sharing the code —
the C++/Qt option removes the risk entirely — and stronger than nothing, which is what a rewrite without vectors would be.

---

### 15. Look and feel: the same clothes as ChamberSim

The two programs are separate, but they sit on the same bench and are opened by the same person. So the Logbook takes its
appearance from ChamberSim's theme, value for value — the same nine schemes, the same status colours, the same primary-button
recipe, the same font rule — and only the *rendering technology* differs (CSS instead of `QPalette`). The reference is
`src/app/theme.cpp`, `buttonstyle.h` and `appfont.cpp` in the ChamberSim tree; where this section and that code disagree, the
code wins.

#### 15.1 The palette

Nine schemes, each defined by nine colours — the same roles ChamberSim feeds into `QPalette`:

| Scheme (`theme` key) | window | base | alt | text | link | highlight | highlighted text | placeholder | disabled |
|---|---|---|---|---|---|---|---|---|---|
| `light` | `#efefef` | `#ffffff` | `#f7f7f7` | `#000000` | `#0000ff` | `#308cc6` | `#ffffff` | `#808080` | `#bebebe` |
| `dark` | `#2b313b` | `#222730` | `#2f3641` | `#dde3ea` | `#6cb0f0` | `#3b6ea8` | `#ffffff` | `#8a94a0` | `#6a727c` |
| `gruvbox-dark` | `#282828` | `#1d2021` | `#3c3836` | `#ebdbb2` | `#83a598` | `#458588` | `#ebdbb2` | `#928374` | `#7c6f64` |
| `gruvbox-light` | `#ebdbb2` | `#fbf1c7` | `#f2e5bc` | `#3c3836` | `#076678` | `#458588` | `#fbf1c7` | `#928374` | `#a89984` |
| `nord` | `#3b4252` | `#2e3440` | `#434c5e` | `#d8dee9` | `#88c0d0` | `#5e81ac` | `#eceff4` | `#616e88` | `#616e88` |
| `dracula` | `#282a36` | `#21222c` | `#343746` | `#f8f8f2` | `#8be9fd` | `#44475a` | `#f8f8f2` | `#6272a4` | `#6272a4` |
| `catppuccin-latte` | `#e6e9ef` | `#eff1f5` | `#dce0e8` | `#4c4f69` | `#1e66f5` | `#1e66f5` | `#eff1f5` | `#8c8fa1` | `#9ca0b0` |
| `catppuccin-frappe` | `#303446` | `#292c3c` | `#414559` | `#c6d0f5` | `#8caaee` | `#8caaee` | `#232634` | `#838ba7` | `#737994` |
| `system` | *the platform's own palette, read at start; falls back to `light` or `dark` when the platform disagrees with itself* | | | | | | | | |

and the status colours, which are deliberately **not** themed — they mean the same thing in every scheme:

| Meaning | Colour | Used for |
|---|---|---|
| good | `#2ea043` | a valid value, a mapped target, a passing check |
| bad | `#d1242f` | an invalid value, an unmapped hole, a failed check |
| bad fill | `#f6c6c6` with black text | the background of an invalid input, as in ChamberSim |
| overpressure | `#e0453a` | reserved: the logbook shows measured data, not predictions |
| warning | `#c0392b` | fit warnings — "the group strings with velocity", "two holes on one spot" |
| text on orange | `#2b1a00` | links on the notice boxes |

#### 15.2 The CSS, generated from that table

The page ships a `theme.json` with exactly the table above, and a tiny generator turns it into the CSS custom properties, so
there is one source of truth and no hand-typed hex in the stylesheet:

```css
:root[data-theme="dark"] {
  --window: #2b313b;  --base: #222730;  --alt: #2f3641;   --text: #dde3ea;
  --link: #6cb0f0;    --accent: #3b6ea8; --accent-text: #ffffff;
  --placeholder: #8a94a0; --disabled: #6a727c;
  --good: #2ea043; --bad: #d1242f; --bad-fill: #f6c6c6; --warning: #c0392b;
}
```

Three derived roles are computed the way `theme.cpp` computes them, so borders match the Qt window rather than being guessed:
`--light` and `--midlight` mix 25 % / 15 % of the way from `--window` to `--text` on a dark scheme (and lighten the window on a
light one), `--mid` mixes 30 %, `--dark` is the window darkened by 150 % on a dark scheme and a 45 % mix on a light one, and
`--shadow` is black or a 70 % mix. Those five are the bevel roles Qt gives every widget for free; the browser needs them named.

`theme` in `config.json` takes the same nine keys as ChamberSim's `ui/theme` setting, and `system` follows
`prefers-color-scheme` with the same fallback rule: if the platform reports one scheme and paints another, use the reported one.

#### 15.3 Type

ChamberSim changes only the **point size** of the platform font, clamped to 8–20 pt, and leaves the family and style to the
platform. The page does the same:

- `font-family` is the platform UI stack — `system-ui`, `-apple-system`, `Segoe UI`, `Cantarell`, `Ubuntu`, `sans-serif` — never
  a bundled display face, so it reads as a desktop program on each OS;
- `font-size` comes from the same setting (`fontSize` in `config.json`, 8–20, default: the platform's), applied to the root and
  carried through in `rem`, so changing it scales the whole window exactly as the Qt setting does;
- numbers in tables, the shot list and the cards use `font-variant-numeric: tabular-nums`, because a column of velocities that
  shifts horizontally as digits change is unreadable.

#### 15.4 The controls

| Element | Rule | From |
|---|---|---|
| **primary button** | filled `--accent`, text `--accent-text`, 1 px border in `--accent`, radius 4 px, padding 4 px 14 px, bold, min-height 30 px, hand cursor; hover = `--link` fill and border; pressed = `--dark`; focus = 2 px `--text` outline; disabled = `--window` fill, `--mid` text and border, normal weight | `markPrimary()` |
| **ordinary button** | window fill, `--mid` 1 px border, radius 3 px, same padding and height, hover = `--midlight` | Fusion |
| inputs, combo boxes | `--base` fill, `--mid` 1 px border, radius 3 px, `--placeholder` for empty hints; invalid = `--bad-fill` background with black text | Fusion + `kBadFill` |
| combo box popup | opens as a **list below the field**, not a menu with a check column; scrolls per pixel | `SH_ComboBox_Popup = 0` |
| tables | `--base` rows alternating with `--alt`, header row `--window` with bold text, per-pixel scrolling, selected row `--accent` / `--accent-text` | Fusion |
| tabs | the page's step bar, drawn as ChamberSim draws its result tabs: `--window` background, selected tab `--base` with a 2 px `--accent` underline | `m_resultTabs` |
| panels and group boxes | `--window` background, 1 px `--mid` border, radius 3 px, 8 px padding, a bold title line | Fusion |
| scrollbars | handle radius 3 px, `--text` at 38 % alpha (55 % hovered, 15 % disabled), groove in `--window` | `ListPopupStyle::drawComplexControl` |
| splitter | a row of five 3.8 px dots, 8 px apart, `--text` at 130–150 % alpha (220 % hovered) | `ListPopupStyle::drawControl` |
| dialogs | 4 px frame, radius 6 px, title bar 34 px or twice the font height, close button `#c42b1c` when hovered | `DialogFrame`, `TitleBar` |
| window title | the entry's label — `Logbook — 9 December 2026 · Bisley Range · G. Smit` — in the tab title and the page header | `TitleBar` |

#### 15.5 The one thing that does not follow the theme

The **overlay marks are artefact colours, not interface colours**: the green ring, the red ES circle, the red POI dot and the
blue aim crosshair are chosen to read against *photographs* of paper — kraft, white, grey, a printed grid — and must stay
identical in every theme, in every export, and on the report. They are constants in `internal/render` and in the canvas code,
listed once:

| Mark | Colour | Width |
|---|---|---|
| aim crosshair | `#2f6fd0` | 1 px with 4 px ticks |
| impact ring | `#2ea043` at 85 % | 1.5 px, diameter = bullet |
| shot number | `#ffffff` on the ring's colour, 11 px bold | — |
| ES circle | `#d1242f` | 1.5 px |
| POI dot | `#d1242f`, filled | 4 px radius |
| ignored hole | `--placeholder`, hollow | 1 px |

A theme that recolours the card is right; a theme that recolours the marks would make two people's screenshots of the same
group incomparable, which is the one thing a record cannot afford.

#### 15.6 Keeping the two in step

- `theme.json` in the logbook repository is **copied from** `theme.cpp`'s table, not invented; a comment at its head says so, with
  the ChamberSim commit it was taken from.
- A `go test` asserts the nine schemes are present, that every colour is a valid `#rrggbb`, and that the status colours equal the
  constants above — so a typo cannot become a theme.
- When ChamberSim adds a scheme, it is added here in the same commit that adds it there, and the table above is updated. Two
  programs, one wardrobe.

---

### 16. v0.1 — what exists today

The design is now a running program: **2,411 lines of Go, 565 of HTML/CSS/JS, no dependencies beyond the standard library**,
built and tested on macOS/arm64 with Go 1.27. It is the vertical slice that proves the model — a day, a page, its targets, their
holes, and the chronograph behind them — end to end on the user's own session.

#### 16.1 How to run it

The binary sits in the logbook folder beside its data (§14.3), so there is nothing to install:

```
cd logbook
./logbook serve            # opens the page in the default browser
./logbook serve -open=false -addr 127.0.0.1:8080   # if you want to choose the address
```

or, from source, `go run ./cmd/logbook serve`. The page lists the entries under the root and opens the first — on this
machine that is `12122026_Matroosberg_GLeonard`, 12 December 2026, Matroosberg, with the twenty-shot Garmin session imported
from the real `.fit`, `.csv` and `.xlsx`, and the Benchrest sheet on screen. What to try, in order: **Set reference** on two
points, **Point of aim** on the grid, **Mark impact** on each hole, then **Units…** to see the cards re-render in fps and
inches.

#### 16.2 What it does

```
logbook serve  -root . -open          # the page, in the browser
logbook ls                            # the entries, newest first
logbook new    -date 2026-12-12 -location "Matroosberg" -shooter GLeonard
logbook init   -entry 12122026_Matroosberg_GLeonard   # adopt a directory that already has artefacts
logbook import -entry DIR FILE...     # chronograph files: .fit .csv .xlsx (Garmin), .CSV (MagnetoSpeed)
logbook check                         # every photo present, every page scaled
```

| Package | What is in it | State |
|---|---|---|
| `internal/model` | the document: entry → places → targets → impacts, datasets, summaries | done for v0.1 |
| `internal/store` | entry directories, `index.json`, atomic save, photo and chrono import, HEIC working copy | done |
| `internal/chrono` | Garmin FIT (the Xero's 387/388 messages), Garmin CSV, Garmin XLSX (shared strings), MagnetoSpeed, Labradar | all five parse; Labradar untested against a real file |
| `internal/groupmath` | ES as the longest pair, W/H, MR, σ, CEP, POI, MOA/MIL, ATZ, sample and population SD | done, with the §8.2/§8.3 vectors as tests |
| `internal/httpserver` | the JSON API, the media route, the embedded page, the derived numbers | done |
| `web/` | one page: entry/page/target lists, the photo on a canvas, four marking modes, the cards and the shot table | done, unstyled beyond §15's tokens |

The browser page does the five things that matter: **pick a page, set the scale with two clicks and a length, place a point of
aim, click holes into the selected target, and read the numbers**. Every number on the screen comes from the server
(`/api/entry` returns a `derived` block), so the Go geometry is the only geometry — the canvas draws what the server computed.

#### 16.3 The marking loop

The marking loop now behaves the way the reference screens do, in a browser rather than on a phone:

| Behaviour | How it works |
|---|---|
| **crosshair while marking** | the cursor turns into a crosshair in `Set reference`, `Point of aim` and `Mark impact`, and back to a hand when looking |
| **reference: rubber band** | the first click drops point **A**; from then on a blue line runs from **A** to the mouse, and the second click drops **B** and asks for the length. One scale per page, shared by every target on it (§5) |
| **impact: ghost ring** | in `Mark impact` the cursor carries a **small blue circle at the target's bullet diameter**; it follows the mouse, and a click places the hole. The placed hole is drawn as a small blue circle with its number beside it, so a dense group stays readable |
| **zoom and pan** | the wheel zooms about the pointer (10 %–800 %), `+` / `−` / `Fit` are on the toolbar, and dragging pans in `Look` mode. All marking coordinates are converted through the same transform, so a mark placed at 400 % lands where it looks |
| **delete a page** | `×` on the page row removes the page, its targets and their holes from the document; the photograph stays in `source_artefacts/`, because deleting a record is not deleting evidence |
| **delete a target** | `×` on the target row removes that target and its holes, and leaves the page's scale and every other target untouched |
| **upload refreshes the page** | the photo is copied, stored, the page is selected, the image reloaded and `Fit` applied — no second click to see what was just uploaded |
| **the chronograph can be re-ordered** | the `Mapping` list shows each dataset shot by number, speed and time; dragging a row up or down **reorders the dataset itself**, so impact *n* takes a different shot. Verified end to end: reversing the list moved impact 1 from 855.4 to 854.0 m/s |
| **a hole can be bound to a chosen shot** | clicking a chronograph row selects it (amber); the next hole placed while it is selected stores that shot in `impact.datasetShot`, and the mapping falls back to `firstShot + n − 1` for every hole that has none. Verified: hole 1 bound to shot 20 reads `854.0 m/s · 09:14:35`, hole 2 without a binding reads shot 2 |
| **a selected shot highlights its hole** | clicking a row marks every impact bound to that shot in amber, on the page and in the list, so a chronograph reading can be found on the paper |
| **the overlay card** | the `Overlay` button shows the Group card — ES, W/H, MR, POI, av/SD — as a box on the page, in the target's stored panel position; in `Look` mode it can be dragged anywhere and the position is saved in `Target.Panel` |

The mapping panel also chooses *which* dataset a target uses, which the JSON had and the page did not.

#### 16.3.1 Export, and what the file now says

Two changes make the record and the picture complete:

**Export writes the picture, once a target is finished.** The flow is: click the target in the list, press `Overlay` to put
its card on the page and drag it where it belongs, then `Export`. The button refuses while the target is incomplete — it
wants a point of aim, at least one hole, and a page scale — and says which is missing rather than writing an empty picture.

`Export` renders the selected target with the same rules the canvas uses — aim, rings,
numbers, ES circle, POI dot, and the card if `Overlay` is on — at the photograph's full resolution, into
`output_artefacts/<distance>_t<n>_<calibre>_<propellant><charge>_overlay.png`, and records the path in `Target.Outputs`.
Verified on the Benchrest sheet: `output_artefacts/50m_t1_.22_LR_overlay.png`, 2859 × 2145, 3.4 MB, the card reading
`Group 25.0 mm (1.22 moa) · W/H 25.0 / 21.0 · av 2297.6 fps · SD 13.0 fps`. The renderer is pure Go
(`internal/render`, `x/image/font/basicfont`), so the binary still cross-compiles with `CGO_ENABLED=0`.

**The document now speaks the configured units.** `logbook.json` carries a `units` block and unit-neutral keys —
`"velocity": 2806.3` beside `"units": {"velocity": "fps"}` — instead of `velocity_mps: 855.36`. On write the app converts
SI to the chosen units; on read it converts back, and **the file's own unit block wins**, so an entry written in fps stays an
fps entry even if the settings later say m/s. In memory everything is still SI, so the geometry and the statistics never
depend on what the user is looking at.

That conversion is **path-based, not generic**, and for a good reason: the first version walked every number in the JSON and
destroyed the pixel coordinates — `reference.from.x` and `panel.x` were read as millimetres and renamed. The pixel points of
the two references in this entry were lost that way (their scales, 6.474 and 8.209 px/mm, survived). The walker now names
each field it converts, and a test asserts that `reference{from,to}` and `panel` come back unchanged through a save/load with
fps and inches.

#### 16.4 The interaction, corrected (v0.3)

Six smaller behaviours, each of which the reference flow has and a naive page does not:

| Behaviour | Rule |
|---|---|
| **add a page** | after the distance, the file browser opens immediately: a page without a photo is a page nobody wanted |
| **rename a page** | double-click the page row, as for a target |
| **leave marking** | `Esc` returns to `Look` from any marking mode |
| **set reference again** | entering `Set reference` **clears the page's previous two points and its scale first**, so a mis-drawn reference is replaced rather than accumulated |
| **reference finishes the mode** | after the second point and the length, the page returns to `Look` with a hand cursor, so it can be panned to the right bull before `Point of aim` — and after the aim is placed, the crosshair goes too |
| **smaller marks** | the placed impact ring and the ghost circle are drawn at **80 %** of their previous radius, which keeps a tight group readable at `Fit` |
| **the page card** | the selected page shows its **distance** (in m/yd/ft), its **reference length**, its `px/mm` and its target count, all editable; the distance can be changed after the page is made, and every target inherits the one scale |
| **per-field units** | bullet diameter, bullet mass, charge, COAL and headspace each carry their own unit picker beside the number — `mm`/`in`, `gr`/`g` — and the choice is remembered in `config.json`, not per entry |
| **a manual load is complete** | beside make/model/mass/powder/charge/COAL, the target's load takes **headspace, brass make, primer make, primer model**, so a hand-entered recipe is as useful as one pulled from a `.csrload` |
| **the tick means counted** | the last column of the impact table is a tick when the hole **is** in the group and blank when it is out; clicking it takes the hole out, greys the row and hollows the circle on the page. (It used to read the other way round, which is why it looked like a deselected circle was still counted.) |
| **a reading points at its hole** | clicking a chronograph row in `Look` mode strokes that hole's circle **red**; in `Mark impact` mode the same click binds the shot to the next hole (amber). Two states, two colours, no guessing |
| **typing does not lose focus** | form fields save **quietly**: the document is written, but the cards are not rebuilt, so Enter no longer drops focus and Tab advances as it should |

#### 16.4.1 The page as a working surface

| Behaviour | Rule |
|---|---|
| **more than one entry** | `New entry` under the entry list asks for date, range and shooter, creates `ddmmyyyy_<location>_<shooter>/` and opens it. Pages belong to an entry; entries are how a season is kept |
| **hole counts follow the document** | the target row reads `5 holes` and `4 counted` as soon as a hole is placed, and changes again the moment one is ticked out of the group |
| **counted holes are bigger** | a hole in the group is drawn at 6.4 px radius, one taken out at 4.4 and hollow, and the hole a chronograph reading points at at 8.0 in red — the three states are visible at `Fit` without hovering |
| **Export always carries the overlay** | the button writes the picture with the group and chronograph blocks, whether or not they are being previewed; `Overlay` only toggles the on-screen preview |
| **two blocks, both placeable** | the `Group` box and the `Chronograph` box are separate overlays with their own stored positions (`Target.Panel`, `Target.PanelChrono`); drag either in `Look` mode, and the export uses exactly those positions. The chronograph box stacks under the group box until it is moved |
| **COAL and headspace are independent** | they are two quantities with their own unit choices, so switching headspace to inches leaves COAL in millimetres |

#### 16.4.2 The record, the report and the other program

| Behaviour | Rule |
|---|---|
| **Report** | a `Report` button opens `/report/<entry>`: a printable page with the day, the conditions, and per page per target the group figures, the chronograph figures, the overlay picture and the shot table. `Ctrl-P` gives a PDF; no PDF library in the binary |
| **delete a shot** | `×` in the last column of the shot table removes that hole and renumbers the rest, exactly as the page and target rows do |
| **wheel sensitivity** | `Units…` also carries the **wheel zoom step** (`1.15` by default, 1.01–3), stored as `zoomStep` in `config.json` |
| **shooting direction, wind reference, inclination** | the conditions take the **shooting direction** in degrees, a switch for whether the **wind direction** is a compass heading or relative to the shooting direction, and the **inclination** of the shot (positive up, negative down). All three are stored in SI/degrees and shown in the chosen unit |
| **the load file** | `Load…` opens a **file browser** at the first of `loads.roots`, with `..` and folders to walk and only the configured extensions offered; choosing a file reads it and fills the target: **title, calibre, gun, bullet make/model/mass, propellant, charge, bullet diameter, COAL**. `Open in …` runs the matching configured program with that file — ChamberSim, GRT or QuickLoad chosen from the load source/extension (`.csrload`, `.grtload`, `.dat` or `.slload`); on macOS a `.app` becomes `open -a <App> <load>` (with `open -n -a ... --args <load>` fallback) |
| **lighter chrome** | the dark scheme moved up a step (`#3a424e` window, `#2f3743` base) so the page and the panels separate without the contrast of a terminal |
| **numbers keep their own precision** | `42.5` stays `42.5` when a unit changes — trailing zeros are trimmed, so switching headspace to inches no longer reformats every other field |

The load reader is written against a real `.csrload` (159 inputs): `CaliberName`, `GunName`, `projectile/{mname,pname,mp}`,
`propellant/{mname,pname,mc}`, `caliber/{Dz,ps,oal}`, with grams converted to grains. Verified output for
`loads/300prc_1.csrload`: *300 PRC · Emirates · Hornady A-Tip Match 3092 · 250 gr · Vihtavuori N568 · 72.5 gr · 7.82 mm · COAL 93.98 mm*.
A `.grtload` is read by the same code with its own element names, and a field the file does not carry is simply left empty.

A QuickLOAD `.dat` saved load is plain `name=value` text in Latin-1/Windows-1252 (often with decimal commas); it is
recognised when `pattyp`, `bultyp` and `pulver` are present, and the first occurrence of a repeated key wins. The
reader maps `pattyp` → calibre (removing a trailing `(CIP)` and leading inch-caliber point), `bultyp` → bullet
description and maker (with `buldia`/`bulgew` as authoritative diameter/mass), `bullen`/`hullen`/`patlan` → bullet,
case and COAL lengths (inches → mm; seating depth derived as `hullen + bullen − patlan`), `volful` → case capacity
(grains of water → ml), `mulbc1` → G1 BC, `laflen` → barrel length (inches → mm), `powwht` → charge (grains) and
`pulver` → powder name. A `.dat` without those three keys (for example a `User Data:` report export) is refused as a
load file. QuickLOAD's `.bul`/`.pro`/`.vol` databases are not read by ShootersLog.

#### 16.4.3 The sidebar, as it is now

| Element | Behaviour |
|---|---|
| **Entry** | a dropdown of the entries under the root; choosing one opens it. The `×` beside it deletes **the entry and its folder** — document, photographs, chronograph files, overlays — after a confirmation that names the folder |
| **Target Page** | the page list, renamed: the note *one distance, one scale, many targets* belongs here, because the distance and the scale are the page's. `New target page` asks the distance and then opens the file browser for its photo |
| **Targets** | the aims on the selected page, with their own counts and a `×` each |
| **Chronograph** | the **files in `chrono/`**, not the datasets: name, size, how many datasets use each, and a `−` that removes the file and its datasets together. The `+` beside the heading imports a file, which is copied into `chrono/` and parsed |
| **Import photo** | no longer a page's photo: it copies any picture into the entry's **`photos/`** library and nothing else, so a photograph of the box, the bench or the group can be kept without becoming a page |
| **wheel** | a checkbox beside `+ − Fit` enables or disables the wheel for zoom, so a trackpad that scrolls the page does not zoom the target by accident |

#### 16.4.4 Photos, the second page, and where the overlay lands

| Behaviour | Rule |
|---|---|
| **the photo library** | `Photos` is a drop-down in the sidebar: `+` imports a picture into `photos/`, a name opens it full size in a viewer, and `−` deletes it from disk. The header button is gone — the section owns importing |
| **a page without a photo** | the canvas says so and the Page card offers **Add photo… / Replace photo…**, so a page created without a picture is recoverable rather than blank |
| **the report draws the marks** | the report renders each target's overlay **in memory, from the document as it is now**, and embeds it — so every page shows its blue circles, whether or not anyone pressed Export. The exported PNGs stay as downloads |
| **the overlay blocks are independent** | the first time `Overlay` is pressed the chronograph block is given **its own stored position** (`panelChrono`), so it no longer stacks under the group block and follows it |
| **the overlay lands where it was put** | the on-screen card is sized at the same fraction of the photograph the export uses (`0.22 × width`), and the renderer no longer clamps a card back inside the frame — the anchor is the position. The box height is the larger of that fraction and what its rows need, so text can no longer spill out of the card |
| **units per entry** | the Conditions card carries a unit picker beside every measurement; changing one writes `units` into **this entry's** `logbook.json` and re-renders. `config.json` remains the default for new entries (§9.3) |

#### 16.4.5 The sidebar settles, and a status bar

The sidebar is now **six folds, all alike**: `Entry`, `Target Page`, `Targets`, `Chronograph`, `Photos`, `Mapping`. Each
has a dot on the left to fold it and a `+` in its heading to add — `New entry`, `New target page`, `Add target`, the
chronograph `+` and the photo `+` are gone as separate buttons. Every row that can be removed carries a visible `−` on the
right: an entry (the folder goes with it), a page, a target, a photo, a chronograph file.

- the **status bar** runs along the bottom of the window; every message the page used to print beside a button — *"saved
  output_artefacts/…"*, *"entry deleted"*, *"photo imported: photos/…"*, *"load read: …"* — goes there
- **Load…** opens a file browser at the first of `loads.roots` (`../loads` here), with `..`, folders and only the load
  extensions; the earlier build was being served from the browser cache, which is why the old picker kept appearing. The page
  and its assets are now sent `Cache-Control: no-store`
- **Open in …** opens the load in the matching program (ChamberSim for `.csrload`, GRT for `.grtload`, QuickLoad for its formats): `open -a App.app <load>` asks the program to open the
  document, so the copy that is already running comes to the front with the load (§16.4.8)
- **the card layout is shared**: the page draws its card with the same fractions of the card's width that `internal/render`
  uses (padding 0.045, title 0.055, row 0.050, step 0.078), and the exporter renders its bitmap text at the size the box
  needs. A card placed on screen and the same card in the PNG are now the same box in the same place

#### 16.4.6 The card on the page is the card in the file

Measured with Playwright, not eyeballed: on screen the group card is `0.30 × visibleWidth` and in the PNG it is `0.30 × imageWidth`
— the same fraction, and the same fractions of that width inside it (padding 0.045, title 0.055, row 0.050, step 0.078), so a
card reads at the same size relative to the photograph in both. The fraction went from 0.22 to **0.30** after a screenshot
showed the on-screen card larger than the exported one; the earlier minimum-width clamp was the offender.

| Change | Rule |
|---|---|
| sidebar order | `Entry · Target Page · Targets · Photos · Chronograph · Mapping` — Photos above Chronograph |
| the chronograph file is the dataset picker | clicking a file in `Chronograph` maps the selected target to the dataset that file was imported as, and the `Mapping` list shows that file's shots. The dropdown is gone |
| the open entry is marked | the entry list highlights the one being shown (it did not when the first entry opened by itself) |
| the right column | 390 px, labels on one line, numbers shrink to fit — the Entry card is no longer pushed out of sight |
| `Open in ChamberSim` | was **disabled while the target had no load path**, which is why it did nothing; it is always enabled now, opens the load, and the status bar says so |
| which binary | the status bar opens with `logbook 0.12.2 · ready`, read from the running process — if it says an older number, the old binary is still running |

#### 16.4.7 Clear text on the picture, and a report with a shape

| Change | Rule |
|---|---|
| **the card text is a typeface** | the renderer embeds Go Regular and Go Bold (`x/image/font/gofont`) and draws at the size the card needs; the scaled 13 px bitmap — legible but chunky — is only the fallback if the fonts fail to parse |
| **the stored photo, not a stale name** | the Target Page card shows the file that is actually in `source_artefacts/` (`P-9db244d7.jpg`); the upload name is the tooltip. The old `logbook-3474732318.jpg` was the temporary name an earlier upload recorded |
| **the right column reads** | Labels on one line, a wider label column, the Entry card compact (single-line note) and shorter condition labels — nothing clipped (`Shooting dir`, `Inclination ±`, `Wind ref`) |
| **the report** | page one is the day: **Entry**, **Conditions**, then per page its settings, per target its rifle and load (bullet, mass, powder, charge, COAL, headspace, brass, primer), and the picture with the overlay. The **measurements** — group, chronograph and the shot table — start on a new page (`page-break-before`), so no table sits under a picture |
| **the shot table's speed column** | headed `v [fps]` — the velocity unit the entry uses (fps, m/s, km/h, mph), not a bare `v` |

The file browser for `Load…` is the in-page one in the browser. In the window (§16.8.1) it is the platform's own Open panel,
because a native program can read the path; the page keeps its browser for `logbook serve`, where nothing else is possible.

#### 16.4.8 One session, three files; the entry renames its folder; the load reaches ChamberSim

**A chronograph session is not a file.** The same Garmin session saved as CSV, XLSX and FIT arrived as *three* datasets, so
the entry showed three sessions for two pages. Datasets are now folded by session: the shots themselves are the identity
(their count, first, last and average speed — never the clock, because the FIT carries UTC and the CSV local time), the
richest reading survives, and the others are listed in its `files` array:

```json
"datasets": [{
  "id": "48898c14…",
  "file": "chrono/Rifle_session_started_at_07-44_2026-12-12_07-44-14.csv",
  "files": ["…csv", "…xlsx", "…fit"],
  "shots": [ … 20 … ]
}]
```

- every page's `dataset` points at that one id; `internal/store/sessions.go` folds on load and on import, and repoints the
  pages (`FoldSessions`, `RepointTargets`), so an older document heals itself on the next write
- the `Chronograph` rows say `1 of 3 files` and all three are marked as the session the page reads; clicking any of them
  picks the same session
- removing one of the three files keeps the session; it goes only when its last file does

**`summary` carries its units.** The block was bare numbers (`average: 2798.0`) whose meaning lived only in the document's
`units` map. It now names them itself, next to the figures it describes:

```json
"summary": { "average": 2798.0, "sd": 17.3, "spread": 73.9, "averageEnergy": 5891.3,
             "units": { "average": "fps", "sd": "fps", "spread": "fps", "averageEnergy": "J",
                        "projectileWeight": "gr" } }
```

The store honours them when reading, so the figure and the label beside it cannot disagree.

**Renaming an entry renames its directory.** The folder name is `ddmmyyyy_<location>_<shooter>`; changing the date, the
location or the shooter in the Entry card asks to rename the folder, moves the whole directory (photographs, chronographs,
outputs) with `os.Rename`, updates `entry.folder`, and reopens the entry under its new name. A name already taken gains
`_2` rather than overwriting anything.

**The load reaches ChamberSim, and the window comes back to the front.** ChamberSim Reloaded now handles a
`QFileOpenEvent` (`src/app/fileopenhandler.*`, with a test in `tst_gui`), so `open -a App.app <load>` asks the running copy
to open the document — the same call the Finder's *Open With* makes. The logbook therefore runs

```
open -a /absolute/path/ChamberSimReloaded.app  ../loads/300prc_1.csrload
```

and no second copy starts. Two details that had to be right: `open -a` accepts an application **name or an absolute path**,
so a configured `../build/debug/ChamberSimReloaded.app` is resolved first (it failed with *"Unable to find application
named…"*), and if macOS refuses the request the command-line form `open -n -a App --args <load>` is tried — ChamberSim reads
a path from its command line as well.

#### 16.4.9 The record on a map, and cards the report can always show

| Change | Rule |
|---|---|
| **latitude and longitude share a row** | one `Lat / long` label and two boxes side by side, instead of two rows. The label is a **link**: it opens `maps.google.com/?q=<lat>,<lon>` — or, when only a place name is recorded, a search for that name. The status bar says which URL it opened |
| **the wind reference picker is wide enough** | `compass` was cut to `comp…` by a 74 px cap on every card's select; the conditions card's pickers now size to their words (104 px) |
| **the mapping list fills the sidebar** | `fitSidebar()` gives the shot list the room between where it starts and the status bar, so it shows as many rows as fit and scrolls for the rest. Folding `Photos` or `Chronograph` hands its rows straight back (measured: 292 px → 382 px) |
| **the report shows the overlay** | the picture in the report is rendered with the cards **when the user has placed them** (the chronograph card's placement, created the first time `Overlay` is switched on, is what records the choice), and the export and the page agree |
| **…and lays them out when not** | a target with no placement gets the two statistics cards printed **under the picture, side by side** — the same lines, as HTML tables that print cleanly |
| **one row definition** | `render.GroupRows` and `render.ChronoRows` are used by the exported picture, the page's card and the report's tables, so the three cannot drift apart |

#### 16.4.10 Names that open things

| Change | Rule |
|---|---|
| **the page's file name opens the photograph** | the name in the `Page` card (`P-9db244d7.jpg`) is a link: it opens the picture in the viewer, full size, with the upload name in the title when that was different. The stored file is shown, so what opens is what the overlay is drawn on |
| **one selected chronograph file, not three** | the three files of a session all belonged to the dataset, so all three looked selected and a click changed nothing. The dataset's `file` is the one the entry *reads*; the others are dimmed and say *same session as the selected file; click to read this one instead*. Each row carries its extension (`FIT`, `CSV`, `XLSX`) as a badge, because the names are identical up to the extension and truncation hid the only part that tells them apart |
| **switching the file re-reads it** | `POST /api/chrono-primary` parses that file again and replaces the session's `shots`, `summary`, `format` and `name` — so the figures belong to the file that is named, not to the CSV the session happened to be imported from (the FIT carries no energy or power factor, and now does not pretend to) |
| **the entry name in the title bar renames the entry** | clicking `2026-12-12 · Matroosberg · G Leonard` opens *Rename the entry* with date, location and shooter, and shows the directory the change will produce (`23122026_Klipbok_Tester`) before it happens. `Rename` moves the whole directory — photographs, chronographs, outputs — and reopens the entry under its new name |

#### 16.4.11 The index says what is in the shoot; the target list says whose it is

`index.json` used to carry two counts (`"pages": 2, "targets": 2`), which say nothing without opening the entry.
Pages are now layer 0 of the record, with each page's targets beneath them, and the totals kept for a list that
does not expand:

```json
[{ "dir": "12122026_Matroosberg_GLeonard", "date": "2026-12-12", "location": "Matroosberg",
   "shooter": "G Leonard",
   "pages": [
     { "id": "P-9db244d7", "label": "page1 50 m", "distance_m": 50,
       "photo": "source_artefacts/P-9db244d7.jpg",
       "targets": [{ "id": "T-a14c42ad", "label": "Target 1", "caliber": "6.5CM",
                     "holes": 5, "dataset": "48898c14…" }] },
     { "id": "P-eea79792", "label": "page2 50 m", … }],
   "targets": 2, "holes": 10 }]
```

`logbook ls` prints `2 page(s), 2 target(s), 10 hole(s)` from the same record, and a missing `index.json` is rebuilt on
start (it used to be left out until the next save).

Two confusions in the sidebar had the same root — a list that did not say what it belonged to:

| Fix | Rule |
|---|---|
| the **Targets** fold names its page | `TARGETS · page2 50 m`. Every page has its own `Target 1`; the list was filtered correctly all along, but two pages' targets looked like one list shown twice |
| a page row says what it lacks | `page2 50 m (no photo, no scale)` — a page with no picture or no reference is visible in the list instead of only after selecting it |
| a page always has a way to its picture | the `Page` card's photo row keeps `Replace…` beside the name (the name opens the picture), so a page whose photo is gone is not stuck: the row reads `missing: <file>` and the stage says *"The photo this page names (…) is not in source_artefacts/ — use “Replace…” in the Page card"* |

#### 16.4.12 Questions in the page, and the report as a tab

**A webview has no `prompt()` and no `confirm()`.** WKWebView answers `null` and `false` without showing anything, so in the
window every question silently did nothing: *Target Page `+`* asked for the distance and gave up, renaming a page or a
target did nothing, and **every delete was cancelled** — which is also why the target's `×` looked broken. All twelve
`prompt`/`confirm` calls are now dialogs in the page (`askText` → the text or `null`, `askYes` → `true` or `false`), and
`New Entry` asks once for date, location and shooter instead of three times. The browser version uses the same dialogs, so
the two containers behave the same; Enter confirms, Escape cancels.

| Where | Before | Now |
|---|---|---|
| Target Page `+` | `prompt()` → nothing in the window | *Target distance* dialog, then the photo picker |
| page / target rename | `prompt()` | *Page name* / *Target name* dialog |
| delete entry, page, target, photo, chrono file, shot | `confirm()` → always false in the window | a question with the consequence spelled out and the verb on the button (*Delete*, *Remove*, *Rename*) |
| the delete marks | `×` on pages and targets, `−` elsewhere | `−` everywhere |

**The report is a tab.** `Report` used to call `window.open(…, '_blank')`: there is no browser tab inside the window, and
the call took the program down. It opens a **tab in the title bar** now — the strip sits between the *Logbook* name and the
buttons — holding the report page in a frame. The `×` on the tab closes it, the *Logbook* tab returns to the entry, and the
report reloads when the entry changes. In the window **File ▸ Print…** (⌘P) hands the report to the platform's print
dialog (with *Save as PDF*), while **File ▸ Save** (⌘S) writes it straight into `data/report/`,
**File ▸ Save As…** (⇧⌘S) chooses the place, and **Tools ▸ Export ▸ Entry…** does the same for the open entry
(or **Export ▸ Rifle…**, choosing from the rifle list, for a rifle) — all offer **PDF**, **RTF** or **Word (.docx)** (the RTF
and Word exports carry the tables and embedded overlay pictures too); the print stylesheet leaves only the report
on the paper. In a browser use the browser's own *File ▸ Print*.

#### 16.4.13 One toolbar, one Settings, and files the page cannot open itself

| Change | Where it went |
|---|---|
| **Save** left the toolbar | *File ▸ Save* (⌘S) — and the page saves every edit anyway, so the button was a second way to do nothing new |
| **Units** left the toolbar | it is the **second page of Settings** (§16.4.8's JSON is the first): `Settings…` has `config.json` and `Units`, one Save button that writes whichever page is showing |
| **Report** left the toolbar | *Window ▸ Report* (⌘R), beside *Minimize*, *Zoom* and *Full Screen* — the toolkit's Window-menu role is a whole submenu and cannot carry an extra item, so those items are named explicitly. The report still opens as a tab in the title bar (§16.4.12) |

In a browser (`logbook serve`) the two buttons stay, because a browser has no menus to hold them; the window hides them when it
binds.

**The page cannot open a file the window can.** Clicking a hidden `<input type="file">` straight from a click works, but
after an awaited question — *Target Page `+`* asks for the distance first — the user gesture is gone and WKWebView ignores
the click, so no panel appeared. Every picker now asks the **window** instead: `App.PickFile` shows the platform's panel and
returns a path, and the page posts that path to Go, which copies it into the entry:

| Page action | Window | Browser |
|---|---|---|
| a target page's photograph | `PickFile("photo")` → `POST /api/photo-path/<dir>?place=<id>` | the hidden file input |
| a picture in `photos/` | `PickFile("photo")` → `POST /api/photos-path/<dir>` | the hidden file input |
| a chronograph file | `PickFile("chrono")` → `POST /api/chrono-path/<dir>` | the hidden file input |
| `Load…` | `PickFile("load")` → `POST /api/load/read` | the in-page file browser |

The `-path` routes take a source path, copy it with the same code an upload uses, and write nothing outside the entry's own
`source_artefacts/`, `photos/` and `chrono/`; only the window can produce a path, and the browser version never calls them.

#### 16.4.14 One Settings, and the load and shot numbers the record was missing

**Settings is one screen.** The two tabs (raw `config.json`, then the units) were the same file seen twice, and the
units are most of that file, so they are one form now — titled rows in the same style as the cards, grouped by what they
change: **Logbook** (root, shooter), **Units** (every quantity), **Load files** (folders, extensions, depth), **Programs**
(ChamberSim, GRT, QuickLoad), **Behaviour** (reference length, wheel zoom, statistics, group basis). One *Save* writes
`config.json` through the API and the page redraws with the new units. The raw-JSON editor and its two bindings are gone.

**The load carries what a reloader writes down.** Added to the Load card and the document:

| Field | File key | Unit |
|---|---|---|
| bullet lot | `bulletLot` | — |
| powder lot | `powderLot` | — |
| brass lot | `brassLot` | — |
| case volume | `caseVolume_ml` | the new **volume** quantity: `ml`, `cm³`, `gr` (grains of water, 15.432 ml/gr) |
| cartridge shoulder | `shoulder_mm` | a length, like COAL |

The shoulder is converted like COAL (written in the entry's length unit), the case volume as the `volume` quantity; both
appear in the report with the other load lines.

**The shot table is a way in, not just a way to look.** Its third column is named **velocity** (it was `v`), and **time**
and **velocity** are editable: typing a value stores it on the hole and clears its link to the session, because the number
is now the user's. A row dragged from **Mapping** onto a hole links the hole to that shot instead (`datasetShot`), clearing
any typed values, and the status bar says *"hole 1 now reads shot 1 of 20"*. The "counted" tick moved to its own cell, so
editing a number no longer toggles the hole; the row highlights while a Mapping row is over it.

**⌘S commits the field you are in.** A field writes its value on blur, and the menu's *Save* could arrive while the cursor was
still in the field: the save then wrote the document as it was *before* the edit, and the redraw put the old number back
(headspace 2.198 reverting to 2.1654). *Save* and *Save As…* now let go of the focused field first, which runs that field's
own handler, and only then save — the typed value is in the document before the file is written.

**`run.sh` is the way in.** `run.sh` in the logbook folder starts the window (Launch Services on macOS, the binary
elsewhere) against that folder and builds it on first use if it is missing; arguments are handed to the binary
(`./run.sh -root ~/shoots`). The program and all its source live in `app/`; the records live in `data/`; `config.json` and
`index.json` stay in the root. The browser version,
`logbook serve`, is **deprecated**: it is kept for development and the tests, and is no longer the program.

**Conditions sits directly under Entry** in the right-hand column: the day's weather belongs to the day, before the page's
own numbers. The column now reads `Entry · Conditions · Page · Load · Group · Chronograph`.

#### 16.4.15 The report prints the page, not one target's copy of it

A sheet of paper is one page, and a page can carry four targets. The report used to render **one picture per target** —
four copies of the same photograph, each with a single target's two holes — which on a Benchrest sheet reads as *"the circles
are missing"*: the marks of the other three targets were simply not on that copy. It rendered them at full size as PNG as
well, and six of those made a **120 MB** document that the window's frame would not draw.

| Change | Rule |
|---|---|
| **one picture per page** | `render.Page` draws every target of the page on one photograph: the aims, the holes with their numbers, the point of impact and the extreme-spread circle of each — what the application's own page shows. `render.Target` stays for one target, and a test (`TestPageDrawsEveryTarget`) proves the page carries both aims while a single-target picture carries only its own |
| **the cards still follow the placement** | a target whose `panelChrono` is placed has its cards drawn on the picture; the others get their two cards printed **under** the picture, side by side, as before |
| **the picture is sized for paper** | the longer side is capped at **1800 px** and encoded as JPEG (quality 90): the same entry's report is now **1.6 MB** instead of 120 MB, and a card's text is still around 27 px — legible on A4 at 200 dpi |

The order inside a page is: its settings, then each target's rifle and load, then the picture with every target's marks, then
the printed cards of the targets that have none placed. *(Superseded by §16.4.19: the report prints one picture per target
again, each with its own two cards.)*

#### 16.4.16 The rifle typed once, and a number on every target

**A page's targets usually share a rifle and a load.** Retyping them for every target was the largest
repetition in the program, so every target after the first has **copy #…** in its Load heading: choosing
another target of the page copies `gun`, `caliber`, `bulletDiameter_mm` and the whole `load` object
(lots, case volume, shoulder, COAL, the load's path). Everything that is *this* target's own is left
alone — `aim`, `impacts`, `dataset`, `firstShot`, `panel`, `panelChrono`, `number`. The copy is a deep
copy of plain JSON, so editing the copy afterwards never reaches back to the target it came from.

**Each target's number is on the page.** The ordinal in the page's target list — the number the sidebar
shows — is drawn in a small dark badge beside the aim (a fraction of the picture's width for its size,
so it reads the same at 5712 px and at the report's 1800). The position is stored as `number: {x, y}`, a
fraction of the picture like the cards, so the page, the exported overlay and the report place it
identically. Until it is placed it sits 24 px right and 24 px above the aim.

It is placed with the keyboard's grammar rather than a drag: **click the badge** and its ring turns
dotted — it is picked up and follows the pointer; **click** again (or press **Enter**) to put it down,
which saves the placement; **Escape** puts it back where it was. A press anywhere else while it is picked
up also puts it down there, so a click is enough to correct a misplacement.

| Key | Meaning |
|---|---|
| `number.x`, `number.y` | where the target's number is drawn, as fractions of the picture (absent: beside the aim) |

#### 16.4.17 Provenance that stays true, and a list that follows

| Rule | Why |
|---|---|
| **editing a load makes it `manual`** | a load read by `Load…` carries its source (`chambersim`, `grt`, `quickload`) and its path. Copying it to another target keeps that — it *is* the same load. The first edit to any load field (bullet, powder, a lot, charge, case volume, COAL, shoulder, headspace, brass, primer, mass) sets `load.source = manual` in the document and in the field on screen, because from then on the numbers are the shooter's, not the file's. The rifle's own rows — gun, calibre, bullet diameter — are the target's, and leave the source alone |
| **the Mapping list follows the target** | the shot being read is marked with a blue edge (`li.current`), and the list scrolls it into view when it falls below the fold — with twenty shots and eight holes the rows past shot 6 are off the pane, and the user should not have to hunt for where they are. `scrollIntoView({ block: 'nearest' })` moves only when the row is out of sight, so the list does not jump while it is being read |

#### 16.4.18 One shot, one hole — and the list starts where the target starts

| Rule | Why |
|---|---|
| **the Mapping list starts at the target's first shot** | choosing a target, or changing its `firstShot`, scrolls the list so that shot is the top row — three used shots (3, 4, 6) are visible together, instead of the list resting on the last one with the first out of sight. Within the same slice, marking a hole only scrolls far enough to keep the shot being read in sight, so the list does not jump while it is worked |
| **a hole can be linked, unlinked and re-linked** | the shot table gained a `shot` column: `3` from the target's range, highlighted when the hole was linked by hand. Clicking a linked number sets `datasetShot: -1` — the hole stays, reads no shot, and its time and velocity go; clicking it again returns to the range (`0`) |
| **a shot belongs to one hole** | dropping a Mapping row on a hole checks every other hole first, implicit range included. If the shot is already read, the drop is refused and the status bar names the hole that has it: *"shot 6 already belongs to hole 1 — unlink it in the shot table first"*. An unlinked hole (`-1`) does not count as reading anything, so the shot becomes available again |

`-1` is a third state of `datasetShot`, next to `0` (follow the range) and `n` (this shot): it is what
"unlink" means in the document, and the derived speeds and the report both honour it — an unlinked hole
has no time, no velocity and does not count in the session.

#### 16.4.19 The report's heading, and one picture per target

- **the heading is `ShootersLog`**, with the program's icon aligned to the **right** of the heading line, and no date
  — the day is in the Entry table below. The icon is embedded as a data URI from `internal/httpserver/web/logo.png` (the app
  icon at 256 px), so the report keeps its mark when it is saved or printed;
- **the report is rendered into the tab, not into a frame**: an `<iframe>` prints only the screenful it shows — the window
  printed 2 pages where the report has 10. The page now fetches `/report/<entry>`, takes its `<style>` (scoped under `.doc`,
  so it cannot reach the sidebar; the app's own table styles are scoped to `#impacts` so they cannot reach the report) and
  its body, and puts them in the tab. Printing the window prints the document: **10 pages**, the same as the report on its
  own, with `.break` still starting the measurements on a fresh sheet;
- **a page is printed once per target**: each target's heading and load table are followed by *that target's* picture — the
  page's photograph with its own aim, holes, group, number and **its own two overlay cards** (group and chronograph). A page
  of four targets is four pictures, not one picture with every group on it (which was §16.4.15's rule and is now replaced).
  The cards are always drawn in the picture: a target whose cards were never placed uses its default placement, the
  chronograph card stacked under the group card, so every picture carries both;
- the separate HTML `cards` tables under the picture are gone with the page-wide picture. `render.Page` was removed with
  it: `render.Target` is the one picture function again, and its test holds that a target's picture carries its own marks
  and no other target's;
- **each target prints on a single sheet.** The paper's size and orientation come from `config.json` (`@page { size: <size>
  <orientation>; margin: 12mm }`); every target is one `.target-block` (the page heading and settings sit inside the first
  target's block, then the target's own heading, load table and picture), `break-inside: avoid`, with `break-before: page`
  between blocks. A target's picture is capped at 12 cm high on paper so the block always fits one sheet. Measured on the
  real report: 9 sheets — Entry + Conditions, then one per target (page 3's four targets take sheets 4–7), then the
  measurements.

#### 16.4.20 The window's colours come from config.json

- **`config.json` has `"theme"`: `dark` (default) or `light`**, offered as *Theme* in Settings ▸ Behaviour. The page sets
  `data-theme` on `<html>` from it as soon as the config is read (and again after Settings saves, and on reload), so the
  choice belongs to the logbook folder rather than to a browser profile.
- it threw a real fault into relief: the report is rendered into the page (§16.4.19), and its stylesheet carried
  `body { margin:0; background:#fff }` — so opening the Report tab painted the whole window white until the program was
  restarted. The body rule is now an attribute on the standalone report's `<body>` (which the page never imports); the report
  keeps its own white `.doc` card in either theme.

#### 16.4.21 The report's paper is a setting

`config.json` carries `"report": { "pageSize": "A4", "orientation": "portrait" }` — offered in **Settings ▸ Report**
(*Page size*: A4, A3, A5, Letter, Legal, Tabloid; *Orientation*: portrait, landscape; defaults A4 portrait).
Settings is the one editor: every key in `config.json` has a field there, and the screen is **six tabs**; the dialog is
one fixed size on every tab (900 × 720, sized to the largest — Units — so switching tabs never resizes the window) with the
program's icon at its top right, and *About ShootersLog* shows the version and the one-line description only — no
folder path, no entry count. Every key in the file has a field there — Logbook (root,
shooter, theme), Units (the 16 quantities), Load files (folders, extensions, depth), Programs (the three commands),
Behaviour (reference length, wheel zoom, statistics, group basis) and Report (page size, orientation). `listen` is the one
key without a field: it belongs to the deprecated `logbook serve` and has no place on the screen. *Reload Configuration*
in the menu stays for a file edited outside the program.

**The reference length is a value with its unit.** Behaviour shows it as a number and a picker (`mm` or `in`) and keeps
the number in **millimetres** in `config.json` (`referenceLength_mm`, with `referenceLengthUnit` only recording how the
screen shows it) — so the scale never depends on the display choice. Wiring it also exposed a real bug: the old field read
`cfg.referenceLengthMm`, a name the JSON does not have (`referenceLength_mm` is the key), so it was always empty and its
save was ignored; the default for *Set reference* now truly follows the setting. The report's
`@page` rule is written from it (`size: A4 landscape; margin: 12mm`), so the print dialog's paper matches what the layout was
computed for. Saving Settings reloads an open report tab.

**Printing goes through our own Cocoa call on macOS.** The toolkit's print function (`runtime.WindowPrint`) sets
`pInfo.orientation = NSPaperOrientationLandscape` on the shared `NSPrintInfo` (Wails `Application.m`), so a portrait setting
still opened the print preview sideways, with the page size ignored. `print_darwin.go`/`print_darwin.m` find the window's
`WKWebView` and run `printOperationWithPrintInfo:` with an `NSPrintInfo` whose paper size and orientation are the ones in
`config.json` (`paperPoints`: A4 595×842 pt, A3, A5, Letter, Legal, Tabloid; margins 0 — the report's `@page` margin lays it
out). Windows and Linux keep `runtime.WindowPrint`.

On a landscape sheet the height is short (A4 landscape: 186 mm of paper, 162 mm inside the margins), so the target block
lays the load table and the picture **side by side** (`display: grid; grid-template-columns: 1fr 1fr` in the print
stylesheet under `.doc.landscape`) and caps the picture at 10 cm high. Measured: A4 portrait prints the real entry in 9
sheets, A4 landscape in 10 with every target still whole on its own sheet (table left, picture right), and the PDF's
MediaBox turns from 595×842 pt to 842×595 pt.

#### 16.4.22 A target's load in units of its own

The Load card's unit pickers used to write `config.json` — changing one target's bullet diameter to inches changed every
target of every entry. A picker in the **Load** table now writes `units` on that **target** instead
(`target.units: {"diameter": "mm"}`, `{"mass": "g"}`, …), a deviation from the defaults in `config.json` that travels with
the document: one page can hold a 6.5 CM target shown in millimetres and a .308 target shown in inches. Choosing the
target's default again deletes the deviation rather than storing a duplicate of the setting.

- the lookup is `unitForTarget(t, quantity)`: the target's own choice, else the entry's, else `config.json`;
- the report's load table resolves the same way (`unitsWith(units, t.Units)`), so the printed bullet diameter is `6.50 mm`
  for one target and `0.3079 in` for the next.

Settings also gained a little air: every tab's rows are in a grid with an **8 px** gap (the selects used to touch), and
the fixed dialog grew to 800 × 792 to keep the largest tab (Units, 584 px) fitting on every tab.

#### 16.4.23 Exported overlays join the photo library

`GET /api/photos/<entry>` used to list `photos/` only, so the pictures the Export button wrote sat unseen in
`output_artefacts/`. The library is now **one list of pictures from both folders**: each row carries its folder and path
(`photos/x.jpg`, `output_artefacts/50m_t1_…_overlay.png`), exports are marked with an `export` badge, clicking either opens
it in the viewer (the media URL follows its path), and `−` deletes it from the folder it came from — `DELETE
/api/photos/<entry>?path=<folder/name>`, which accepts only those two folders and a bare file name. Non-picture files in
`output_artefacts/` (a future csv) are left out by extension.

#### 16.4.24 An export is named after its page and its target

The export's file name carried only the distance, the target's number, the calibre and the load
(`50m_t1_6.5CM_Vihtavuori_N555_42.5_overlay.png`). Two pages at the same distance — `page1 50 m` and
`page2 50 m` — therefore exported to the **same file**, and the second silently overwrote the first: export appeared to work
on the first page only. The page's name now leads the name (`page1_50_m_t1_…_overlay.png`,
`page2_50_m_t1_…_overlay.png`), falling back to the distance when a page has no label, and the charge is written to two
decimals without the kilogram round-trip's noise (`72.5`, not `72.5000002207978`). A `render` test holds both: two pages at
50 m give different names, a nameless page uses its distance, and the target's number stays in the name.

Export takes both selections into account — the page gives the photograph, the target gives its marks and its two cards —
and each target of a page exports to its own file (`…_t1_…`, `…_t2_…`).

#### 16.4.25 Moving a dialog around

The Settings window and the photo viewer used to sit fixed in the centre of the screen, over the target you were
comparing them with. `makeMovable(dialog)` in `app.js` (run on every `<dialog>`) lets you **drag them by their heading** —
for Settings, its heading or its tab bar; for the viewer, **the picture itself** (`draggable="false"`, so the browser's
image-drag does not fight the mouse move). Buttons, fields, tabs, links and labels are left alone so clicks still land where
they did. The dialog is clamped so a strip of it stays on screen, switches to `position: fixed` while it is moved, and
resets to centred when it closes (`close` event), so it always opens centred next time.

#### 16.4.26 Longer fields in Settings

Every setting in the dialog used the `.unit-row` grid (`1fr 240px`), sized for the small number boxes of the cards, so a
unit dropdown cut its own name (`degrees from the firing point (de…`) and a program's path vanished after a few characters.
Inside Settings the row grid is now `minmax(160px, 1fr) minmax(0, 1fr)` — the control column takes half the
dialog (376 px instead of 240 px; a first pass at two thirds / 501 px looked far too wide and was pulled back a
quarter) and inputs/selects fill it (`width: 100%`); the reference-length row keeps its number box beside the unit
picker (`flex: 1`, picker `68px`). Measured: every unit's longest option fits (`cut off: []` on all six tabs) and
`open ../build/debug/ChamberSimReloaded.app` reads in full.

#### 16.4.27 Neck tension, ogive, primer lot; shorter measured fields

Three additions to the Load card:

- **neck tension** (`load.neckTension_mm`, a length shown in the chosen length unit): the bullet-to-neck
  interference, placed right under headspace;
- the headspace row is now **ogive**: the same length, whether it was read with a headspace
  comparator on the case or an ogive comparator on the seated bullet (`headspace_mm` is kept as the key so old
  documents still read);
- **primer lot** (`load.primerLot`) under primer model, beside the existing bullet/powder/brass lots.

The report's load table carries all three (`ogive`, `neck tension`, `primer lot`), and all use the
target's own units like the other load values.

The measured rows keep the same left edge as the text fields: the number fills the row (233 px minus the picker),
every unit picker is the same width (62 px, from `mm` to `cm³`), right-aligned so they line up in a column. The
right sidebar grew by 10% (390 → 429 px) and the label column with it (104 → 126 px) so `ogive`
sits clear of the entry field instead of running under it.

The **Target Page** card's two unit pickers (distance, reference) share that same 62 px length; the **Conditions**
pickers keep their 104 px. In the Load card's `file` row the **Load…** button now opens on the same left edge as
the entry boxes (`dd.file-row { justify-content: flex-start }` with the button `flex: 1`, so it widens to fill the
gap and **Open in ChamberSim** stays flush with the fields' right edge).

#### 16.4.28 The report names each hole's chronograph file and shot; the files list names page and targets

The Measurements section listed each hole's time, speed and position but did not say **which chronograph file**,
or **which shot in that file**, the point of impact belonged to. Each target's measurement block now prints a line
`chrono file: <basename of the session's primary file>` above the shot table, and the table gained a `shot` column
giving the 1-based shot number in that file for every hole. The resolution is one helper, `impactShot(doc, target,
impact) (*Dataset, *ChronoShot, int)`: the hole's own `datasetShot`, else `firstShot + n − 2` (in `N` order), and
nothing for a hole unlinked with `-1` or a target without a session (`—`). `imVelocity` now uses the same helper.

The files list in **Chronograph** showed a tooltip that named the *selected* target for any file whose session
existed, so two pages each with a "Target 1" both read "Target 1 reads this file". `GET /api/chrono-files/<entry>`
now returns, per file, `targets: [{page, targets:[1, …]}]` — each page whose targets read the file, in page order,
with the targets' 1-based ordinals (the same numbers as the badge). The tooltip reads
`target page: page2 50 m / Target 1 · target page: Matroos 25 m / Targets 1, 2, 3, 4`, and `no target reads this
file yet` when the session is not linked to any target; the alt-encoding note is appended when relevant.

#### 16.4.29 Only the file a session was recorded with is assignable; drag envelope; hover links

Three fixes around mapping chronograph shots:

- **Alternate encodings are not used files.** A session imported from CSV, XLSX and FIT is one dataset
  whose `file` is the file the targets read (here the XLSX). The files list selected only that primary
  file; the CSV/FIT rows are `alt` (dimmed) and clicking them no longer POSTs `/api/chrono-primary` (which
  used to re-read the session and make the alt file primary) and no longer reassigns a target. Their
  click reports *"another encoding of <primary>; the targets read <primary>"* and their tooltip says so,
  while still naming the pages/targets of the session. `li.selected` stays false on them; the Mapping
  list only marks `in-range`/`current` rows when the selected target actually reads that dataset
  (`t.dataset === ds.id`).
- **Moving a target to another session asks first.** Clicking a primary file while the selected target
  reads a different session opens the `askYes` dialog (*"<target> on <page> reads <session>. Point it at
  <new> instead?"*). Cancelling changes nothing, so clicking the files list to inspect tooltips cannot
  silently corrupt which target maps to which session — the cause of the 2nd/3rd set tooltips naming
  Matroos Target 4.
- **Carrying a shot is press-hold-drag with mouse events, not HTML5 drag-and-drop.** The browser's native
  drag from the Mapping list stopped working in the macOS webview once `setDragImage` was involved, so the
  row's `mousedown` starts a held drag: after 5 px of movement `#drag-envelope` — an envelope icon and the
  shot's details (`18 · 2795.8 fps · 09:11:45`) — follows the cursor, the hole under it gets
  `tr.drag-over`, and the shot table scrolls when the pointer nears its edge. Releasing over a hole links
  the shot (`hole 3 now reads shot 18 of 20`), releasing over another Mapping row reorders the session,
  and the click that would follow a drag is suppressed so it does not also pick the shot. A plain click
  (no movement) still toggles the Mapping row as before.
- **Hovering the shot table lights the Mapping record.** `mouseenter`/`mouseleave` on a hole's `shot`,
  `time` and `velocity` cells toggles `.hover` on the Mapping row whose `data-shot` matches the shot the
  hole reads, and each cell's title names `shot N of <chrono file>` (or `no shot (unlinked)` / `no shot`).

#### 16.4.30 Mapping lights the shots the holes read; the Entry is red while saving

- **Mapping highlight is per hole, not a range.** `renderMapping` highlighted `firstShot … firstShot + holes − 1`, so
  after hole 3 of Matroos Target 4 was linked to shot 15 (its `datasetShot = 15`), rows 10, 11 and **12** stayed lit and
  15 did not. It now builds `readSet` from `effectiveShot(t, im)` for each impact: `in-range` is exactly the shots read
  (10, 11, 15), `current` is the last of them, and when the holes are not a contiguous run the header says
  `holes read 10, 11, 15` instead of `–12 of 20`. The slice key also includes the dataset id so switching a target
  between sessions re-aligns the list.
- **The Entry shows unsaved work until an explicit save.** `#entry-label` (and the open row in the Entry list) is
  normal `var(--text)` — white on dark, black on light — and `.dirty` turns it red (`var(--bad)`). A document-level
  `input` listener marks it dirty as soon as anything is typed (selects and textareas included; dialogs and Settings
  excluded), and every `save()` keeps it dirty; it is cleared only by `commitSave()` — **File ▸ Save**, **⌘S** (menu
  accelerator in the window, a `keydown` handler in a browser) or **Save As…** — and by `loadEntry` when another entry
  is opened. `commitFocusedField()` now also dispatches a `change` event when the blur did not fire one, so ⌘S while a
  field is still focused writes the value being typed and not the old one. Edits still go to disk as they happen
  (`save()` PUTs the document); the red mark is the explicit-save state.

#### 16.4.31 Powder make/model; brass case volume beneath brass lot

The Load card's single **powder** field is split into **powder make** and **powder model** (with **powder lot** after them,
like bullet/brass/primer). `LoadRef` carries `powderMake`/`powderModel`; an older record or a load file that only has
`propellant` ("Vihtavuori N555") is read by `powderParts()` in JS (first word = make, the rest = model) and by
`LoadRef.PowderName()` in Go (used by the report and the export file name), and the first edit rewrites it as the two
fields and drops `propellant`. Reading a load file clears the split fields so the file's string splits again.

**case volume** moved from beside charge to immediately after **brass lot**, and is labelled **brass case volume** in
the card and the report (`load.caseVolume_ml` unchanged on disk).

#### 16.4.32 Energy and power factor per shot: on hover in the logbook, in the report

The chronograph model already had `energy_J`/`powerFactor` on each shot (Garmin CSV/XLSX fill them) and
`averageEnergy_J`/`averagePowerFactor` in the summary, but nothing showed them. `energyAndPower(shot, v, massGr)`
in `httpserver` resolves both for a shot: the file's own figures win; otherwise, when the velocity and the target's
`projectileMass_gr` are known, it computes **energy** `½·m·v²` (1 gr = 6.479891e-5 kg) and **power factor**
`mass (gr) × velocity (fps) / 1000` (fps = m/s ÷ 0.3048).

- **Logbook:** `ShotView` carries `energy_J` and `powerFactor` from `derive()` (for a linked shot or a typed velocity).
  The bottom-right shot table keeps its compact columns; **hovering a shot record** shows `#shot-pop` — a small
  floating card with the shot number, velocity and time, then `energy 3105 J · power factor 389.4` (energy in the
  chosen unit, PF to one decimal; `no energy / power factor …` when there is neither mass nor a file value). It hides
  on leaving the row, scrolling or resizing; it is `pointer-events: none` so it never blocks editing.
- **Report:** the Measurements shot table gains **energy [unit]** and **PF** columns beside velocity (`3105`, `389`),
  using the same helper; the report stays 9 sheets.

#### 16.4.33 G1 / G7 BC row, bullet length, and the rest of a ChamberSim load file

The Load card keeps **bullet lot** as it was and gains, between **bullet mass** and **powder make**:

- **G1 / G7 BC** — one row whose control is two equal number boxes either side of a `/` (`dd.bc-row`: G1 left, G7
  right, each `flex: 1 1 0` and centred; 4-decimal display), stored as `load.g1BC` / `load.g7BC`;
- **bullet length** — a measured length row with the target's unit picker, stored as `load.bulletLength_mm`.

Both come from a ChamberSim `.csrload`: `loadfile.Info` now maps `projectile/g1bc`, `projectile/g7bc` and
`projectile/glen`, and `chooseLoad` copies them onto the target's load. Since the file exposes more than the card shows,
the importer also keeps `casevol` → `caseVolume_ml`, `caselen` → `caseLength_mm`, `gun/xe` → `barrelLength_mm`,
`gun/twistlen` → `twistLength_mm`, `projectile/gdepth` → `seatingDepth_mm`, `gtailh`/`gTailDiaA`/`gTailDiaB`/`gTailType` →
`bulletTail_mm`/`bulletTailDiaA_mm`/`bulletTailDiaB_mm`/`bulletTailType`, `gUBCS`/`gmaterial`, and `lotid` for the
projectile and propellant (`bulletLot`/`powderLot`). Reading a new load file clears these derived keys when the new file
does not carry them. The report's load table prints bullet length, G1 BC and G7 BC when present.

Tests: `TestReadChamberSimLoadDetails` (an inline `.csrload` with every mapped field) and
`TestReadRealChamberSimLoad` (the repository's `loads/300prc_1.csrload`: G1 0.878, G7 0.442, length 47.2 mm,
case volume 6.34 ml).

#### 16.4.34 Speed at target from the G1/G7 BC and the day's air

Now that a load carries **G7BC/G1BC** (from a ChamberSim `.csrload` or typed in the `G1 / G7 BC` row) the hover card gains
**speed at target**. `trajectory.go` (package httpserver):

- `chosenBC(load)` picks **G7** when present and >0, else **G1**; with neither there is no calculation.
- `conditionsFor(entry.conditions)` computes the air density relative to the ICAO standard (1.225 kg/m³) from
  temperature, pressure and humidity — `airDensity`: moist-air `p / (R·T_v)` with Tetens vapour pressure; missing
  conditions fall back to 15 °C, 1013.25 hPa, dry — and the speed of sound `sqrt(γ·R·T)` in ft/s.
- `speedAtTarget(vMps, distanceM, bc, model, conditions)` integrates a point-mass over the page distance with RK4
  (1 ms steps, clamped to the remaining distance) using the standard G1/G7 CD-vs-Mach tables (BRL, via JBM), with
  deceleration `2.08551e-4 · densityRatio · CD(Mach)/BC · v²` in ft/s² (the coefficient is 0.08772 × standard air
  density in slugs/ft³). The speed is the magnitude along the line of sight: drop, crosswind and inclination don't
  change drag distance materially at small-arms ranges.
- `targetVelocity(target, distanceM, v, conditions)` returns the retained speed and the model used. `derive` puts them
  on each `ShotView` as `targetVelocity_mps` / `bcModel`; the report uses the same helper.

The hover card's body is three lines: `energy 3105 J`, `power factor 389.4`, `at target 2593.8 fps (G7)` (or
`at target — (needs G1 or G7 BC)` when no coefficient is present), each formatted in the chosen unit for that
quantity; and the Measurements shot table gains an **at target [fps]** column. Checked on the real 300 PRC data (250 gr, 2649.2 fps, 50 m, 20 °C, 1008 hPa): G7 790.6 m/s /
2593.8 fps, and the 0.878 G1 vs 0.442 G7 coefficients agree within 0.1 m/s at 50 m (790.3 m/s both).

Tests in `trajectory_test.go`: standard air density 1.225 kg/m³, 50 m loss, G1/G7 agreement, thinner air retaining more
speed, and `chosenBC` (G7 preferred, G1 fallback, nil without coefficients).

#### 16.4.35 Rifle library: rifles.json, CRUD dialog, copy into the Load card

A first version of the rifle library:

- **Storage:** `logbook/rifles.json` beside `config.json`/`index.json` (`format: 1`, `rifles: [...]`), and rifle pictures in
  `logbook/photos/`. `store/rifles.go` reads/writes that file directly (`LoadRifles`, `SaveRifle`, `DeleteRifle`,
  `SaveRiflePhoto`, `RiflePhotoPath`) with unique temp files and atomic renames; `SaveRifle` assigns `created_at` on
  insert and preserves it on update. `internal/httpserver/server.go` exposes the window page's own internal handlers
  (`/api/rifles`, `/api/rifles/<id>` PUT/DELETE, `/api/rifle-photo`, `/api/rifle-photo-path`, `/rifle-photo/<name>`), the
  same UI-to-program channel every screen already uses (the Go process is the only thing that writes app files).
- **Model (`model.Rifle`):** name, make, model, caliber, bullet diameter, action make/model/serial, barrel
  make/length/twist rate/twist direction/grooves/serial, trigger make/model/weight, scope make/model/height, suppressor
  make/model, brake make/model, gun license number/issue date, notes, photo, created_at, and per-quantity `units`
  overrides. Numeric measurements live in SI base units in memory; the dialog shows the config default (not the
  entry's) and each quantity has a unit select storing a per-rifle override.
- **Dialog:** `#rifles-dialog` opened by **File ▸ Rifles…** (`menu.go` emits `rifles`), the browser Rifles button, the Load
  card's *Manage rifles…* option, or the gun link. Left: list sorted by name with **+ / −**; right: tabs **Rifle** (photo,
  identity, action/barrel), **Trigger, Sights & Muzzle**, **Registration** (serials, licence, created, notes). Fields are
  labelled `unit-row`s with `rifle-measure` number+unit controls. Save PUTs every dirty rifle (or the selected one),
  updates `state.rifles`, and rerenders results; Close with dirty rifles opens the discard question; Delete confirms and
  then DELETEs.
- **Load card:** the first row is a rifle `<select>` (options sorted by name, plus *Manage rifles…*); selecting one copies
  gun id/name, caliber, bullet diameter, `load.barrelLength_mm` and `load.twistLength_mm` into the entry's target and
  saves. The `gun` row is a clickable `.gun-link` showing the linked profile's name (or the copied name if the profile is
  gone) and opening the dialog focused on that rifle. Because the copy is into logbook.json, editing caliber/diameter in
  the card afterwards changes the entry only; deleting the rifle leaves entries intact.
- **Photo:** browser uploads POST multipart to `/api/rifle-photo`; the window uses `PickFile` + `/api/rifle-photo-path`.
  Both store under `photos/` and return `photos/<name>`, shown from `/rifle-photo/<name>`; Remove clears the field.
- **Tests:** `store/rifles_test.go` covers empty library, created_at preservation, update/delete, root location,
  photo saving/path/refusals. The UI was exercised end to end (new rifle fields, save to rifles.json, photo upload,
  unit override, pick in Load card, modified copy, gun link, delete leaving the entry snapshot).

#### 16.4.36 Rifle contour/chassis/reticle, modified_at, entry timestamps, date/time formats, Load layout

- **Rifles:** `barrelContour` under `barrelGrooves`; `chassisMake`/`chassisModel` under it; `scopeReticle` under
  `scopeModel`. `SaveRifle` stamps `modified_at` on every save (new rifles get `created_at` and `modified_at`
  equal); existing `created_at` is preserved. The Registration tab shows both timestamps via `fmtStamp`.
- **Entry timestamps:** `model.Document` gained `created_at`/`modified_at`. `Store.Create` sets both; `Store.Save`
  sets `modified_at` to now and keeps the on-disk `created_at` when the incoming document has none (stale page copy
  or old entry), setting it on first save of an old entry. The PUT response updates the page's `state.doc`
  timestamps without replacing other fields.
- **Date/time formats:** config `dateFormat` (`dd/mm/yyyy` default, or `mm/dd/yyyy`) and `timeFormat` (`24h` default,
  or `12h`), validated in `config.Load`, exposed in Settings ▸ Behaviour. JS `fmtDate`/`parseDateValue`,
  `fmtTime`/`parseClock`, `fmtStamp`; used in the entry list, entry label, Entry card date (formatted and editable
  back), Mapping list, drag envelope, hover card, editable time cells (12h values parsed back to `HH:MM:SS`),
  rifle created/modified, and Settings save refreshes the entry list. Report `dateText`/`clockText` use the
  same settings for the title, the Entry date row and the shot-table chronograph times.
- **Load card layout:** the `select.rifle-select` override (`flex: 1 1 auto; width: 100%; max-width: none;
  text-align: left; padding: 4px 6px`) fixes it being capped by `.card dd select { max-width:110px }` and the
  62 px unit-picker rule: it now fills the control column (250 px, aligned with the entries' left edge) and
  `#card-load h3 { margin-bottom: 12px }` adds space between `LOAD · TARGET n` and the rifle row.
- **Tests:** `TestEntryTimestamps` (`store`) covers created_at preservation and modified_at on entry save;
  `TestRifleLibraryRoundTrip` checks modified_at is set.

#### 16.4.37 Rifle shot counter, Report tab and dedicated rifle print; per-field units; bootstrap; Makefile

- **Rifle shoot history (cached).** `model.Rifle` carries `shotCount`, `shotCountUpdatedAt` and `shotUsage`
  (`entryId`, `dir`, `date`, `location`, `shots`). `Store.UpdateRifleUsage(id, reset)` reads `index.json` (falling back
  to `data/` folders if no usable index), loads each `logbook.json`, and counts **only counted (not ignored) holes** on targets whose `gun.id`
  matches the rifle; entries with no counted holes are skipped. `reset=false` (Update) merges only entries not already in
  `shotUsage` by entry id/dir; `reset=true` (Count (reset)) clears and rescans all. Rows are sorted by date/dir, the
  total and updated timestamp are written directly to `rifles.json` (the profile's `modified_at` is not changed by a
  recount). Handler: `POST /api/rifle-count/<id>` with `{reset}` returning `{rifles, rifle}`.
- **Report tab.** `#rifles-dialog` has a fourth tab **Report**: Update / Count (reset) / **Print rifle report**
  buttons, the summary `shots N of M entries · updated …`, a table of date / location / shots and a Total shots
  footer. Buttons save dirty edits first where needed.
- **Dedicated rifle print.** `#rifle-print-view > #rifle-print-pane.rdoc` holds the printable sheet (rifle fields in
  their chosen units, dates in the chosen format, photo if present, a top summary line **Total shots · Entries**, and
  the shoot history listed newest date first, oldest last — no bottom total row — plus the updated note). `Print rifle
  report` fills it, sets `@page { size: <Settings ▸ Report>; margin: 12mm }` in `#rifle-print-style`, waits for the
  photo, adds `body.printing-rifle` and calls Wails `Print()` (or `window.print()` in a browser). The print CSS hides
  every body child except `#rifle-print-view` and shows it; `showView()` / the entry report's Print clear the class.
- **Per-field units.** `target.units` and `rifle.units` are now keyed by field (`neckTension`, `shoulder`,
  `bulletLength`, `barrelLength_mm`, `twistRate_mm`, …) instead of sharing `length`: changing neck tension's unit no
  longer changes shoulder/bullet length, and changing barrel length no longer drags twist rate/scope height. Older
  `length` overrides migrate onto the fields that shared them (JS `migrateTargetUnits`/`migrateRifleUnits`, report
  `fieldUnit` fallback), so old records keep their display and individual changes stay individual. The rifle form's
  gun license issue date and expiry date are formatted text fields using `fmtDate`/`parseDateValue` now.
- **Dialog height + resize.** `#rifles-dialog` is taller (`min(790px, 94vh)`) and has a bottom-right
  `.resize-handle` (`#rifles-resize`) that drags its width/height (min 640×420, clamped to the window).
- **Bootstrap.** `Store.Ensure()` creates the root, `data/`, `photos/`, `rifles.json` (empty library) and
  `index.json` (`[]`) when missing; called after `config.Ensure` in the window `main.go` and `cmd/shooterslog serve`.
- **Makefile and names.** `Makefile` has `arm64` (darwin/arm64), `linux` (linux/amd64), `win` (windows/amd64) and
  `run` (build arm64 then `./run.sh`). `wails.json` name/outputfilename is `shooterslog`; binaries are
  `shooterslog.app/Contents/MacOS/shooterslog`, `shooterslog` (Linux), `shooterslog.exe` (Windows); `run.sh` is a minimal launcher
  (no build) that execs the macOS/Linux binary and tells Windows users to run `shooterslog.exe`; `cmd/logbook` is
  `cmd/shooterslog`.
- **Tests:** `TestRifleUsageUpdateAndReset` (incremental vs reset, only matching-rifle targets, totals, timestamp) and
  `TestEnsureBootstrap` in `store/rifles_test.go`.

#### 16.4.38 Picatinny rail/angle and scope mount fields on the rifle

`model.Rifle` gained `picatinnyRailMake`, `picatinnyAngle_moa` (shown under **action model** in the Rifle tab as a
numeric entry with a fixed **MOA** label beside it — no unit picker, always MOA), and `scopeMountMake`,
`scopeMountModel`, `scopeMountHeight_mm` (in **Trigger, Sights & Muzzle**, under scope height; the height uses the
length unit picker with its own per-field override key `scopeMountHeight_mm`). All are included in the Report tab's
**Print rifle report** when filled (`picatinny angle` prints as `20 MOA`, mount height in the rifle's chosen unit).

#### 16.4.39 Rifle photos tab, scope/zero-range fields and small photo thumbnail

- **Photos tab.** `Rifle.Photos []string` holds additional photos (`photos` in `rifles.json`); the **Photos** tab adds
  them with the same upload path as the primary (`/api/rifle-photo` or `/api/rifle-photo-path` → root `photos/`),
  shows a thumbnail gallery with Remove per photo, and leaves the primary photo on the **Rifle** tab as a larger preview
  (up to 360×220 px). `state.riflePhotoMode` chooses whether the
  hidden picker sets `photo` (primary) or appends to `photos`. Imports keep the photo's own file name (cleaned for
  the filesystem): adding the same picture again returns the existing path and attaches nothing twice, while a
  different picture with the same name is refused with a collision message instead of being silently renamed.
  `SaveRifle` also deletes the picture files a saved rifle no longer references from its `photos/` folder.
- **Zero range.** On the Rifle tab after bullet diameter: `ZeroRangeM` (stored in metres, `zeroRange_m`) with a
  `m`/`yd` dropdown (`zeroRangeUnit`); changing the unit re-displays the same distance converted.
- **Scope / mount fields.** Under the reticle: scope tube diam (`scopeTubeDiam_mm`, diameter unit picker), **scope
  sight height** (renamed label of `scopeHeightMm`), scope units (`scopeUnits`: `moa` or `mrad`). Under scope mount
  height: scope mount tube diam (`scopeMountTubeDiam_mm`) and scope mount cant (`scopeMountCant_moa`, fixed `MOA`
  label). All appear in the Report tab's **Print rifle report** when filled (`scope mount cant` prints `20 MOA`, zero
  range prints `100 yd` or `… m`).

#### 16.4.40 Clickable (i) field hints

The field helpers in the rifle dialog (`row`, `text`, `intNum`, `sel`, `num`, `numFixed`) take an optional `hintKey`;
when that key exists in `RIFLE_HINTS`, the label gets a small circular **i** button (`.info-btn`). Clicking it opens a
popover (`#hint-pop`, kept inside `#rifles-dialog` so it sits in the modal's top layer) next to the button with the
hint text; clicking it again, clicking elsewhere, pressing Escape, scrolling, switching tabs or closing the dialog
closes it. More hints are added simply by adding a `key: 'text'` entry to `RIFLE_HINTS` and passing the key when the
field is built. First hint, on **scope sight height** (`scopeHeight_mm`):

> A 39 mm (1.54 in) mount height means the centerline of your scope sits 39 mm (1.54 in) above the top of the
> Picatinny rail. Your actual sight height above bore (center of the bore to center of the scope) depends on your
> rifle's rail-to-bore distance:

#### 16.4.41 Multiple rifle photos, favourite primary, more hints

- **Multiple upload.** The Photos tab's **Add photo…** uses `App.PickFiles` (`OpenMultipleFilesDialog`) in the window and
  the hidden `#rifle-photo-file` with `multiple` in a browser; every chosen file uploads through
  `/api/rifle-photo` / `/api/rifle-photo-path` and is appended to `photos`. The primary photo picker stays single.
- **Favourite as primary.** The Photos tab gallery now lists the primary (`★ primary`) plus every extra (`☆ Make primary`);
  `setPrimaryRiflePhoto(photo)` makes that photo `r.photo`, moves the old primary into `r.photos` and re-renders, so
  the Rifle tab (and printed report) shows the chosen favourite. `removeRiflePhoto` removes any photo and promotes the
  first remaining extra when the primary is removed.
- **Hints.** `RIFLE_HINTS.scopeUnits` (the MOA/MRAD explainer, bullets on separate lines) is attached to **scope units**;
  `RIFLE_HINTS.scopeMountCant_moa` (intentional tilt vs accidental side tilt, how/why/common values/watch-out) is
  attached to **scope mount cant**. The hint popover scrolls when long (`max-height: min(76vh, 520px)`).

#### 16.4.42 Load files copied into the entry; rifle tabs split; photo overlays

- **Load file local copy.** `Store.ImportLoadFile(dir, pageLabel, targetLabel, sourcePath)` copies a chosen load file into
  the entry at `data/<entry>/loads/<target page>/<target>/<file>` (safe folder names) and returns the path relative to
  the entry. `POST /api/load/import/<entry>` `{path, place, target}` does the copy and reads the local copy with
  `loadfile.Read`, returning `Info` with `path` set to that relative path; `.csrload`/`.grtload`/`.dat`/`.slload`
  files that cannot be parsed are refused and the copied file removed, while a file with an unknown extension is still
  copied and returns a minimal `{source:"other", path}`. `chooseLoad` uses this endpoint;
  `t.load.path` is now the local relative path (`loads/page1 50 m/Target 1/300prc_1.csrload`), the report prints it, and
  `/api/open` resolves a relative path with `Store.Abs(req.Dir, req.Path)` before launching ChamberSim (the page sends
  `dir`). Copying is atomic via a temp file; re-importing the local copy itself is a no-op. Tests:
  `TestImportLoadFile`.
- **Rifle tabs.** Order is **Rifle · Barrel & Action · Trigger, Sights & Muzzle · Registration · Photos · Report**.
  Action make/model, picatinny rail make/angle and the barrel fields (make, length, twist rate/direction, grooves,
  contour) moved to **Barrel & Action**; chassis stays on the Rifle tab. Primary photo on the Rifle tab is a preview
  only (no upload/remove buttons; clicking it opens the Photos tab). Photos sits between Registration and Report.
- **Photos tab.** The gallery shows every photo as a thumbnail with a star overlaid top-right (`★` primary, `☆` click
  makes it primary via `setPrimaryRiflePhoto`, swapping the old primary into extras) and a small `−` overlaid
  bottom-right (`removeRiflePhoto`; removing the primary promotes the first extra). **Add photo…** uploads several files
  at once; if no primary exists yet, the first upload becomes the primary. The old text buttons/labels are gone.
- **Tests/UI:** `TestImportLoadFile` covers copy path, content isolation and idempotent re-import; the browser run verified
  the stored relative path + local bytes + report path, new tab order, moved fields, multi-upload, star swap and minus
  removal.

#### 16.4.43 Deployment packages in deploy/

`make deploy` (`arm64 linux win` + `packaging/package.sh`) writes the self-deployment packages:

- **Packaging:** `packaging/package.sh` stages each built binary (`app/build/bin/shooterslog.app`,
  `shooterslog.exe`, `shooterslog`), copies `License.md`, `logbook.md`, `README.md` and a clean default
  `config.json` (from `cmd/shooterslog defaults` → `config.Default()`, `root "."`, empty `loads.roots`), writes
  an unpacked folder and a zip with **no top-level folder** under `logbook/deploy/`, plus `deploy/README.md`
  and `SHA256SUMS`. Zips preserve Unix permissions (app binary, `.app` bundle, Linux executable) and unzip
  to the archive root.
- **Linux build on macOS:** Wails does not cross-compile Linux; `make linux` uses Docker there.
  `packaging/Dockerfile.linux` is `golang:1.26-bookworm` with `build-essential pkg-config libgtk-3-dev
  libwebkit2gtk-4.0-dev` and Wails v2.17.2, built/run as `linux/amd64` (Rosetta/QEMU on Apple silicon) with
  the app mounted at `/src`; `wails build -s -m -skipbindings -platform linux/amd64`. Windows cross-builds
  directly from macOS (`wails build -platform windows/amd64`); macOS builds `arm64` and packages
  `shooterslog.app`. On Linux `make linux` runs natively.
- **Self-deploy:** copy the platform zip into the desired root folder, extract there, double-click the app.
  `defaultRoot()` finds the extracted `config.json` beside the executable, and `Store.Ensure`/`config.Ensure`
  bootstrap `index.json`, `rifles.json`, `data/` and `photos/` in that folder (the package already has
  `config.json` and the docs). `deploy/` is git-ignored.

#### 16.4.44 Neck wall thickness field and hints on neck tension / neck wall thickness

The Load card gained **neck wall thickness** (`load.neckWallThickness_mm`) directly under **neck tension**. Its unit
picker offers `mm` and `in` (it uses the headspace quantity's choices, with its own per-target override key `neckWall`,
so changing it cannot move headspace or any other field; `fieldUnit`/`unitForTarget` only fall back to the old shared
`length` override from older records). The Report load table prints `neck wall thickness` right after `neck tension`
using that field's unit.

Both labels carry a clickable **(i)** (the generic hint popover works in the Load card as well as the rifle dialog;
`hintEl()` now attaches the popover to `body` when no modal dialog is open, and a short scroll guard avoids an
auto-scroll from the click hiding it immediately):

- **neck wall thickness** — turning neck brass, wall thickness, loaded neck diameter/OBM, neck clearance, ball
  micrometer (the Neck tension bullet is left out here as requested);
- **neck tension** — the interference fit description, what a mandrel does, "What Neck Tension Actually Does"
  (how it's measured, tension vs seating force, why consistency matters).

#### 16.4.45 Load labels: ogive and case headspace, with hints

- The ogive row now carries the **ogive** label in the Load card and report (model key stays `headspace_mm`; unit key
  stays `headspace`), and the old shoulder label is now **case headspace** (model key stays `shoulder_mm`; unit key
  stays `shoulder`).
- Both rows now have a clickable **(i)** hint: **ogive** explains the ogive curve, CBTO/STO, bullet-only comparator
  checks, curve radius and why ogive measurement matters; **case headspace** explains base-to-shoulder/datum
  measurement, fire-forming, shoulder bumping too little/too much and the Goldilocks zone.

#### 16.4.46 Bullet G1/G7 BC label and COAL hint

The Load row label `G1 / G7 BC` is now **`bullet G1/G7 BC`**, with a clickable **(i)** hint explaining ballistic
coefficient and how the G1 and G7 reference drag models differ (G1 flat-base baseline vs G7 boat-tail match bullets,
why their numbers differ). **COAL** gained a clickable **(i)** hint covering Cartridge Overall Length, magazine/feeding
fit, chamber pressure/safety and load-data reference.

#### 16.4.47 Load field order and powder charge

The Load card order is now: … bullet model · bullet mass · bullet G1/G7 BC · bullet length · **bullet lot** · powder
make · powder model · **powder charge** · **powder lot** · COAL · **ogive** · **case headspace** · neck tension ·
neck wall thickness · brass make · brass case volume · **brass lot** · primer make · primer model · primer lot · …
Specifically: bullet lot moved directly above powder make; powder lot moved above COAL; brass lot moved above primer
make; `charge` was renamed **powder charge** (also in the report load table); and case headspace and ogive swapped
order. Field keys on disk are unchanged.

#### 16.4.48 Propellant library, powder fill %, spin and supersonic flight

**Propellant library as a powder picker.** The active propellant source is chosen in
**Settings ▸ Programs ▸ Load data sources** (`auto`, `chambersim`, `grt`, `none`). ChamberSim's
`data/propellants/*.json` is located from its data folder or home (fallback: `../data/propellants`
beside the logbook); GRT's `propellant` table comes from the GRT SQLite database (explicit path,
live DB while GRT runs, or decrypted `.plain.db`). `GET /api/propellants` returns the active source's
records (`mname`, `pname`, `pcd`, `pc`, `Qex`, `Ba`, `k`, …). The Load card's **powder make** and
**powder model** are dropdowns only when that library has records (make filters models; a stored
value not in the library stays selectable; **Custom…** restores free text). Picking a model snapshots
the record into `load.powder` with its source (`ChamberSim library` or `GRT database`); no
ChamberSim process is started and no network is used. A `.csrload`'s `<propellant>` block is now read
in full too (`pcd`, `pc`, `Qex`, `Ba`, `k`, `a0`, `a1`, `z1`, `z2`, `eta`, `pt`, `tcc`, `tch`) and
copied on Load import.

**Powder fill % above load source** `LoadRef` stores the derived percentage as
`powderFill_percent` (two decimals, omitted when the inputs cannot compute it), refreshed by the page
before every save and on entry load; the rest is derived in the page:
`powder volume (mL) = charge_gr × 64.79891 / pcd_kg_m3`; the available volume is the user's brass case volume
(`load.caseVolume_ml`) less the bullet volume seated inside the case; `fill % = powder volume / available × 100`.
Seating depth is `caseLength_mm + bulletLength_mm − coal_mm` (fallback `seatingDepth_mm`/`gdepth`); the seated
bullet volume accounts for a boat-tail frustum or hollow-base cavity, the full-diameter shank, and — when the
ogive comparator reading (`headspace_mm`, CBTO) locates where the ogive begins — any tangent-ogive nose that reaches
into the case. >100% shows `… (C)` in red, otherwise `… free`; the unit dropdown switches the amount between ml and gr. Hovering shows the inputs (`powder … mL of … mL available (case … − bullet …, seated … mm …)`,
including whether the ogive was reached).

**Per-shot hover card and Chronograph card.** Alongside energy, power factor and speed at target, the hover card
shows `time to target` (drag-integrated over the page's distance with a G7/G1 BC, constant speed without),
`supersonic→transonic (Mach 1) <distance> (<time>)` (drag integration from the muzzle to the local sound speed; no BC
gives a note; already subsonic is shown at the muzzle) and muzzle spin `rpm = v × 60 / (twist_mm / 1000)` from
`twistLength_mm`. The Chronograph card adds the averages of time to target, supersonic distance/time and spin over the
shots the target uses. Tests cover powder snapshot import (`loadfile`), propellant library discovery/loading
(`loads_test.go`), flight time, spin and Mach 1 integration (`trajectory_test.go`) and derived shot fields
(`derive_test.go`).

#### 16.4.49 Overlay value selection per target; gun link alignment

The two overlay cards' rows are now selectable: **Settings ▸ Overlay** has tick boxes under
**Group** and **Chronograph** (defaults `overlay.group` = `es, wh, mr, poi, cep`, `overlay.chrono` =
`shots, average, sd, sdPop, spread` in `config.json`), with a clickable **(i)** beside each heading
listing every value and its meaning. Right-clicking the Group or Chronograph box on the right (or
the overlay box on the page) opens the same list for the current target; saving writes
`target.overlay` to the entry's `logbook.json`, including an explicit empty list; **Use defaults**
removes the override. The Go renderer (`GroupRowsFor`/`ChronoRowsFor`) and the page's canvas both
filter rows in canonical order and size each box from its selected row count, so exports, reports and
the page agree. The Load card's **gun** link now lines up on the left edge of the entry fields above
and below instead of being right-aligned. Tests cover config defaults/partial overlay settings and
row selection/override (`render_test.go`).

#### 16.4.50 Page rotation, per-card overlay ticks, more overlay rows, File ▸ Export

- **Rotate left 90°** sits on the toolbar where Overlay used to be (`btn-rotate-left`); **Export** moved to
  **Tools ▸ Export ▸ Overlay** (menu action `export-overlay`). `POST /api/place-rotate/<entry>` decodes the page photo,
  rotates its pixels 90° left, turns the stored reference points and aim in the image, hole offsets `(x_mm, y_mm)`
  to `(-y_mm, x_mm)`, and placement fractions `(fx, fy)` to `(fy, 1-fx)`, then saves the entry. The page reloads the
  rotated photo and refits the view.
- **Per-card overlay ticks**: the Group and Chronograph headings in the right panel carry a tick box; ticked shows
  that box on the target page (draggable, pinned at its stored panel placement), unticked hides it. Stored per target
  as `target.overlayShow` in `logbook.json`; an older record without the map shows both boxes. The toolbar Overlay
  button and its global `state.showCard` are gone.
- **More overlay rows**: Group can also tick `holes` and `ATZ`; Chronograph can also tick `time to target`,
  `supersonic→transonic` and `spin`, averaged over the target's shots like the right-hand Chronograph card. The Go
  renderer takes the averages as `render.ChronoExtra` (computed from `derive` in export/report) and dynamically shifts
  the value column for long labels in both Go and canvas.
- **Hints**: the Group hint now explains ATZ (and holes); both Group and Chronograph hints end with a new line
  `Right click to select/deselect which fields to include in the overlay box`; the right-click chooser hint drops the
  “Saved in this… Settings…” tail.
- **Wheel zoom** is unticked by default; **Settings ▸ Behaviour ▸ Wheel zoom by default** stores `wheelZoom` in
  `config.json` (default false) and ticking the toolbar box updates that setting (never `logbook.json`).
- Tests cover left rotation of pixels and page coordinates (`rotate_test.go`), wheel-zoom config persistence, and
  ATZ/flight rows with per-card visibility (`render_test.go`).

#### 16.4.51 Overlay labels, filtered card/report display

- Group's mean-radius label is `MR` everywhere; the Group `holes` row is labelled `shots` (matching
  Chronograph); Chronograph's two SD labels are lowercase (`sd (n−1)`, `sd (n)`); the overlay labels
  `time to target` / `supersonic→transonic` are shortened to `tof` / `s-t-s`, with the hint spelling
  them out (`tof (time to target)`, `s-t-s (supersonic→transonic)`).
- The right-hand Group and Chronograph cards now render only the rows selected for the target (by
  Settings default or right-click override) — the same rows as its overlay box — and the report's
  measurement tables follow the same selection. Unselected values remain untouched in `logbook.json`;
  only the display is filtered.

#### 16.4.52 Steel / plate targets and the Target/Plates rename

The top **Target** concept (singular/plural in the sidebar); under it are **Target Pages** on paper
and **Plates** on steel. (Originally the paper aims were called Targets here; they are now Target
Pages so the paper and steel branches read differently.) A target has a `kind`: **paper** (the photograph,
reference/scale/aim geometry and group statistics) or **steel** (no photo, no geometry). The Target
`+` asks which kind first; a paper target asks for its photo, while a steel target asks only for its
distance and starts with `Plate 1` ready, so a single entry can mix paper and steel targets.
Each plate is a normal `Target` with its own **Load** card; **copy from…** in the Load heading lists
targets/plates of the current and previous targets (grouped by target label) and copies rifle, load
fields and unit overrides.

- **Visual picture.** A steel plate can carry an optional reference picture (plate/range) stored in
  the entry's own `photos/` folder as `photos/steel_<plate-id>.<ext>` via `Target.Visual`
  (`targets[].visual` in logbook.json); the Steel card's **visual** row has **+** / **−** and the
  selected plate's picture is shown fitted in the stage. It is only a visualization: no geometry,
  overlay export or report use. Older page-level `shotPlaces[].visual` files in the root `photos/`
  are moved into the entry `photos/` and attached to the first plate on startup (`Store.Ensure`).
- **Model.** `ShotPlace.Kind` (`paper`/`steel`, `IsSteel()`), and `Impact.Hit bool` for steel shot
  rows (`hit:true`, omitted = miss). Steel targets reuse `Dataset`, `Load`, gun/calibre and `Impacts`;
  each impact is one selected shot of the chosen chronograph session, with `datasetShot` set to that
  shot's number. Nothing is seeded automatically: the user chooses the plate's session and ticks the
  records for it in the Mapping list (all shots of the session are listed with checkboxes, keeping
  hit/ignored for shots that stay selected). `syncSteelTargets` only drops selections whose session or
  shot no longer exists.
- **UI.** New steel plates start with `Plate 1`, no session; select the plate and choose the session by
  clicking a **Chronograph File** in the left sidebar, then tick the shots in **Chronograph
  Mappings**. Each steel plate is a normal `Target` with its own **Load** card (rifle library,
  gun/calibre, load fields/units/powder fill, and **copy from…** on this or a previous Target). The
  **Steel** card shows shots, hits, misses, hit % and the plate's visual picture (not a session
  selector); the shot table has a **HIT / MISS** toggle and a **counted** tick per shot (no coordinates,
  no delete; rows stay tied to their selected chronograph records). The canvas and toolbar are hidden
  on steel pages and replaced by a summary message; there is no overlay or overlay export. The Group
  card is replaced by the Steel summary; the Chronograph card remains.
- **Backend.** `stats`/`derive` skip group geometry for steel (group counts stay zero) while still
  computing velocities/energy/PF/at-target/tof/s-t-s/spin and including hits and misses in the
  velocity session. `export` refuses steel pages (`no overlay to export`). `scanRifleUsage` counts all
  non-ignored steel shots (hits and misses) as rounds fired. The HTML report/RTF/Word export prints
  steel page headings, a shots/hits/misses/hit % summary, the chronograph table and a shot table whose
  `x/y` columns are replaced by **hit**; no overlay picture is embedded.
- **Tests.** `steel_test.go` covers steel derive (`Group.Count == 0`, session count/average including a
  miss), report content (summary/hit/miss, no group/overlay image), RTF conversion and the refused
  overlay export.

#### 16.4.53 Removable-panel grips, Chronograph File(s) and Chronograph Mappings

- Both sidebar dividers (`#resizer-left`, `#resizer-right`) now show **three vertical dots** centred on
  the border — right border of the left panel, left border of the right panel — and remain the drag
  handles that resize the panels (width persisted in localStorage).
- The left sidebar's Chronograph fold is titled **Chronograph File** when one file is present and
  **Chronograph Files** otherwise (zero/multiple). The Mapping fold is renamed **Chronograph
  Mappings**; hints and tooltips use the same name.

#### 16.4.54 Load dropdowns gated by app links, projectile library, label order

- The powder and bullet dropdowns appear only when the **active** source for that library (set in
  Settings ▸ Programs ▸ Load data sources) actually has records. With no readable library
  **powder make/model**, **bullet make/model** and **bullet mass** are plain manual entry fields again.
- ChamberSim's **projectile library** (`data/projectiles/*.json`) is read through
  `GET /api/projectiles` (`BulletLibrary`, `BulletRecord`: `mname`, `pname`, `gdia`, `glen`,
  `gmass`, `g1bc`, `g7bc`, tail fields, material); GRT's projectiles/calibers/propellants can supply
  the same records from its SQLite database or XML exports (§16.4.56). In the Load card, **bullet make** lists manufacturers,
  **bullet model** lists models for that make **filtered by the target's bullet diameter** (`gdia`,
  0.013 mm tolerance for inch conversions/rounding) with each option labelled
  `model · calibre designation · weight` (e.g. `ELD Match Extremely Low Drag Match 26333 · .264 ·
  147 gr`), and **bullet mass** lists the available weights in the target's mass unit (with
  the unit picker); choosing **— no mass —** (or Custom… with 0/blank) clears the mass again.
  When the selected diameter is a cartridge's bore diameter (6.5 mm for 6.5 Creedmoor),
  `GET /api/calibers` supplies the active caliber library's `c_F`/`c_Z` values (ChamberSim JSON,
  GRT XML or GRT SQLite; plus `G1` bullet
  diameter fallback for records without c_Z, e.g. 6 mm Creedmoor = 6.17 mm) and the model filter
  also matches the groove diameter (6.71 mm), so the 6.5 mm bullets appear. `6.5 CM` maps to
  6.5 Creedmoor; calibers absent from the catalogue (e.g. 6.5 PPC, 7mm PPC) can still be driven by
  the selected rifle's `bulletDiameter_mm`, which is imported when the rifle is chosen, or by the
  user choosing make+diameter or make+model. Selecting/editing the caliber also fills the bullet
  diameter from the caliber library. Changing the bullet diameter re-renders the model list.
  Picking a record copies make/model, mass, bullet length, G1/G7 BC and tail fields into the load
  and sets the target's **bullet diameter**; values the record lacks are cleared. Current
  off-library values remain selectable (and stay selected after typing a Custom… make/model/powder
  instead of falling back to the placeholder) and Custom… stays available.
- The Load card label **bullet dia** is now **bullet diameter**, and **bullet make** now precedes
  **bullet diameter** (caliber · bullet make · bullet diameter · bullet model · bullet mass).
- There is no external source library for **brass** or **primers**: ChamberSim's
  `data/physical/primers.json` carries only the nine primer-type start pressures, GRT's database has no
  brass/primer tables, and QuickLoad exposes none here; those fields remain manual entries.

#### 16.4.55 Caliber library drives bullet diameter/options; rifle changes clear old loads

- The **Rifles** dialog's **caliber** field is a dropdown from the active caliber library
  when it has records (current off-library values stay selectable; **Custom…** allows free text;
  without a readable library it remains a manual text field).
  Choosing a caliber also fills the rifle's **bullet diameter** from the library (`c_Z`, or `G1`
  fallback).
- Editing the Load card's **caliber** fills **bullet diameter** from the same library and
  re-renders the bullet options. The option filter resolves the diameter from the target's value
  (bore→groove), else the selected rifle's `bulletDiameter_mm`, else the target caliber's library
  diameter; when none resolves, all models for the make are listed so selecting make→model fills
  diameter/weight, or selecting make+diameter filters models and weights.
- Aliases map `6.5 CM` to `6.5 Creedmoor` and `6 cm`/`6mm CM` to `6 mm Creedmoor`; `G1` is carried
  in `/api/calibers` as the fallback bullet diameter for records without `c_Z` (6 mm Creedmoor =
  6.17 mm). 6.5 PPC and 7mm PPC are not in ChamberSim's catalogue, so they rely on the selected
  rifle's diameter or manual make/diameter/model selection.
- Changing the Load card's **rifle** dropdown to a rifle of a **different caliber** clears the
  fields below it — bullet, powder, brass, primer, lots, COAL/headspace, load source and any
  `Load…` file pointer — after a confirmation when load data exists, then copies the new rifle's
  caliber, bullet diameter and barrel length/twist (stale old rifle barrel/twist are removed).
  Switching rifles of the same caliber preserves the load. Caliber names are compared canonically
  through the caliber library/aliases.
- **Bullet mass can now be zeroed**: the library dropdown has **— no mass —** to clear it, Custom…
  accepts 0 or blank to clear, and the manual number field clears on 0/blank.
- Loading a `.csrload`/`.grtload` now sets the target's `caliber` to the file's cartridge whenever
  the file names one (previously only when the field was empty), so a loaded load and the target
  caliber stay consistent and a later rifle change compares against the loaded cartridge.
- **Rifle change three-way choice:** the old yes/no confirmation is replaced by a dialog with
  **Keep load and switch**, **Clear load and switch** and **Cancel** (Keep focused by default).
  Custom/unrecognised calibers warn and default to keeping the fields; matching canonical
  cartridges preserve the load and refresh only diameter/barrel/twist. The dialog explains when
  two cartridges only share a bullet diameter (e.g. `.308` vs `300 PRC`).
- **Load card caliber dropdown:** when the active caliber library has records, **caliber** in the
  Load card is a dropdown like the one in Rifles; choosing a caliber fills the target bullet
  diameter from the library and applies the same Keep/Clear/Cancel rule when load data exists.
  Changing to another cartridge unlinks a rifle of the old cartridge. Without a readable library,
  caliber remains plain manual text and no auto-fill occurs.
- **Load file vs linked rifle:** choosing `Load…` while a rifle is linked now previews the file's
  cartridge first; if it differs, **Keep rifle** cancels the import without copying the file,
  **Switch to &lt;matching rifle&gt;** links a matching profile, or **Unlink rifle &amp; import**
  imports the file without the rifle link.
- **Rifle dialog layout fix:** selecting a caliber no longer rebuilds the whole rifle form while
  the native select is still closing; the bullet diameter input is updated in place, and the
  rifle-pane grid/select widths are constrained (`min-width:0`, `max-width:100%`) so the fields
  no longer stretch to the right until the next save.
- **New targets/plates start empty:** the hard-coded `bulletDiameter_mm: 7.82` default in
  `newTarget()` is removed; a fresh target/plate shows a blank bullet diameter until a rifle or a
  caliber is chosen. Choosing a rifle fills caliber and bullet diameter; choosing a caliber from
  the library fills bullet diameter even if a value was already entered. Zero/blank diameters
  display blank rather than `0`.
- **Distance prompt validation:** adding a target/plate asks for the distance in a loop — a
  non-numeric or non-positive entry shows an **Invalid distance** error with an OK button and then
  reopens the distance entry (retaining the typed text for correction) instead of silently
  cancelling the new target.
- **Rifle row, no separate gun row:** when a rifle is linked, the **gun** row is no longer shown.
  The **rifle** label is a link to the rifle's profile, with a **↗** button beside the dropdown
  doing the same and **×** to unlink the profile (keeping the copied caliber/diameter/load values,
  with the former rifle name then shown as a plain unlinked **gun** row). A target with no linked
  rifle and no gun name shows no gun row at all. **Manage rifles…** stays in the rifle dropdown.
- **Sidebar sections share available height:** the fixed `max-height: 168px` caps on the sidebar
  lists are gone. The panel is a flex column; `fitSidebar()` water-fills the open folds — short
  lists keep their natural height, taller lists take the remaining height and scroll inside only
  when their rows no longer fit. Collapsing a fold hands its space to the others; expanding a fold
  takes space back and adds scroll bars as required. Fit is re-run after lists render, on fold
  toggles and on window resize.
- **Multi-file assignments (`Impact.Dataset`):** `model.Impact` gained `dataset` (`json:"dataset,omitempty"`).
  `impactDatasetID(t, im)` resolves a reading's session as the impact's own `dataset`, else the
  target's `dataset` (default paper range). `derive`, `stats`, `impactShot`, report file headings and
  `/api/chrono-files` target usage all resolve per impact, so a single target/plate can read shots
  from several chronograph sessions; `store.RepointTargets` repoints impact datasets when sessions
  fold. Tests cover a target with holes on two datasets (`TestImpactReadsItsOwnDataset`) and
  repointing folded session ids on impacts (`TestFoldSessions`).
- **Chronograph Files are a mapping source, not a hard target tie:** clicking a file now sets a
  transient per-target `state.mappingDs` and the Mappings list shows that session's shots; it no
  longer clears a steel plate or asks to change a paper target's session. Empty paper targets take
  the clicked file as their default `firstShot` slice; targets with holes keep their default slice
  and can link individual holes from other files by dragging a row (or choosing a shot in Mark
  impact mode), storing `impact.dataset`. `activeDatasetFor(t)` chooses the clicked session, else
  the target default, else the first dataset on its impacts.
- **Steel plates mix files:** `setSteelSelectedShots(t, dsId, selected)` rebuilds only that
  session's rows on the plate (`{..., dataset: dsId, datasetShot: n}`), preserving rows and
  hit/ignored flags from other sessions and renumbering `n`. Ticking/unticking updates the list
  immediately so a freed record is available again before the save round-trip.
- **Ownership is per `(dataset, shot)`:** `shotOwnersMap` filters each impact by its own
  `impactDatasetId`; same shot number in different files is independent. Paper mapping lists and
  drags check the active dataset. `syncSteelTargets` now cleans per-impact references when a
  session disappears, migrates old steel `target.dataset` onto the plate's impacts once, and stops
  steel targets carrying a default dataset. The steel card hint points at the Chronograph File list
  and mentions switching files.
- **Mapping list scroll and drag clarity:** clicking/selecting a target or plate (or switching its
  Chronograph File) scrolls the mapping list to the first record selected for that target/plate;
  ticking/unticking keeps the current scroll position. Clicking a Chronograph File now forces this
  re-alignment even if that file was already the active one (`state.mappingKey` reset), and
  `fitSidebar()` now saves/restores each sidebar list's `scrollTop` around clearing `max-height`
  (which previously clamped the mapping list back to the top right after the scroll). Steel
  mapping records are ticked by clicking anywhere on the record row; the `☐`/`☑` glyph at the right
  is a selected-state indicator, not a separate checkbox control (README and tooltips now say so). Dragging a mapping record onto the
  steel shot table's **column headings** adds a new record row; dropping it on an **existing row**
  replaces that row's record; dropping on another mapping row reorders the session. `thead.title`
  states the add-vs-replace rule. Paper mapping scroll now targets the first shot the target actually
  reads (including explicit links from another file) instead of always the default `firstShot`.
- **Paper/steel UX aligned:** greyed mapping rows show `· locked: <owner>` inline. Clicking a linked
  **shot** number in the steel shot table unlinks that record from the row (the HIT/MISS row stays
  with `datasetShot: -1`, time/velocity cleared), mirroring paper's shot-column unlink; the row can
  then receive another dragged record. Steel shot rows are reorderable by dragging them up/down
  (keeping hit/miss/counted flags and renumbering `n`); `#impacts` cells show a grab cursor and the
  dragged row dims. `syncSteelTargets` preserves these unlinked steel rows (only missing-session
  mapped shots become unlinked rather than dropped).
- **Hovering a shot row frames its source file:** each primary Chronograph Files row carries
  `data-dataset-id`; `highlightChronoFile(datasetId, on)` toggles `.file-hover` (outline + alt
  background) on the matching primary file line, and mouseenter/mouseleave on every paper or steel
  shot table row calls it with the row's resolved impact dataset (so a reading from a file other
  than the one selected in the sidebar is visibly framed). `renderResults` clears stale highlights.
- **Chronograph files `+` imports multiple files:** the sidebar `+` uses Wails `PickFiles('chrono')`
  (the platform's multiple-file dialog, navigating folders) with `PickFile` fallback; the browser
  hidden input has `multiple` and its change handler loops over `ev.target.files`. Each selected path
  or upload is imported sequentially (`/api/chrono-path/` or `/api/chrono/`), the returned document
  state is kept after every import, sessions fold/repoint as usual, and `finishChronoImports` runs
  `syncSteelTargets`, redraws, sets an "imported N chronograph files" status hint, and shows a
  message listing any files that failed. The file input value is reset so the same selection can be
  repeated.

#### 16.4.56 Programs as home + binary, GRT data sources, active library selection

- **Programs Settings** holds two fields per program (`ChamberSim`, `GRT`, `GMP`, `QuickLoad`), each
  with a **Browse…** button: **Home folder** (folder panel; the data base) and **Program / binary**
  (file panel for a `.app`, executable or shell script; the program may live outside Home, so its
  full path is kept as the binary pointer while Home stays the data base).
  `config.json` stores `apps.<name> = { "home": "...", "binary": "..." }`; `Config.Load` still reads
  the older single command string (including `open App.app` and folder values such as
  `../grt_win`) and migrates it. `Open in …` chooses the program from the load's source/extension
  (`chambersim`, `grt`, `quickload`); macOS `.app` bundles use `open -a <app> <load>` with the
  `open -n -a ... --args <load>` fallback, while plain executables/scripts run directly with the
  load path. A blank binary auto-detects the usual executable in the home folder.
- **Auto-crawl of data files.** Blank library paths are discovered by crawling the program's Home
  base (bounded depth, skipping `.app` bundles and dependency folders) plus ancestors: folders named
  `projectiles`/`bullets`, `calibers`/`calibres`, `propellants`/`powders` are accepted when they hold
  **JSON or XML** (GRT `.projectile.xml`, `.caliber`, `<propellantfile>` XML or JSON), and GRT SQLite
  database files (`*gordon*`/`*grt*.db`, `.sqlite`) are found anywhere under the base. This covers
  ChamberSim's fixed layout and GRT layouts that changed across versions.
- **Load data sources** are chosen independently for **Projectiles**, **Calibers** and
  **Propellants** in Settings ▸ Programs: `auto` (readable ChamberSim first, then GRT),
  `chambersim`, `grt` or `none` (manual fields). Only the active source is read — sources are not
  merged, so the same bullet is not duplicated. Optional explicit paths live in `dataSources`
  (`chambersim` data folder, `grtProjectiles` XML/JSON folder, `grtSQLite` **GRT plain SQLite
  database**), each with a Browse… button (folder or file panel).
- **GRT readers.** `internal/httpserver/sources.go` reads GRT's SQLite tables `projectile`,
  `propellant` and `caliber` (active rows `geloescht = 0`) using pure-Go `modernc.org/sqlite`, and
  GRT's XML exports `projectiles/*.projectile.xml` / `calibers/*.caliber` (URL-decoded values).
  Source order: explicit `dataSources.grtSQLite`; otherwise when GRT is running (process probe)
  `<GRT home>/GordonsReloadingTool.db`; otherwise `<GRT home>/GordonsReloadingTool.plain.db`; then the
  XML folders. The stock `GordonsReloadingTool.db` is SQLCipher-encrypted; its header is checked and
  it is skipped safely in favour of `.plain.db`/XML. Rows are deduplicated by full record content
  (names + every associated field), so same-name bullets with different mass/length/BC stay distinct.
- **Manual fallback.** The page no longer gates dropdowns on configured app links; each library is
  rendered as a dropdown only when its active source returned records. Empty sources leave the
  original manual text/number boxes (caliber, bullet make/model/mass, powder make/model), and the
  rifle dialog's caliber field follows the same rule.
- **Settings wording (macOS standard).** Visible menu and dialog labels use **Settings… / Settings**
  everywhere (internal ids/classes such as `btn-settings`/`prefs` remain). On macOS 13+ AppKit
  automatically renames `Preferences…` to `Settings…` with a gear icon; that is now treated as the
  standard, so the menu declares **Settings…** directly and no override is installed.
- **Interaction log.** `internal/logging` creates a fresh `logs/logbook_<datetime>.log` under the
  logbook root on every program start (and when another logbook root is opened) and writes
  timestamped lines. **Levels: error, info, debug, trace (severity order).**
  - **error** — failed operations/HTTP 4xx–5xx and client API errors.
  - **info** — lifecycle events, settings saves, log-level changes, user status messages, entry
    open/create/rename/delete, chrono/photo/load imports, report/export, open-in-program,
    non-autosave mutations.
  - **debug** — HTTP request details, autosaves (`PUT /api/entry/…`), config/library reads, menu
    actions.
  - **trace** — request URIs/content lengths, UI button clicks and field changes.
  **Settings ▸ Behaviour ▸ Log level** lets the user select one of the four levels; the current log
  file path is shown beneath it. `config.json` carries `logLevel` (default `info`); saving a new
  level via `/api/config` calls `logging.SetLevel` immediately, logs `log level changed: old -> new`
  (written even when the new level is `error`) and continues at the new level. Server requests are
  logged by `withLogging` (mutations at info, reads/debug, failures at error; trace adds request
  URIs), key handlers log entry create/open/rename/delete, imports, exports and open-in-program at
  info, and the page posts user status messages (`setHint`, info), API failures (error), menu
  actions (debug) and clicks/field changes (trace) to `POST /api/log`, which respects the active
  level. The current log path is shown in Settings and returned with `/api/config`; `logs/` is
  ignored by git. Tests cover level filtering/new-file/level-change
  (`internal/logging/logging_test.go`), `/api/log` and runtime level change
  (`internal/httpserver/logging_test.go`) and config normalization (`config_test.go`).
- Tests cover legacy config migration and program objects (`config_test.go`), program resolution
  and launch selection (`loads_test.go`), GRT XML/SQLite parsing/dedup/encrypted-header skip, active
  source selection and manual fallback (`sources_test.go`).

#### 16.4.57 Reusable `.slload` definitions and aligned Tools Import/Export

- **Tools menus.** `Tools` now has matching **Import**, **Export** and **Open** submenus: `Tools ▸
  Import ▸ Entries… / Rifle… / Load…`, `Tools ▸ Export ▸ Entry… / Rifle… / Load… / Overlay`, and
  `Tools ▸ Open ▸ ChamberSim / GRT / GMP / QuickLoad` (the Open items are disabled until that program has
  both Home folder and Program/binary in Settings; the menu is rebuilt when settings change). The
  two Load actions use the selected target/plate: Import ▸ Load… opens the same
  `.csrload/.grtload/.dat/.slload` picker as the old Load button, and Export ▸ Load… saves the right-hand
  Load card as a reusable `.slload`.
- **ShootersLog load format.** `.slload` is indented JSON:
  `format: "shooterslog.slload"`, `version: 1`, `saved_at`, `title`, `caliber`,
  `bulletDiameter_mm`, `gun` (`id`, `name`), optional `rifle` snapshot (shooting-relevant profile
  fields: name/make/model/calibre, bullet diameter, action/barrel make, barrel length
  `barrelLength_mm`/grooves/twist direction/twist length `twistLength_mm`/contour, chassis, zero
  range, notes — no photos, serial numbers or licence details; old `twistRate_mm` files are read as
  `twistLength_mm`), and the complete `load` object (`LoadRef`: bullet make/model/lot/mass/length/BCs/tail
  geometry/material, powder make/model/lot and powder data snapshot, charge, COAL, ogive, case
  headspace, neck tension, neck wall thickness, brass make/lot/case length/case volume, primer
  make/model/lot, seating depth, model/note, powder fill, source `"slload"` with
  the old local `path` cleared). For a manual/ShootersLog-created load, barrel length and twist are
  **not** written under `load` (they live in `rifle`); a load whose source was
  `.csrload`/`.grtload`/QuickLoad keeps those fields as received under `load` too. On loading, the
  target's working barrel length/twist come from its active linked rifle (or the `.slload` rifle
  snapshot). Title is always regenerated from the current load
  (`loadfile.SuggestTitle`, never a stale title from an older file); the default filename is
  `<caliber>_<bullet weight>.slload` (`SuggestName`, e.g. `6.5_Creedmoor_147.slload`).
- **Load card file controls moved to Tools.** The right-hand Load card no longer carries Load… /
  Save… / Open in… buttons. **Tools ▸ Import ▸ Load…** opens the load picker for the selected
  target/plate (same as the old Load button); **Tools ▸ Export ▸ Load…** saves the current Load card
  as `.slload`; **Tools ▸ Open ▸ ChamberSim / GRT / GMP / QuickLoad** opens the current load file (or
  launches the program) and is greyed out until that program has both Home folder and
  Program/binary set in Settings (menu rebuilt when settings change). The card's **load source**
  shows only the original file extension (`.csrload`, `.grtload`, `.dat` or `.slload`) as a link when the
  load is still unchanged from that file; clicking it calls the native `RevealLoad` — `open -R` on
  macOS (Show in Finder, selecting the file), `explorer /select,…` on Windows (File Explorer,
  selecting it), or the containing folder with `xdg-open` on Linux; the browser devserver keeps the
  in-page load browser at the folder with the file highlighted via
  `GET /api/load/path/<entry>?path=…` + `browseInto(dir, name)`. Editing any load field sets
  `source = manual`, deletes `load.path` and paints plain `manual` text with no link.
- **Right-hand panel width.** `.results`/`.cards`/`.card`/`dd` are constrained with `min-width: 0`
  and card grids use `minmax(0, 1fr)`; the Entry textarea is `width:100%; min-width:0;
  max-width:100%; box-sizing:border-box`. Long values can shrink inside the panel instead of
  expanding the right column past its padding/window edge, so the whole right nav bar is visible.
- **Saving and loading.** **Tools ▸ Export ▸ Load…** calls the
  native save panel starting in `<root>/loads/` (default name `*.slload`), writing the snapshot
  atomically; the browser/devserver fallback posts to `/api/load/export/<entry>` and writes a unique
  file into the logbook's `loads/` library (which is searched by the picker automatically and ignored
  by git). The load picker's native filter and in-page browser accept `.csrload`, `.grtload`, `.dat` and
  `.slload`; `.dat` and `.slload` are always added to `loads.extensions` on config load/save. Loading a `.slload`
  copies it into the entry's `loads/` folder like any other load file, replaces the target's
  `LoadRef` wholesale (`source: "slload"`, `path` = local copy) so every Card field round-trips, sets
  target calibre/bullet diameter, and carries the rifle context: an existing linked rifle of the
  same cartridge is kept (a load can move between rifles), a matching rifle id in the library is
  linked when the target has none, otherwise the saved gun name is shown; a different cartridge uses
  the existing **Keep / Switch / Unlink** dialog. External **Open in …** is handled by Tools ▸ Open
  instead (greyed unless Home and Binary are configured). Editing any load field afterwards turns
  source to `manual` as usual while Tools ▸ Export ▸ Load… can export a new `.slload`.
- Tests cover `.slload` build/write/read round-trip, rifle snapshot filtering and format/version
  validation (`loadfile/slload_test.go`), export/import/read/browse/empty-load refusal
  (`httpserver/slload_test.go`) and the always-present `.dat`/`.slload` extensions (`config_test.go`).

#### 16.4.58 QuickLOAD `.dat` loads and QuickLOAD Programs hints

- **QuickLOAD Programs hint.** Settings ▸ Programs ▸ QuickLOAD now carries the researched layout in
  its (i) hint and field placeholders: `C:\Program Files (x86)\QuickLOAD` (older
  `C:\Program Files\QuickLOAD`) holding `QLOADFW.EXE`, `QLOADFW.INI` and `ql_eng.pdf`; shared data
  in `C:\Users\Public\Documents\QuickLOAD\data` (`bullets` `.bul`, `powders` `.pro`, `calibers`
  `.vol`) or under the program folder on older versions; saved loads are `.dat` files chosen in
  QuickLOAD's Save dialog, with `QLOADFW.INI` recording `labfil`/`recent0`–`recent8`. The default
  binary discovery now looks for `QLOADFW.EXE` (with `QuickLoad.exe` and `QuickLoad` kept as
  alternatives). No new settings fields were needed: Home folder + Program/binary are enough.
- **QuickLOAD `.dat` reader.** `loadfile.readQuickLoad` reads QuickLOAD's saved load files: plain
  `name=value` lines, Latin-1/Windows-1252 (decoded to UTF-8), decimal commas, first occurrence of
  each key wins; a file is a QuickLOAD load when `pattyp`, `bultyp` and `pulver` are present. It
  maps to the Load card's `Info` fields: `pattyp` → calibre (trailing `(CIP)` and leading inch point
  removed), `bultyp` description/maker → bullet make/model and fallback diameter/weight,
  `buldia`/`bulgew` → diameter/mass, `bullen`/`hullen`/`patlan` → bullet length/case length/COAL
  (inches → mm), seating depth derived as `hullen + bullen − patlan`, `volful` → case volume
  (grains of water × 0.06479891 → ml), `mulbc1` → G1 BC, `laflen` → barrel length (inches → mm),
  `powwht` → charge (gr) and `pulver` → powder name. Title is generated by `SuggestTitle`; the
  `.dat` is never written back. A `.dat` without those keys is refused with
  `not a QuickLOAD load file`.
- **Load import types.** Default `loads.extensions` is now
  `[".csrload", ".grtload", ".dat", ".slload"]`; older configs gain `.dat` alongside `.slload` on
  load/save, the native Open panel filter is
  `*.csrload;*.grtload;*.dat;*.slload`, the in-page picker tags `.dat` files `QL ·`, and `/api/open`
  treats `.dat` as QuickLOAD. A `.dat` selected for import is copied to the entry's `loads/` folder,
  parsed, and refused/removed if it is not a QuickLOAD load. Tests:
  `loadfile/quickload_test.go` (mapping, comma decimals, first key wins, Latin-1, bullet maker/smax,
  invalid `.dat`) and `httpserver/quickload_test.go` (import into a target, picker/list/browse
  source, local copy, rejection cleanup), plus QuickLOAD binary discovery and `.dat` role checks in
  `httpserver/loads_test.go` and extension migration in `config_test.go`.

#### 16.4.59 First-run Getting Started guide, Target Pages naming and chronograph-free steel shots

- **Getting Started screen and document.** The guide lives in the project root as
  `Getting_started.md`; the page's `<dialog id="welcome-dialog">` renders it through
  `renderGettingStarted()` in `app.js`, with a source note at the top (`Contents from
  Getting_started.md`). `GET /api/getting-started` reads the logbook root's `Getting_started.md`
  from disk at request time (`gettingstarted.go`) — nothing is compiled into the binary; a missing
  file answers 404 naming `Getting_started.md`. `packaging/package.sh` includes `Getting_started.md`
  at the root of each deployment package. Tests: `TestGettingStartedServedFromRoot` (served and
  re-read after edit) and `TestGettingStartedMissingFromRoot` (404). `config.json` has `welcomeSeen` (default false): on startup the
  page shows the dialog once when it is not true; its CSS paints **white on black** in dark mode and
  **black on white** in light mode with matching high-contrast buttons. The guide walks a new user
  through: (1) `File ▸ Rifles…` to build a rifle; (2) `+` beside **Entry** or `File ▸ New Entry` to
  create the first Entry; (3) `+` beside **Target**, choosing **Paper target** or **Steel / plate**,
  then the distance, and adding **Target Pages** (paper: reference scale, point of aim, impacts) or
  **Plates** (steel); (4) importing chronograph files (optional) into **Chronograph Files**; (5)
  setting each Target Page/Plate's Load card or importing a load file; and (6) matching chrono shots
  to targets/hits for paper (range/drag/hover) and steel (tick/drag shots, HIT/MISS, the Steel card
  / shot-table `+` for no-chrono rows). Closing the dialog PUTs the config with `welcomeSeen: true`
  so it is not shown again; `Help ▸ Getting Started` reopens it on demand (`getting-started` menu
  event, without changing the flag). A
  fresh empty logbook now gets `[]` from `Store.Entries()` /
  `GET /api/entries` instead of `null`, so first-start startup reaches the guide without a
  client-side iteration error (`TestEntriesEmptyIsEmptySlice`). Config test:
  `TestWelcomeSeenDefaultsFalseAndPersists`.
- **Target Pages / Plates naming.** The nested sidebar fold beneath a paper Target is now
  **Target Page** / **Target Pages** (previously it also read **Target** / **Targets**, colliding
  with the top Target fold); beneath a steel Target it remains **Plate** / **Plates**. The add button
  titles, the Target card's count row (`target pages` / `plates`), and the empty/mapping hints follow
  the same names. README and the window overview were updated.
- **Steel shots without chronograph data.** The model already represented an unlinked steel impact
  (`datasetShot: -1`, no `dataset`) and `syncSteelTargets` preserved it, but there was no way to
  create one without dragging a chronograph record. The **Steel · Plate** card heading (`#card-group`,
  above the Chronograph card) and the bar above the steel shot table both carry a **+** button
  (`addUnlinkedSteelShot`): it appends
  `{n: next, x_mm: 0, y_mm: 0, datasetShot: -1}` to the selected plate, which is marked **MISS** until
  toggled **HIT** and can be reordered; a chronograph row dragged onto it links that record later
  (preserving hit/ignored). Steel rows also gain a **del** column (`−`) that deletes the row and
  renumbers the plate without touching any chronograph file; the drag-reorder guard ignores it. The
  steel pick hints and mapping empty states mention both **+** controls. Derive/report already handle
  unlinked rows: they count as shots/hits/misses in the Steel card and report but contribute no
  chronograph readings; `TestSteelUnlinkedShotsWithoutChronograph` covers the round-trip, derive
  view and report.

#### 16.4.60 GMP (GRT Multi Platform) program

- **New Internal Ballistics App: GMP (GRT Multi Platform).** Settings ▸ Programs gains a **GMP**
  section with its own **Home folder** and **Program / binary** fields (`apps.gmp` in `config.json`,
  migrated from a legacy command string like the other programs). Its (i) hint explains that GMP is
  the cross-platform GRT companion and uses the same `.grtload` load files as GRT. Default binary
  discovery looks for `GMP.exe`, `GMP`/`gmp`, `GMP.app` and `GMP.AppImage`; the program may live
  outside Home.
- **Opening `.grtload` in GMP.** Tools ▸ Open now has **ChamberSim / GRT / GMP / QuickLoad**, with GMP
  greyed until both its Home and Binary are set (`programConfigured("gmp")`). The page sends
  `source: "gmp"` to `POST /api/open`; `programRoleForLoad` recognises `gmp` and `programForRole`
  returns `apps.gmp` with label `GMP`, so the current `.grtload` path is passed to the GMP binary
  (macOS `.app` bundles via `open -a`, Linux/Windows directly). A `.grtload` with no explicit source
  still defaults to GRT; GMP is chosen explicitly from the menu.
- **Tests.** `config_test.go` covers the `gmp` legacy/object migration; `app_test.go` covers the
  GMP menu-enabled check; `loads_test.go` covers `GMP` binary discovery, `openInProgram("gmp", …)`
  and the `gmp` role regardless of extension.

#### 16.4.61 GMP XML data source

- **Active source.** `dataSources.projectiles` / `calibers` / `propellants` accept `gmp` as well as
  `auto`, `chambersim`, `grt` and `none`; Auto tries ChamberSim, then GRT, then GMP. Settings ▸
  Programs shows **GMP (GRT Multi Platform)** in each source picker and adds **GMP data folder**
  (`dataSources.gmpData`, trimmed and optional). Only the active source is read; GMP records are
  converted from XML into the same JSON records served by `/api/projectiles`, `/api/calibers` and
  `/api/propellants`.
- **Where GMP keeps its XML.** The shipped database is `Database/{caliber,projectile,propellant}.xml`
  in GRT's own XML schema. On Windows/Linux it is the `Database` folder next to the program; on macOS
  it is `GRTMultiPlatform.app/Contents/MacOS/Database` (`.app` bundles are ordinary folders, read
  directly). `gmpProgramBase()` resolves GMP Home/Binary whether they point at the `.app` bundle, a
  folder inside it, or the executable in `Contents/MacOS`. The user's own entries are XML files in
  GMP's per-user folder (`os.UserConfigDir()/GRTMultiPlatform`: `%APPDATA%` on Windows,
  `~/.config` on Linux, `~/Library/Application Support` on macOS) or `UserData` next to a portable
  GMP. If GMP's database was edited (Extras ▸ Edit database), `<user>/Database` is read before the
  shipped Database and replaces it when it has records; the user's own XML entries are included
  alongside. `dataSources.gmpData` (or an `.app`/`Database` path inside the bundle) overrides the
  database folders for the GMP source. `findNamedDir` still skips `.app` bundles for the generic
  crawl; GMP uses its own resolver so bundle paths work.
- **Tests.** `sources_test.go` (`TestGMPSourcesFromAppBundleUserAndExplicit`,
  `writeGMPXMLDir`) covers shipped `.app/Contents/MacOS/Database` from both Binary and `.app` Home,
  Auto fallback, edited user Database precedence + user XML entries, portable `UserData`, and
  explicit `gmpData` pointing at the bundle or its Database folder; `config_test.go` covers `gmp`
  source normalisation and `gmpData` trimming. The real local
  `GRTMultiPlatform.app/Contents/MacOS/Database` parses into 7,765 projectiles, 596 calibers and 232
  propellants.

#### 16.4.62 Settings ▸ Programs subtabs and per-program data fields

- **Programs subtabs.** Settings ▸ Programs is split into **ChamberSim**, **GRT**, **GMP**,
  **QuickLoad** and **User Config** subtabs (`prefs-subtabs` inside the Programs pane), so the growing
  set of fields fits without overflowing vertically. Each program subtab contains its **Home folder**,
  **Program / binary** and data fields: ChamberSim data folder; GRT projectiles folder and GRT plain
  SQLite database; GMP data folder; QuickLoad has only its program fields. **User Config** holds the
  active Projectiles / Calibers / Propellants source selectors (Auto → ChamberSim, GRT, GMP; Manual
  only).
- **Hints moved to (i).** `prefsRow`/`prefsPath` accept a hint text rendered as the standard
  clickable **(i)** beside the field label (`span.with-hint`), so the `blank = crawl the … base for
  …` explanations are no longer in the input placeholders; those path placeholders are blank.
- **Configuration ticks.** Program tabs carry a green **✓** when that program has Home + Binary set
  or a data path filled (ChamberSim data folder; GRT projectiles/SQLite; GMP data folder; Home/binary
  for QuickLoad), refreshed live on input/change and on source changes; tooltip states what is
  configured.
- **Tests/UI.** Verified in the browser page: subtabs switch panes, each data path lives in its
  program tab, `(i)` hints open beside labels, and ticks appear for configured programs.

#### 16.4.63 Browsing inside macOS .app bundles for data folders

- **Folder Browse… can enter `.app` packages.** `App.PickPath("folder", …)` passes Wails
  `OpenDialogOptions.TreatPackagesAsDirectories: true` to `OpenDirectoryDialog`, so the macOS
  `NSOpenPanel` shows `GRTMultiPlatform.app` as a directory the user can open and select
  `Contents/MacOS/Database` (previously packages were treated as files).
- **Useful starting folder.** `folderDialogStart()` maps an `.app` bundle (or an executable inside
  it) to `Contents/MacOS`; the data-path Browse buttons (`ChamberSim data folder`, `GRT projectiles
  folder`, `GRT plain SQLite database`, `GMP data folder`) pass the program's configured Binary/Home
  as fallback start when the field is blank/shortcut. Test: `TestFolderDialogStartOpensAppContents`.
  The current `gmpData` in `config.json` was corrected from `GMP/Loads` to
  `GMP/GRTMultiPlatform.app/Contents/MacOS/Database`.

#### 16.4.64 Entry dialogs follow the configured date format (v0.22.2)

- The **New entry** and **Rename entry** dialogs no longer use a native `<input type="date">`
  (whose displayed order follows the OS/browser locale and ignored `dateFormat`). Both are text
  fields showing and accepting the configured `dd/mm/yyyy` or `mm/dd/yyyy` format; the new entry
  prefills today's date formatted through `fmtDate()`, and both validate with `parseDateValue()`
  before sending the ISO `yyyy-mm-dd` date to the API. Placeholders show the active format.

#### 16.4.65 Entry list ordering and target-page label prompt

- **Entry order setting.** `config.json` gains `entrySort` (default `date_desc`, normalized in
  `Config.Load`/`Save`): `date_desc`, `date_asc`, `location_asc_date_desc`,
  `location_asc_date_asc`, `location_desc_date_desc`, `location_desc_date_asc`. Settings ▸ Behaviour
  ▸ **Entry order** selects it; the Settings Save refreshes the list. `GET /api/entries` runs
  `sortEntrySummaries()` (case-insensitive trimmed location; equal keys fall back to entry
  directory). Test: `TestEntryOrderSorting`, `TestEntrySortDefaultAndNormalization`.
- **Target page label before the photo.** `+` beside Target now asks kind → distance → **Target page
  label** (steel: **Target label**) prefilled `<target number> - <distance> m - ` where target number
  is the next top-level target number; the free comment is typed after the final dash (an unchanged
  trailing dash is trimmed). Only after this prompt does the paper picker open for the page photo;
  steel creates Plate 1 as before. The label is stored as `shotPlaces[].label`.

#### 16.4.66 Guided hints toggle and sidebar Target Page/Targets on Page naming

- **Show hints setting.** `config.json` gains `hints` (default true; `prefsCheck` in Settings ▸
  Behaviour). When enabled, the New entry dialog shows a small hint under each field (Date with the
  configured format, Location, Shooter) and a **What next?** guide after the last box: click Create →
  `+` beside Target Page (choose paper/steel, distance, label) → create the Rifle first via
  `File ▸ Rifles…` if needed → select it and define the Load on the right Load card or `copy from…`
  → set Reference on the photo → `+` beside Targets on Page for each aim point and its load. Status
  hints also guide after entry creation, steel target creation, photo added and target added. When
  unticked the field/guide block is hidden and generic status messages remain.
- **Sidebar rename.** Top fold: **Target Page** / **Target Pages** (was Target/Targets). Nested paper
  fold: **Target on Page** / **Targets on Page** (was Target Page/Target Pages). Steel keeps
  **Plate** / **Plates**. The page card heading is **Target Page · label**, the count row reads
  `targets on page` / `plates`, and prompts/tooltips use the new names. `updateSectionTitles()`
  pluralises by count. Docs: README, Getting_started.md, AGENTS.md updated. Config test:
  `TestHintsDefaultAndPersistence`.

#### 16.4.67 Case-volume precision, Units order and bootstrap hints (v0.22.3)

- **Case volume precision.** The `volume` unit table's `gr` (and `ml`/`cm³`) display decimals were
  raised from 1/2 to 6, so entering `50.74` grains of water in **brass case volume** displays
  `50.74` after save instead of rounding to `50.7`.
- **Settings ▸ Units follows the nav bar.** The `quantities` table is ordered like the right-hand
  card unit pickers top-to-bottom: Temperature, Air pressure, Wind speed, Wind/shooting
  direction/inclination, Distance, Length (reference, bullet length, case headspace, neck tension,
  brass case length), Bullet diameter, Bullet mass, Powder charge, Cartridge length (COAL),
  Headspace (ogive, neck wall thickness), Case volume, Powder fill, then Group/offsets, Adjustment
  to zero, Velocity and Energy. `fillVolume` is now its own quantity (`ml`/`gr`) used by the powder
  fill dropdown (per-target `units.fillVolume` overrides still work). Test:
  `TestQuantitiesOrderAndVolumePrecision`.
- **Bootstrap hints.** `config.Default()` has `hints: true`, so the first-run/bootstrap
  `config.json` and every deployment package generated by `packaging/package.sh` ship with the
  guided hints ticked; older configs without the key also load as true.

#### 16.4.68 Versioned deployment package names (v0.22.3)

`packaging/package.sh` now includes the application version in every package and unpacked folder:
`shooterslog-macos-arm64-<version>`, `shooterslog-windows-amd64-<version>` and
`shooterslog-linux-amd64-<version>` (zips carry the same name). `make deploy` passes `$(VERSION)`
from the `Makefile`; running `package.sh` directly reads the default from `Makefile`. Previous
platform packages in `deploy/` are cleared before staging the new version, `SHA256SUMS` is
regenerated over the versioned zips, and `deploy/README.md` gets the concrete version substituted
for `@VERSION@` in `packaging/DEPLOY.md`.

#### 16.4.69 Garmin Xero XLSX files without a title row (v0.22.3)

Some Xero XLSX exports start directly at the shot table (the header `#` / `Speed (FPS)` row is
sheet row 2 with no row 1, as in `X200.xlsx`), while others keep a title row 1 or a blank row 1.
`parseGarminXLSX` now maps cells by their column reference and finds the header row by its `#` and
`Speed` cells wherever it sits, then reads the shot rows below it. A blank or missing title row
falls back to the file name for the dataset name instead of storing spaces or the header text.
Tests: `TestGarminXLSXWithoutTitleRow`, `TestGarminXLSXBlankTitleRow`.

#### 16.4.70 Drag a chronograph file onto the shots table (v0.22.4)

- **File drop mapping.** Dragging a row from the left **Chronograph Files** list onto the right
  shots table now maps the file's **first available** chronograph records one for one, in order,
  onto the target's shot rows: the first free record → row 1, the next free record → row 2, …;
  works for paper Targets on Page and steel Plates. It reuses the mouse-event drag and **envelope**
  used by individual Chronograph Mappings rows, showing the file name and record count, and
  outlines `#impacts` while the pointer is over it.
- **Available records / skipping locked ones.** Records already assigned to another target/plate
  using the same session are skipped. A 10-record file dropped on a 5-row table maps the first 5
  available records; if records 1 and 2 already belong elsewhere, rows 1–5 get records 3–7.
- **All-or-nothing rules.** The drop needs at least as many available records as rows in the
  current target's shots table; with too few, nothing changes and the status bar reports the
  available/locked counts. On success every row gets `dataset` + `datasetShot` in order (keeping its
  geometry/hit state), the target is pointed at that file (`target.dataset`, `firstShot: 1` on
  paper; `state.mappingDs` on steel) and the mappings list re-aligns.
- Documented in `README.md` **Chronograph Mappings** (and the steel plate section); version bumped
  to **0.22.4**.

#### 16.4.71 Configurable browser app for web links (v0.22.5)

- **`config.json` `browser`.** New string setting (blank by default, trimmed on load) naming the
  browser application used for web links. **Settings ▸ Behaviour ▸ Browser app** edits it, with a
  clickable (i) hint and placeholder `blank = system default`.
- **Entry Lat / long map link.** The label now calls the window's native `OpenURL` binding instead
  of `window.open` (which does not open a browser tab inside the macOS webview). `App.OpenURL` uses
  the configured browser: macOS `open -a <browser> <url>` (or the executable directly when the
  setting is a path inside a `.app` bundle); Windows the executable path / `.exe` directly or
  `cmd /c start "" <browser> <url>` for a bare name; Linux `<browser> <url>`; blank falls back to
  the platform default (Wails `BrowserOpenURL`, `open`, `rundll32 url.dll,FileProtocolHandler`,
  `xdg-open`). Launch failures return an error that the page shows in the status bar. The same
  `openExternal` path is used by the About dialog links.
- Tests: `TestBrowserAppSetting` (config trim/persist) and `TestBrowserInvocation` (per-platform
  command construction).

#### 16.4.72 Humidity input, altitude above sea level and its lookup (v0.22.6)

- **Humidity in Conditions.** The Conditions card gains a **Humidity** row (`conditions.humidity_percent`,
  relative humidity % 0–100; model/trajectory/report already carried the field). It is a plain
  numeric input with a `%` suffix (no unit picker), validated to 0–100 before saving; clearing it
  removes the key. Stored value is used by the moist-air density in `trajectory.go` and printed by
  the report.
- **Altitude in the Entry card.** `location.altitude_m` is now editable (it was already in the
  model). The row shows a number with an **m**/**ft** picker (`altitude` quantity: m base, ft
  3.2808399; stored always in metres; per-entry `units.altitude` only changes display). **lookup**
  calls `GET /api/elevation?lat=&lon=`, which queries Open-Meteo's free elevation API
  (`https://api.open-meteo.com/v1/elevation`) through `httpserver/elevation.go` and fills the
  metres value; it also runs automatically when both coordinates are entered while altitude is
  blank. Failures show in the status bar without blocking the record. Tests:
  `TestElevationLookup`, `TestElevationLookupErrors`; config order test updated for the leading
  `altitude` quantity. The report's Entry table prints altitude in the entry's altitude unit.
- **Kestrel.** Kestrel LiNK (Windows/macOS/iOS/Android) exports logged data as timestamped CSV files
  (temperature, humidity, pressure, wind, etc.). No Kestrel importer is added yet; a CSV sample is
  needed to map its columns/time range onto entry conditions or per-shot conditions.

#### 16.4.73 Public weather lookup for Conditions (v0.22.6)

- **`GET /api/weather?lat=&lon=&date=yyyy-mm-dd[&time=HH:MM]`.** Queries Open-Meteo's free
  historical archive (`archive-api.open-meteo.com/v1/archive`, hourly `temperature_2m`,
  `relative_humidity_2m`, `surface_pressure`, `pressure_msl`, `wind_speed_10m`,
  `wind_direction_10m`, `timezone=auto`, `wind_speed_unit=ms`) and falls back to
  `api.open-meteo.com/v1/forecast` for dates the archive does not cover. It validates coordinates
  and date, picks the hourly reading nearest `time` (default 12:00 local) and returns the values in
  SI plus `date`, `time`, `source` and `elevation_m`. Unit conversion handles the API's returned
  units defensively. Tests: `TestWeatherLookup`, `TestWeatherLookupFallbackAndErrors`.
- **Conditions ▸ weather.** A small **weather** button in the Conditions heading fills
  temperature, air pressure, humidity, wind speed and compass wind direction from the entry's
  latitude/longitude and date; it uses the first chronograph shot time from the entry's datasets
  when present, otherwise 12:00. A blank altitude is filled from the service elevation. Failures
  show in the status bar.
- **README notes.** Humidity and altitude notes plus the three Conditions sources (manual entry,
  public Open-Meteo lookup, Kestrel LiNK CSV) and the exact-time Kestrel series vs entry-level
  Conditions distinction are documented in `README.md` under Conditions. Kestrel import still
  awaits a sample export to map its CSV columns.

#### 16.4.74 Kestrel LiNK CSV logs with the entry (v0.22.6)

- **Storage.** Kestrel data logs belong to the Entry: uploaded files are copied into
  `data/<entry>/kestrel/<file>` (the folder is created with new entries; existing entries get it
  on first import). `Store.ImportFile` keeps its clash-suffixed naming. `GET /api/kestrel-files/<dir>`
  lists them; `GET /api/kestrel/<dir>?name=` parses one; `POST /api/kestrel/<dir>` (multipart) and
  `POST /api/kestrel-path/<dir>` (native PickFile) import; `DELETE /api/kestrel-file/<dir>?name=`
  removes. `PickFile("kestrel")` filters `*.csv;*.txt`; the browser fallback is the hidden
  `#kestrel-file` input.
- **Kestrel LiNK CSV reader (`internal/kestrel`).** Kestrel exports vary by model/firmware and
  have no single official specification online; the reader matches the documented LiNK columns:
  Temperature, Relative Humidity, Station Pressure (preferred over Barometric Pressure when both
  exist), Wind Speed, Compass Magnetic Direction / Wind Direction and Altitude, plus Density
  Altitude / Dew Point / Wet Bulb columns ignored. It finds the header beneath preamble lines,
  reads the unit row or units in the headings, supports comma/semicolon/tab separators, combined
  timestamps or separate Date/Time columns, day-first vs month-first slash dates (following the
  Settings date format), AM/PM times and compass-point directions, and converts °F, inHg/psi/mmHg/Pa,
  mph/km-h/ft-s/knots and ft to SI. Tests: `kestrel/kestrel_test.go` (units row, inline units and
  semicolons, date formats, time-only logs, rejection of non-Kestrel files).
- **Conditions ▸ Kestrel.** A **Kestrel** row selects an entry file (`+` import, `−` remove); a
  **reading** row lists its timestamped readings with the one nearest the first chronograph shot
  time (or 12:00) preselected, and **apply** copies temperature, station pressure, humidity, wind
  speed and compass wind direction into Conditions (also a blank altitude when the reading has
  one). Conditions remains one set per Entry; Kestrel readings are exact-time, so the selected
  reading becomes the Entry's conditions (per-shot condition storage is not added yet). Tests:
  `TestKestrelUploadReadDelete`, `TestKestrelRejectsBadCSV`.
- **Version.** Relabelled **0.22.6** for the humidity, altitude/height above sea level, weather
  lookup and Kestrel support.

#### 16.4.75 Weather device versions and Calypso / VORTEX sources (v0.22.7)

- **Settings ▸ Behaviour ▸ Weather device versions.** `config.json` gains `weatherDevices` with
  `kestrel`, `calypso` and `vortex` histories of `{date, model, version}` (normalized/sorted in
  `Config.Load`/`Save`; trimmed; empty rows dropped). Each change carries the date it took effect;
  adding a version with an existing date updates that row and `−` removes a row. Test:
  `TestWeatherDeviceVersions` (config).
- **Entry file record.** `Conditions` gains optional `weatherSource`
  (`{device, model, version, versionDate, file, readingTime}`) in `logbook.json`; applied device
  readings store the model/version whose change date is latest on or before the reading/entry
  date, plus the device folder/file and reading timestamp. The report's Conditions table prints a
  `weather source` row. The upload dialog can override make/model and version for that upload;
  blank fields use the Settings version for the entry date.
- **Calypso Mini All-in-One and VORTEX ACE.** Conditions gains a **device** selector for
  **Kestrel** (LiNK CSV), **Calypso Mini All-in-One** (Anemotracker CSV) and **VORTEX ACE
  Ballistic Weather Meter** (GeoBallistics CSV). Logs are stored per device in
  `data/<entry>/<device>/<file>`; the API endpoints accept `device=kestrel|calypso|vortex`
  (default kestrel). The tolerant `internal/kestrel` parser reads headers/aliases such as
  `Temp`, `Wind Spd`, `Compass Direction`, `Baro Pressure`, unit rows or inline units,
  semicolon/tab/comma separators and UTC/offset timestamps, ignoring gust/dew/wet-bulb/derived
  columns; tests cover Calypso-style and VORTEX-style samples (`TestParseCalypsoStyle`,
  `TestParseVortexStyle`).
- **Wording.** The upload/file row in Conditions is labelled **Environmental** (not Kestrel);
  `device` chooses the source. README Conditions and Settings Behaviour notes updated.

#### 16.4.76 Collapsible right-hand cards and "get weather" (v0.22.7.1)

- **Collapsible right cards.** Each right-hand card heading (`#card-entry`, `#card-conditions`,
  `#card-page`, `#card-load`, `#card-group`, `#card-chrono`) gets the sidebar folds' disclosure
  arrow via CSS (`▾` open / `▸` collapsed) and clicking the heading toggles `.card.collapsed`
  (all children except the `h3` are hidden). Controls inside a heading (the weather button,
  overlay tick, info button, copy # select) do not toggle the card. Collapse state lives on the
  card element, so it survives the card being re-rendered in the session.
- **"get weather".** The Conditions heading button is now labelled **get weather** (was
  **weather**).
- **Collapsed Entry heading.** When `#card-entry` is collapsed, its heading reads
  `Entry: <date> · <location> · <shooter>` (same name as the left sidebar row/title bar); when
  expanded it reads `Entry`. `applyEntryCardHeading()` runs on render and on the heading toggle.
- **Version.** Relabelled **0.22.7.1**.

#### 16.4.77 Settings Save stays open; Close reverts unsaved edits (v0.22.7.1)

- **Save keeps Settings open.** `btn-prefs-save` writes `config.json` through `PUT /api/config`,
  applies the saved config (theme, units, libraries, entries, report) and re-renders the Settings
  body on the same tab with the saved values, preserving the pane scroll position, instead of
  calling `close()`. `openSettings(page, keepBaseline)` only calls `showModal()` when the dialog
  is not already open.
- **Close / Revert button.** `openSettings` snapshots the saved config into `prefsBaseline`
  (updated after each successful Save). The second there is an edit — `prefsInputDirty` is set on
  the first `input` event as the user types (`prefsWeatherTextDirty` also covers the draft
  Weather device versions fields after blur until Save/Add/Revert), and mutations from
  change/click are compared with the baseline — the dialog button changes from **Close** to
  **Revert**; clicking **Revert**
  restores the baseline copy, re-renders Settings on the same tab
  and stays open (the button is **Close** again). **Close** is only available when there is
  nothing unsaved (on opening, or after Save), and closes normally without reverting. Esc on a
  dirty Settings dialog is refused with a hint to use Revert or Save, then Close.
- **Weather device version fields.** The Weather device versions inputs prefill from the latest
  saved entry for the selected device; clicking **Save** also commits a typed make/model/version/
  change date (and **Add / update version** keeps the values in the boxes instead of clearing
  them), so after Save the entry box still shows the saved model and the history list has it.
- README Settings notes updated.

#### 16.5 Settings and units

`config.json` is now written on first start and read on every start, and the page has a **Units…** dialog that changes it
(fourteen quantities in the table of §9.3, exercised end to end). The conditions card is the proof that the environment
units work: temperature, pressure, wind speed and wind direction are typed in the chosen units, converted to SI on save and
formatted back on load. Changing a unit re-renders every card, the shot table and the canvas labels at once; the numbers in
the file never move.

#### 16.6 What it does not do yet

| Missing | Why it can wait |
|---|---|
| overlay **export** (one PNG per target) | the renderer is specified (§7.3) and the derived numbers are already there; it is M2's remaining half |
| compose: drag/resize the card, labels | needs the card drawn first; same milestone |
| the report view | M4 |
| the load picker and the program links / GRT data sources | implemented; reusable saved load definitions are the next step |
| units other than m/s on screen | the model is SI; display units are M2 (§9.3) |
| presets, the 9-scheme switcher | `config.json` exists and carries the units, loads and app paths; the scheme switcher is the one cosmetic piece left |
| environment **editing of wind direction as a compass point** | the input is degrees; the 16-point word is a display nicety |
| multi-page navigation beyond a list, deleting, renaming | the JSON is editable; the UI follows |
| tests for `httpserver` | the handlers are thin; the maths and the parsers are covered |

#### 16.7 The two bugs this slice found — and what they taught

They are recorded because the document claims these behaviours, so the code has to prove them:

1. **MOA per millimetre was out by 1000.** `atan(1/distanceM)` measured *a metre* at the distance, not a millimetre, so a
   27.97 mm group reported `961.5 MOA` instead of `0.962`. The parity test of §8.2 caught it on the first run — which is
   exactly why those vectors exist, and why the number is now computed as `atan(0.001/distanceM)`.
2. **ES needed a test that could fail.** The first version asserted ES "is not the box diagonal" with points that happened to
   make it the diagonal; the test passed the wrong way. It now compares ES against the true longest pair computed in the test,
   and the fixture is a box whose diagonal is deliberately unoccupied — the 200 m sheet's own shape.

A third, less flattering one is recorded in §2.1: an import copied a file onto itself, truncating the four original
chronograph fixtures. The code now refuses to copy a file onto itself (`os.SameFile`) and the tests are protected from it.

#### 16.8 The window: a web page wearing the app's clothes

The interface is a web page — one HTML file, one stylesheet, one script — served by the binary and opened in the default
browser. That is a **technology** decision, not a design one: it is what lets one Go binary run on macOS/ARM and Windows/AMD64
with no cgo and no GUI toolkit per platform (§14.1). What the user sees is meant to be ChamberSim's window, not a website:

| The app | The page |
|---|---|
| title bar with the document's name | `header.titlebar`: **Logbook** and `9 Dec 2026 · Bisley Range · G. Smit` |
| a flat toolbar of verbs | **Set reference · Point of aim · Mark impact**, the same order and the same four modes |
| tabbed result area | the step strip (`1 Entry … 9 Compose`), selected step in the accent colour |
| `PropertyPanel` down the left | the entry, page and target lists, same palette, same 3 px radius |
| the statistics groups under the tab | the cards, with `dl` rows in the same order as the Qt labels |
| Fusion palette, 4 px primary button | `theme.css` variables from §15.1, `markPrimary()`'s recipe verbatim |
| platform font, 8–20 pt setting | `system-ui` at the same size from `config.json` |

So the answer to "is it a web interface?" is: **the engine is, the window is not** — and that order is nearly done: the
interaction has been settled in the page, and the next step is to put the same page inside the binary's own window
(Wails/Fyne) so no browser is involved. Everything below still applies; only the container changes. The
page is the prototype: it is where the interaction is argued out and settled (§16.3). When it is right, the same HTML/JS is
wrapped in a **native window** — Wails or Fyne, or an embedded webview in the app binary — so the user never sees a browser
tab. The step is Wails: the same page, in a native window on macOS, Windows and Linux, with the platform's dialogs, menu and
print where the browser had none (§16.8.1). The page remains the interface; only the container changes.

#### 16.8.1 The window: Go across macOS, Windows and Linux

**Qt was tried and abandoned.** Qt 6 is a C++ framework (QML included: it runs on the Qt runtime, not on Go), and there is
no maintained Go binding for it. An M1 of a C++ port was written — the unit tables, the path-based codec, the entry
directories, `index.json`, five tests, a `csr_logbookcheck` CLI — and it did its job as a format proof: your real entry was
read, written back and read again by the Go program with **0 differences** and an identical units block. It was then
deleted, because the logbook is a Go program and adding a C++ one next to it means two languages, two toolchains and two
copies of every rule. What it taught stays here: the document format is sound, and the Go program is its reference.

**The requirement is the framework's:** one codebase that builds and runs on **macOS, Windows and Linux**. In Go that
narrows the field to four, and only one of them keeps the interface that has been argued out over this document:

| Option | Platforms | Window | Platform dialogs, menus, print | The cost |
|---|---|---|---|---|
| **Wails v2** (recommended) | macOS WKWebView, Windows WebView2, Linux WebKitGTK | real window, Dock/taskbar icon, app menu | `runtime.OpenFileDialog` (filters, multiple), `SaveFileDialog`, message dialogs, menus, `OnFileDrop`; print through the webview's print dialog | cgo + the platform's SDK; **build on each OS** (no cross-compiling) |
| Fyne v2 | all three (and mobile, wasm) | real window, Fyne-drawn widgets | Fyne's own dialogs (not the OS panel), its own menus; **no print API** — generate a PDF and hand it to the OS | the whole interface rewritten in Go, looking like Fyne rather than like ChamberSim; cgo + OpenGL |
| Gio | all three (and mobile, wasm) | real, most native-feeling | most of it hand-built | immediate-mode, the most work of the four |
| webview/webview_go | all three | the smallest possible shell | **nothing** — no menus, no dialog API; the OS glue would have to be written three times | it is the part Wails already did |
| (therecipe/qt) | — | — | — | **abandoned**; do not use |

**Recommendation: Wails v2.** The application code stays Go and the interface stays the page in `internal/httpserver/web`.
Wails does not force its own asset pipeline on us: `assetserver.Options.Handler` takes an `http.Handler`, so the webview can
load **the server we already have** — every `/api/*` route, the canvas, the report, unchanged — while the few things a web
page cannot do come from the Go side: the platform's *Open* panel, the platform menu, print, drag-and-drop of photographs
from the Finder/Explorer, and the window's geometry in `QSettings`-style storage.

What it costs, stated plainly: cgo and the platform SDK on every machine that builds it (Xcode CLT here; MSVC + WebView2 on
Windows; `libgtk-3-dev libwebkit2gtk-4.1-dev` on Linux), one build per platform rather than one binary for all three, and
the rendering engine differs per OS (Safari's, Chromium's, WebKitGTK's), so the page must be checked on each. What it buys
is exactly the gap this document kept running into: `Load…` becomes the real *Open* panel (§16.4.7), the report prints from
the system dialog, and the program is one icon instead of a browser tab.

**Landed** (Wails v2.17, `logbook/main.go`, `app.go`, `menu.go`):

- the window loads the page from the mux that already exists (`assetserver.Options.Handler`), so every `/api/*` route, the
  canvas and the report are the same code — nothing in `internal/` changed;
- the menu bar is **ShootersLog · File · Edit · Window · Help**. On macOS the *first* submenu is the application menu, whatever
  it is called — the first build had **File** first, so its items appeared under *Logbook*. The application menu is now
  declared first and explicitly: **ShootersLog** → *Settings…* (⌘, — the **settings screen** below), *Reload Configuration*
  (reads `config.json` again and redraws the page's units), *Quit ShootersLog* (⌘Q). **File** → *New Entry* (⌘N), *Open…* (⌘O,
  a **folder** panel: the logbook itself or one entry, below), *Save* (⌘S), *Save As…* (⇧⌘S, a copy of the record where the
  user chooses). **Help** → *About ShootersLog*, *Open Logbook Folder*. Edit and Window sit between as the platform expects;
- **the preferences screen is in the window**: *ShootersLog ▸ Settings…* shows `config.json` in a monospaced editor with the
  file's path above it. Saving is validated on the Go side (`config.SaveText`: it must be a JSON object of the settings'
  shape) before anything is written, so a broken edit cannot leave settings the program would then use; the error is shown
  in the screen and the file is untouched. A good save reloads and redraws the page (units, load folders, programs);
- **Open… takes a folder, and says what it got.** An entry (a folder with `logbook.json`) opens; a logbook (a folder whose
  children are entries, hidden ones excluded) is adopted and its newest entry shown; anything else is refused with the
  reason. The panel is a *directory* panel, which is the fix for the crash below;
- the menu talks to the page through one event (`menu`) and the page decides what each action does to the record, so the
  browser version and the window cannot drift;
- `Load…` in a page uses the platform's panel when there is a window (the path is read by Go), and the in-page browser
  otherwise; a `logbook.json` dropped on the icon arrives through `mac.OnFileOpen`;
- `LOGBOOK_LOG_REQUESTS=1` logs what the webview asks for: with it, the first window start reported `GET /`, `/app.js`,
  `/style.css`, `/api/config`, `/api/entries`, `/api/entry/…`, the entry's photo — the whole page, served by the program.

Built here as `logbook/build/bin/Logbook.app` (macOS); `.github/workflows/logbook.yml` builds the same window on
`macos-latest`, `ubuntu-24.04` (with `libgtk-3-dev libwebkit2gtk-4.1-dev`) and `windows-latest`, and uploads each.

**The crash that taught the filter rule.** The first *Open File…* killed the program: `SIGABRT`, `NSInvalidArgumentException:
-[__NSArrayM insertObject:atIndex:]: object cannot be nil`, thrown inside `OpenFileDialog` while `RunMainLoop` was on the
stack. Wails hands each filter pattern to macOS's `UTType`: our filter was `"logbook.json"` (a *file name*) and the second
`"*"`, neither of which is an extension, so the type was nil and AppKit threw. The logbook’s file filters are now bare extension
lists (`*.json`, `*.jpg;*.png;*.heic`, `*.csrload;*.grtload;*.dat;*.slload`), the Open panel chooses folders instead of files, and the two
resolutions have tests: `classifyFolder` (`app_test.go`: entry, logbook, strangers, hidden folders) and `config.SaveText`
(`internal/config/config_test.go`: refusals leave the file alone; a good text round-trips through `config.Load`).

**The plan it came from:**

1. `go install github.com/wailsapp/wails/v2/cmd/wails@latest`, `wails doctor`, then a `wails.json` at `logbook/`.
2. `logbook/gui/main.go`: `wails.Run` with `AssetServer: &assetserver.Options{Handler: httpserver.New(root, cfg)}` — the
   existing mux. Nothing in `internal/` changes.
3. `logbook/gui/app.go`: the bindings the page calls when the window exists — `BrowseLoads` (platform panel, replaces the
   in-page browser), `PickPhoto`, `PickChronoFile`, `Export`, `Report` (open the print view), `RevealInFolder`.
4. `app.js` grows one shim: `const native = window.go?.main?.App ?? null`, and `BrowseLoads` is used when `native` exists,
   the `/api/browse` page when it does not — the browser version keeps working for development.
5. Menus (File · Open entry · Import · Report · Quit), window geometry remembered, and the app packaged per platform
   (`wails build` → `.app`, `.exe`, `AppImage`).
6. Tests stay where they are: `go test ./...` for the core, plus a `wails build` in CI on all three runners to prove the
   window compiles on each.

#### 16.9 What v0.1 already shows about the design

- **A page with many targets is the ordinary case, not a special one.** The 50 m Benchrest sheet (25 bulls and a pasted grid)
  is one photo, one page and one target to start: the model never had to be bent.
- **The numbers come out right without the solver.** The 20-shot session imports identically from three formats and its
  sample/population SDs match the device's own summary.
- **The chronograph is genuinely per target.** Nothing in the UI assumes one dataset per page, because the JSON never did.
- **The file is the interface.** Every action the page takes is a read or a write of `logbook.json`; a hand-edited entry opens
  unchanged, which is the test of a document format.

---
*End of Document*
