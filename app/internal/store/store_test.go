////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   store
//   Version               :   0.22.7.1
//   File                  :   store_test.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   The document round-trip, the units, the index, the sessions and the entry directories.
//
//   Functions/Types:
//       func TestFolderName()
//       func TestImportChronoInPlace()
//       func TestImportHEIC()
//       func TestUnitsRoundTrip()
//       func near()
//       func ptr()
//       func TestFoldSessions()
//       func keptWith()
//       func TestFolderForIsTheNameThatWillBeUsed()
//       func TestIndexListsPagesAndTheirTargets()
//       func TestImportLoadFile()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package store

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"logbook/internal/config"
	"logbook/internal/model"
)

func TestFolderName(t *testing.T) {
	cases := []struct{ date, loc, shooter, want string }{
		{"2026-12-12", "Matroosberg", "GLeonard", "12122026_Matroosberg_GLeonard"},
		{"2026-12-09", "Bisley Range", "G. Smit", "09122026_Bisley_Range_G._Smit"},
		{"2026-01-02", "Krokodilspruit/Range", "A B", "02012026_Krokodilspruit_Range_A_B"},
	}
	for _, c := range cases {
		if got := FolderName(c.date, c.loc, c.shooter); got != c.want {
			t.Errorf("FolderName(%q,%q,%q) = %q, want %q", c.date, c.loc, c.shooter, got, c.want)
		}
	}
}

// Importing a file that already lives in chrono/ must not truncate it.
func TestImportChronoInPlace(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	dir, _, err := s.Create("2026-12-12", "Matroosberg", "GLeonard")
	if err != nil {
		t.Fatal(err)
	}
	src := "../../testdata/garmin-20.csv"
	data, err := os.ReadFile(src)
	if err != nil {
		t.Skip("no fixture")
	}
	dst := filepath.Join(root, "data", dir, "chrono", "garmin-20.csv")
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ImportChrono(dir, dst, ""); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(data) {
		t.Fatalf("file truncated: %d bytes, was %d", len(after), len(data))
	}
}

// A HEIC photo is kept as uploaded and a JPEG working copy is made beside it.
func TestImportHEIC(t *testing.T) {
	if _, err := exec.LookPath("sips"); err != nil {
		if _, err := exec.LookPath("heif-convert"); err != nil {
			t.Skip("no HEIC converter on this machine")
		}
	}
	src := "../../12122026_Matroosberg_GLeonard/source_artefacts/IMG_0539.HEIC"
	if _, err := os.Stat(src); err != nil {
		t.Skip("no HEIC sample")
	}
	root := t.TempDir()
	s := New(root)
	dir, _, err := s.Create("2026-12-12", "Matroosberg", "GLeonard")
	if err != nil {
		t.Fatal(err)
	}
	photo, source, name, err := s.ImportPhoto(dir, "P1", src)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Ext(photo) != ".jpg" {
		t.Errorf("working photo = %q, want a .jpg", photo)
	}
	if filepath.Ext(source) != ".heic" {
		t.Errorf("original = %q, want the .heic", source)
	}
	if name != "IMG_0539.HEIC" {
		t.Errorf("original name = %q", name)
	}
	if _, err := os.Stat(s.Abs(dir, photo)); err != nil {
		t.Errorf("working copy missing: %v", err)
	}
}

// The document's own units are used on write and honoured on read, and the pixel coordinates are
// never touched by the conversion.
func TestUnitsRoundTrip(t *testing.T) {
	root := t.TempDir()
	cfg, err := config.Ensure(root)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Units["velocity"] = "fps"
	cfg.Units["length"] = "in"
	if err := cfg.Save(root); err != nil {
		t.Fatal(err)
	}
	s := New(root)
	s.Units = cfg

	dir, doc, err := s.Create("2026-01-02", "Range", "AB")
	if err != nil {
		t.Fatal(err)
	}
	doc.Entry.Places = []model.ShotPlace{{
		ID: "P1", DistanceM: 100, PxPerMm: 6.7,
		Reference: model.Reference{From: model.Point{X: 123, Y: 456}, To: model.Point{X: 789, Y: 321}, LengthMm: 25.4},
		Targets: []model.Target{{
			ID: "T1", BulletMm: 7.82, Panel: model.Placement{X: 0.62, Y: 0.06, Scale: 1},
			Load:    &model.LoadRef{Source: "manual", ShoulderMm: ptr(38.1), CaseVolumeMl: ptr(60.0), PowderFillPct: ptr(92.35)},
			Impacts: []model.Impact{{N: 1, Xmm: -25.4, Ymm: 12.7}},
		}},
	}}
	if err := s.Save(dir, doc); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(filepath.Join(root, "data", dir, "logbook.json"))
	if err != nil {
		t.Fatal(err)
	}
	var seen map[string]any
	if err := json.Unmarshal(raw, &seen); err != nil {
		t.Fatal(err)
	}
	if _, ok := seen["units"]; !ok {
		t.Error("the document does not record its units")
	}
	if !strings.Contains(string(raw), `"velocity"`) && !strings.Contains(string(raw), `"distance"`) {
		t.Error("expected unit-neutral keys in the file")
	}

	back, err := s.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := back.Entry.Places[0]
	if !near(p.DistanceM, 100, 1e-9) || !near(p.Reference.LengthMm, 25.4, 1e-9) {
		t.Errorf("length round-trip: distance %v, reference %v", p.DistanceM, p.Reference.LengthMm)
	}
	if p.Reference.From.X != 123 || p.Reference.From.Y != 456 || p.Reference.To.X != 789 {
		t.Errorf("pixel coordinates were converted: %+v", p.Reference)
	}
	tg := p.Targets[0]
	if tg.Panel.X != 0.62 || tg.Panel.Y != 0.06 {
		t.Errorf("panel placement was converted: %+v", tg.Panel)
	}
	if !near(tg.Impacts[0].Xmm, -25.4, 1e-9) || !near(tg.BulletMm, 7.82, 1e-9) {
		t.Errorf("impact round-trip: %+v", tg.Impacts[0])
	}
	// the load's shoulder travels as a length (written in inches, read back in millimetres) and the
	// case volume as millilitres or grains of water
	if tg.Load == nil || tg.Load.ShoulderMm == nil || !near(*tg.Load.ShoulderMm, 38.1, 1e-9) {
		t.Errorf("shoulder round-trip: %+v", tg.Load)
	}
	if tg.Load.CaseVolumeMl == nil || !near(*tg.Load.CaseVolumeMl, 60.0, 1e-9) {
		t.Errorf("case volume round-trip: %+v", tg.Load)
	}
	if tg.Load.PowderFillPct == nil || !near(*tg.Load.PowderFillPct, 92.35, 1e-9) {
		t.Errorf("powder fill round-trip: %+v", tg.Load)
	}
	if !strings.Contains(string(raw), `"powderFill_percent": 92.35`) {
		t.Errorf("the powder fill percentage should be stored: %s", raw)
	}
	if !strings.Contains(string(raw), `"shoulder": 1.5`) {
		t.Errorf("the shoulder should be written in inches: %s", raw)
	}
}

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func ptr(v float64) *float64 { return &v }

// The same chronograph session saved as a CSV, an XLSX and a FIT file is one session. Importing the
// three must leave one dataset (with three files), and every page must point at it.
func TestFoldSessions(t *testing.T) {
	shots := func(times bool) []model.ChronoShot {
		out := make([]model.ChronoShot, 0, 3)
		for i, v := range []float64{806.3, 801.0, 799.4} {
			s := model.ChronoShot{N: i + 1, Velocity: v}
			if times {
				c := model.Clock(fmt.Sprintf("07:50:%02d", 55+i))
				s.Time = &c
			}
			out = append(out, s)
		}
		return out
	}
	csv := model.Dataset{ID: "csv", File: "chrono/s.csv", Format: "garmin-xero/csv", Shots: shots(true)}
	xlsx := model.Dataset{ID: "xlsx", File: "chrono/s.xlsx", Format: "garmin-xero/xlsx", Shots: shots(true)}
	fit := model.Dataset{ID: "fit", File: "chrono/s.fit", Format: "garmin-xero/fit", Shots: shots(false)}
	other := model.Dataset{ID: "other", File: "chrono/o.csv", Format: "garmin-xero/csv",
		Shots: []model.ChronoShot{{N: 1, Velocity: 900}}}

	merged, renamed := FoldSessions([]model.Dataset{csv, xlsx, fit, other})
	if len(merged) != 2 {
		t.Fatalf("expected 2 sessions, got %d: %+v", len(merged), merged)
	}
	keep := merged[0]
	if keep.ID != "csv" {
		t.Errorf("the session that carries the times should survive, got %q", keep.ID)
	}
	if len(keep.Files) != 3 {
		t.Errorf("the session should list its three files, got %v", keep.Files)
	}
	if renamed["xlsx"] != "csv" || renamed["fit"] != "csv" {
		t.Errorf("folded ids should point at the survivor: %v", renamed)
	}

	doc := &model.Document{}
	doc.Entry.Places = []model.ShotPlace{{Targets: []model.Target{
		{Dataset: "fit", Impacts: []model.Impact{{N: 1, Dataset: "fit", DatasetShot: 1}}},
		{Dataset: "other", Impacts: []model.Impact{{N: 1, Dataset: "other", DatasetShot: 1}}},
	}}}
	RepointTargets(doc, renamed)
	if got := doc.Entry.Places[0].Targets[0].Dataset; got != "csv" {
		t.Errorf("a page on a folded dataset should follow it, got %q", got)
	}
	if got := doc.Entry.Places[0].Targets[0].Impacts[0].Dataset; got != "csv" {
		t.Errorf("a hole's own dataset should follow the fold, got %q", got)
	}
	if got := doc.Entry.Places[0].Targets[1].Dataset; got != "other" {
		t.Errorf("an unrelated dataset must not move, got %q", got)
	}
	if got := doc.Entry.Places[0].Targets[1].Impacts[0].Dataset; got != "other" {
		t.Errorf("an unrelated hole dataset must not move, got %q", got)
	}

	// one file of the session can go without losing the session
	left := []model.Dataset{keptWith(keep, "chrono/s.xlsx", "chrono/s.fit")}
	if got := left[0].Files; len(got) != 2 || got[0] != "chrono/s.xlsx" {
		t.Errorf("the remaining files should stay, got %v", got)
	}
}

func keptWith(d model.Dataset, files ...string) model.Dataset {
	d.Files = files
	d.File = files[0]
	return d
}

// The directory a rename would produce is the same name RenameEntry makes, and a name already in
// use gains _2 rather than overwriting the entry that has it.
func TestFolderForIsTheNameThatWillBeUsed(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	s.Units = config.Default()
	dir, _, err := s.Create("2026-12-12", "Vlakplaas", "G Leonard")
	if err != nil {
		t.Fatal(err)
	}
	want := "12122026_Vlakplaas_G_Leonard"
	if dir != want {
		t.Fatalf("Create made %q, want %q", dir, want)
	}
	// an entry keeps its own directory
	if got := s.FolderFor(dir, "2026-12-12", "Vlakplaas", "G Leonard"); got != dir {
		t.Errorf("FolderFor on its own entry = %q, want %q", got, dir)
	}
	// a name already in use gains _2 rather than overwriting that entry
	if got := s.FolderFor("another-entry", "2026-12-12", "Vlakplaas", "G Leonard"); got != want+"_2" {
		t.Errorf("a taken name should gain _2, got %q", got)
	}
	if _, _, err := s.Create("2026-12-12", "Vlakplaas", "G Leonard"); err != nil {
		t.Fatal(err)
	}
	if got := s.FolderFor("another-entry", "2026-12-12", "Vlakplaas", "G Leonard"); got != want+"_3" {
		t.Errorf("the next free name should be _3, got %q", got)
	}
}

// index.json lists each page of an entry with its targets beneath it, not two counts.
func TestIndexListsPagesAndTheirTargets(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	s.Units = config.Default()
	dir, doc, err := s.Create("2026-12-12", "Vlakplaas", "G Leonard")
	if err != nil {
		t.Fatal(err)
	}
	doc.Entry.Places = []model.ShotPlace{
		{ID: "P-1", Label: "page1 50 m", DistanceM: 50, Photo: "source_artefacts/P-1.jpg",
			Targets: []model.Target{
				{ID: "T-1", Label: "Target 1", Caliber: "6.5CM", Dataset: "ds1",
					Impacts: []model.Impact{{N: 1}, {N: 2}}},
				{ID: "T-2", Label: "Target 2"},
			}},
		{ID: "P-2", Label: "page2 100 m", DistanceM: 100,
			Targets: []model.Target{{ID: "T-3", Label: "Target 1"}}},
	}
	if err := s.Save(dir, doc); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var idx struct {
		Entries []Summary `json:"entries"`
		Rifles  []string  `json:"rifles"`
	}
	if err := json.Unmarshal(raw, &idx); err != nil {
		t.Fatal(err)
	}
	if len(idx.Entries) != 1 {
		t.Fatalf("expected one entry, got %d", len(idx.Entries))
	}
	e := idx.Entries[0]
	if len(e.Pages) != 2 {
		t.Fatalf("pages should be a list, got %+v", e.Pages)
	}
	p := e.Pages[0]
	if p.Label != "page1 50 m" || p.DistanceM != 50 || p.Photo != "source_artefacts/P-1.jpg" {
		t.Errorf("page summary is wrong: %+v", p)
	}
	if len(p.Targets) != 2 || p.Targets[0].ID != "T-1" || p.Targets[0].Holes != 2 ||
		p.Targets[0].Caliber != "6.5CM" || p.Targets[0].Dataset != "ds1" {
		t.Errorf("targets should sit under their page: %+v", p.Targets)
	}
	if e.Targets != 3 || e.Holes != 2 {
		t.Errorf("totals: targets %d holes %d, want 3 and 2", e.Targets, e.Holes)
	}
	if len(e.Pages[1].Targets) != 1 || e.Pages[1].DistanceM != 100 {
		t.Errorf("second page: %+v", e.Pages[1])
	}
}

// Choosing a load file copies it into the entry, under loads/<target page>/<target>/, so the
// original used stays with the record even if the source file changes later.
func TestImportLoadFile(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "300prc_1.csrload")
	if err := os.WriteFile(src, []byte("<ChamberSimReloaded/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := "12122026_Range_Shooter"
	rel, err := s.ImportLoadFile(dir, "page1 50 m", "Target 1", src)
	if err != nil {
		t.Fatalf("ImportLoadFile: %v", err)
	}
	wantRel := "loads/page1 50 m/Target 1/300prc_1.csrload"
	if rel != wantRel {
		t.Errorf("relative path = %q, want %q", rel, wantRel)
	}
	abs := s.Abs(dir, rel)
	got, err := os.ReadFile(abs)
	if err != nil || string(got) != "<ChamberSimReloaded/>" {
		t.Errorf("copied file = %q (%v)", got, err)
	}
	// the source changing afterwards does not change the local copy
	if err := os.WriteFile(src, []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(abs)
	if string(got) != "<ChamberSimReloaded/>" {
		t.Errorf("local copy changed with the source: %q", got)
	}
	// importing the local copy again is a no-op, not an error
	if rel2, err := s.ImportLoadFile(dir, "page1 50 m", "Target 1", abs); err != nil || rel2 != wantRel {
		t.Errorf("re-import = %q (%v)", rel2, err)
	}
}

// An entry data pack is a whole entry directory: importing it copies the document and every
// artefact into this logbook's data/ folder, leaves the source alone, and gives a colliding
// folder a unique name.
func TestImportEntryPack(t *testing.T) {
	srcRoot := t.TempDir()
	src := New(srcRoot)
	src.Units = config.Default()
	srcDir, _, err := src.Create("2026-12-12", "Matroos", "GLeonard")
	if err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(srcRoot, "data", srcDir)
	for rel, content := range map[string]string{
		"source_artefacts/photo.jpg":            "photo-bytes",
		"chrono/session.csv":                    "shot,velocity\n1,800\n",
		"loads/page1/Target 1/load.csrload":     "<load/>",
		"output_artefacts/page1_t1_overlay.png": "png-bytes",
	} {
		path := filepath.Join(entry, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	dstRoot := t.TempDir()
	dst := New(dstRoot)
	dst.Units = config.Default()
	if err := dst.Ensure(); err != nil {
		t.Fatal(err)
	}
	got, err := dst.ImportEntryPack(entry)
	if err != nil {
		t.Fatalf("ImportEntryPack: %v", err)
	}
	if got != srcDir {
		t.Errorf("imported dir = %q, want %q", got, srcDir)
	}
	for rel, want := range map[string]string{
		"source_artefacts/photo.jpg":            "photo-bytes",
		"chrono/session.csv":                    "shot,velocity\n1,800\n",
		"loads/page1/Target 1/load.csrload":     "<load/>",
		"output_artefacts/page1_t1_overlay.png": "png-bytes",
	} {
		b, err := os.ReadFile(filepath.Join(dstRoot, "data", got, filepath.FromSlash(rel)))
		if err != nil || string(b) != want {
			t.Errorf("copied %s = %q, err %v", rel, string(b), err)
		}
	}
	loaded, err := dst.Load(got)
	if err != nil {
		t.Fatalf("Load imported: %v", err)
	}
	if loaded.Entry.Folder != got || loaded.Entry.Date != "2026-12-12" || loaded.Entry.Location.Name != "Matroos" {
		t.Errorf("imported document = %+v", loaded.Entry)
	}
	if entries, err := dst.Entries(); err != nil || len(entries) != 1 || entries[0].Dir != got {
		t.Errorf("index after import = %+v, %v", entries, err)
	}
	// the source is untouched
	if _, err := os.Stat(filepath.Join(entry, "logbook.json")); err != nil {
		t.Errorf("source entry disappeared: %v", err)
	}

	// a second import of the same pack conflicts on the canonical folder name; changing the
	// shooter (or location) resolves it
	if _, err := dst.ImportEntryPack(entry); err == nil {
		t.Fatal("a colliding entry folder must return a conflict")
	} else if pe, ok := err.(*EntryPackError); !ok || pe.Kind != "conflict" || pe.Dir != srcDir {
		t.Errorf("conflict error = %#v", err)
	}
	again, err := dst.ImportEntryPack(entry, EntryPackEdit{Shooter: "Other Shooter"})
	if err != nil {
		t.Fatalf("ImportEntryPack with new shooter: %v", err)
	}
	if again == srcDir || !strings.HasPrefix(again, "12122026_Matroos_Other_Shooter") {
		t.Errorf("collision-resolved import dir = %q", again)
	}
	if entries, err := dst.Entries(); err != nil || len(entries) != 2 {
		t.Errorf("two entries expected after second import: %+v, %v", entries, err)
	}
	// validation failures name the offending field
	bad := filepath.Join(t.TempDir(), "bad")
	if err := os.MkdirAll(bad, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bad, "logbook.json"), []byte(`{"format":1,"entry":{"id":"E","date":"not-a-date","shooter":"S","location":{"name":"L"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := dst.ImportEntryPack(bad); err == nil {
		t.Error("an invalid entry date must be refused")
	} else if pe, ok := err.(*EntryPackError); !ok || pe.Kind != "validation" || pe.Field != "entry.date" {
		t.Errorf("validation error = %#v", err)
	}

	// a folder without a document, or a folder already inside data/, is refused
	if _, err := dst.ImportEntryPack(t.TempDir()); err == nil {
		t.Error("a folder without logbook.json must be refused")
	}
	if _, err := dst.ImportEntryPack(filepath.Join(dstRoot, "data", got)); err == nil {
		t.Error("an entry already in this logbook's data folder must be refused")
	}
}

// An empty logbook lists no entries as an empty JSON array, never null: a first start must open
// the page (and its Getting Started guide) without a client-side iteration error.
func TestEntriesEmptyIsEmptySlice(t *testing.T) {
	s := New(t.TempDir())
	list, err := s.Entries()
	if err != nil {
		t.Fatalf("Entries: %v", err)
	}
	if list == nil || len(list) != 0 {
		t.Errorf("empty logbook Entries() = %#v, want empty non-nil slice", list)
	}
}
