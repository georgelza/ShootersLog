////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.21.0
//   File                  :   quickload_test.go
//   Created               :   20 Dec 2026
//   Revised               :   20 Dec 2026 @ 17:00
//
//   Importing a QuickLOAD .dat load into a target: the local copy, the returned fields, the picker
//   source tag and the refusal of a .dat that is not a QuickLOAD load.
//
//   Functions/Types:
//       func TestImportQuickLoadDat()
//       func TestImportRejectsNonQuickLoadDat()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"logbook/internal/config"
	"logbook/internal/loadfile"
	"logbook/internal/model"
	"logbook/internal/store"
)

const quickLoadFixture = "pattyp=.300 WSM (CIP)\r\n" +
	"bultyp=.308, 180, Brenneke TOG\r\n" +
	"pulver=Norma MRP\r\n" +
	"buldia=0.308\r\n" +
	"bulgew=180\r\n" +
	"bullen=1.25\r\n" +
	"hullen=2.1\r\n" +
	"patlan=2.86\r\n" +
	"volful=79.5\r\n" +
	"mulbc1=0.35\r\n" +
	"laflen=24\r\n" +
	"powwht=62.5\r\n"

func TestImportQuickLoadDat(t *testing.T) {
	root := t.TempDir()
	cfg := config.Default()
	s := store.New(root)
	s.Units = cfg
	if err := s.Ensure(); err != nil {
		t.Fatal(err)
	}
	dir, doc, err := s.Create("2026-12-20", "Range", "G Leonard")
	if err != nil {
		t.Fatal(err)
	}
	doc.Entry.Places = []model.ShotPlace{{
		ID: "P1", Label: "100 m", DistanceM: 100, Kind: model.PlacePaper,
		Targets: []model.Target{{ID: "T1", Label: "Target 1"}},
	}}
	if err := s.Save(dir, doc); err != nil {
		t.Fatal(err)
	}
	srcDir := filepath.Join(t.TempDir(), "QuickLOAD loads")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(srcDir, "300 WSM 180 TOG.dat")
	if err := os.WriteFile(src, []byte(quickLoadFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg.Loads.Roots = []string{srcDir}
	srv := &Server{Store: s, Config: cfg}

	// the picker offers .dat as a QuickLOAD load
	exts := srv.loadExtensions()
	hasDat := false
	for _, e := range exts {
		if strings.EqualFold(e, ".dat") {
			hasDat = true
		}
	}
	if !hasDat {
		t.Errorf("load extensions = %v, want .dat", exts)
	}
	found := false
	for _, le := range srv.listLoads() {
		if le.Path == src && le.Source == "quickload" {
			found = true
		}
	}
	if !found {
		t.Errorf("listLoads missing QuickLOAD .dat: %+v", srv.listLoads())
	}
	if b := srv.browse(srcDir); len(b.Files) != 1 || b.Files[0].Source != "quickload" {
		t.Errorf("browse(%s) files = %+v", srcDir, b.Files)
	}

	body, _ := json.Marshal(map[string]string{"path": src, "place": "P1", "target": "T1"})
	req := httptest.NewRequest("POST", "/api/load/import/"+dir, bytes.NewReader(body))
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("import status = %d: %s", w.Code, w.Body.String())
	}
	var info loadfile.Info
	if err := json.Unmarshal(w.Body.Bytes(), &info); err != nil {
		t.Fatalf("import JSON: %v", err)
	}
	if info.Source != "quickload" || info.Caliber != "300 WSM" || info.BulletMake != "Brenneke" ||
		info.BulletType != "TOG" || info.Propellant != "Norma MRP" {
		t.Errorf("imported info = %+v", info)
	}
	if info.Charge == nil || *info.Charge != 62.5 || info.BulletMass == nil || *info.BulletMass != 180 {
		t.Errorf("charge/mass = %v / %v", info.Charge, info.BulletMass)
	}
	if !strings.HasPrefix(info.Path, "loads/") || !strings.HasSuffix(info.Path, ".dat") {
		t.Errorf("local copy path = %q", info.Path)
	}
	local := s.Abs(dir, info.Path)
	if _, err := os.Stat(local); err != nil {
		t.Errorf("local copy missing: %v", err)
	}
}

func TestImportRejectsNonQuickLoadDat(t *testing.T) {
	root := t.TempDir()
	cfg := config.Default()
	s := store.New(root)
	s.Units = cfg
	if err := s.Ensure(); err != nil {
		t.Fatal(err)
	}
	dir, doc, err := s.Create("2026-12-20", "Range", "G Leonard")
	if err != nil {
		t.Fatal(err)
	}
	doc.Entry.Places = []model.ShotPlace{{
		ID: "P1", Label: "100 m", DistanceM: 100, Kind: model.PlacePaper,
		Targets: []model.Target{{ID: "T1", Label: "Target 1"}},
	}}
	if err := s.Save(dir, doc); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(t.TempDir(), "notes.dat")
	if err := os.WriteFile(bad, []byte("hello=world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := &Server{Store: s, Config: cfg}
	body, _ := json.Marshal(map[string]string{"path": bad, "place": "P1", "target": "T1"})
	req := httptest.NewRequest("POST", "/api/load/import/"+dir, bytes.NewReader(body))
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "not a QuickLOAD load file") {
		t.Errorf("status = %d, body = %s", w.Code, w.Body.String())
	}
	local := s.Abs(dir, "loads/100 m/Target 1/notes.dat")
	if _, err := os.Stat(local); err == nil {
		t.Errorf("rejected .dat should not stay in the entry: %s", local)
	}
}
