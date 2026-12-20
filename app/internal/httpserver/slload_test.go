////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.21.0
//   File                  :   slload_test.go
//   Created               :   20 Dec 2026
//   Revised               :   20 Dec 2026 @ 14:30
//
//   Exporting a target's Load card as .slload, reading it back and importing it into another target.
//
//   Functions/Types:
//       func TestSLLoadExportImport()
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
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"logbook/internal/config"
	"logbook/internal/loadfile"
	"logbook/internal/model"
	"logbook/internal/store"
)

func f64p(v float64) *float64 { return &v }

func TestSLLoadExportImport(t *testing.T) {
	root := t.TempDir()
	cfg := config.Default()
	s := store.New(root)
	s.Units = cfg
	if err := s.Ensure(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveRifle(model.Rifle{ID: "r1", Name: "Tika", Caliber: "6.5 Creedmoor", BarrelLengthMm: f64p(610), TwistRateMm: f64p(203.2)}); err != nil {
		t.Fatal(err)
	}
	dir, doc, err := s.Create("2026-12-20", "Range", "G Leonard")
	if err != nil {
		t.Fatal(err)
	}
	load := &model.LoadRef{
		Source: "manual", BulletMake: "Hornady", BulletModel: "ELD-M", BulletLot: "BL1",
		G1BC: f64p(0.78), G7BC: f64p(0.39), BulletLengthMm: f64p(36.5),
		PowderMake: "Vihtavuori", PowderModel: "N555", PowderLot: "PL1",
		Powder:   &model.PowderData{MName: "Vihtavuori", PName: "N555", BulkDensityKgM3: f64p(907)},
		ChargeGr: f64p(41.5), COALMm: f64p(71.12), HeadspaceMm: f64p(59.2), ShoulderMm: f64p(40.1),
		NeckTensionMm: f64p(0.051), NeckWallThicknessMm: f64p(0.33),
		BrassMake: "Lapua", BrassLot: "BA1", CaseLengthMm: f64p(51.69), CaseVolumeMl: f64p(4.32),
		PrimerMake: "CCI", PrimerModel: "BR-4", PrimerLot: "PR1",
		BarrelLengthMm: f64p(610), TwistLengthMm: f64p(203.2), MassGr: f64p(147),
	}
	doc.Entry.Places = []model.ShotPlace{{
		ID: "P1", Label: "100 m", DistanceM: 100, Kind: model.PlacePaper,
		Targets: []model.Target{
			{ID: "T1", Label: "Target 1", Caliber: "6.5 Creedmoor", BulletMm: 6.71, Gun: model.Gun{ID: "r1", Name: "Tika"}, Load: load},
			{ID: "T2", Label: "Target 2", Caliber: "6.5 Creedmoor", BulletMm: 6.71},
		},
	}}
	if err := s.Save(dir, doc); err != nil {
		t.Fatal(err)
	}
	srv := &Server{Store: s, Config: cfg}

	// export to the browser fallback's logbook loads/ library
	body, _ := json.Marshal(map[string]string{"place": "P1", "target": "T1"})
	req := httptest.NewRequest("POST", "/api/load/export/"+dir, bytes.NewReader(body))
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("export status = %d: %s", w.Code, w.Body.String())
	}
	var res struct {
		Path     string                `json:"path"`
		Name     string                `json:"name"`
		Document model.ShootersLogLoad `json:"document"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(res.Path, filepath.Join(root, "loads")) || !strings.HasSuffix(res.Path, ".slload") {
		t.Errorf("exported path = %q", res.Path)
	}
	if _, err := os.Stat(res.Path); err != nil {
		t.Fatalf("exported file missing: %v", err)
	}
	if res.Document.Format != loadfile.SLLoadFormat || res.Document.Caliber != "6.5 Creedmoor" ||
		res.Document.Rifle == nil || res.Document.Rifle.Name != "Tika" || res.Document.Load.ChargeGr == nil ||
		*res.Document.Load.ChargeGr != 41.5 || res.Document.Load.BrassMake != "Lapua" ||
		res.Document.Load.PrimerModel != "BR-4" {
		t.Errorf("exported document = %+v", res.Document)
	}
	if res.Document.Load.Source != "slload" || res.Document.Load.Path != "" {
		t.Errorf("export load source/path = %q / %q", res.Document.Load.Source, res.Document.Load.Path)
	}
	// the local loads/ library is visible to the picker
	list := srv.listLoads()
	found := false
	for _, le := range list {
		if le.Path == res.Path && le.Source == "slload" {
			found = true
		}
	}
	if !found {
		t.Errorf("listLoads does not include the exported .slload: %+v", list)
	}
	b := srv.browse("")
	if b.Path != filepath.Join(root, "loads") {
		t.Errorf("browse start = %q, want local loads/", b.Path)
	}

	// a second export gets a unique name, not an overwrite
	req = httptest.NewRequest("POST", "/api/load/export/"+dir, bytes.NewReader(body))
	w = httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	var res2 struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &res2)
	if w.Code != 200 || res2.Path == res.Path {
		t.Errorf("second export = %d %q (first %q)", w.Code, res2.Path, res.Path)
	}

	// /api/load/read reads the full .slload back
	rb, _ := json.Marshal(map[string]string{"path": res.Path})
	req = httptest.NewRequest("POST", "/api/load/read", bytes.NewReader(rb))
	w = httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("load/read status = %d: %s", w.Code, w.Body.String())
	}
	var info loadfile.Info
	if err := json.Unmarshal(w.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if info.Source != "slload" || info.Load == nil || info.Load.Powder == nil ||
		info.Load.Powder.BulkDensityKgM3 == nil || *info.Load.Powder.BulkDensityKgM3 != 907 ||
		info.Load.HeadspaceMm == nil || *info.Load.HeadspaceMm != 59.2 || info.GunID != "r1" {
		t.Errorf("loaded .slload info = %+v", info)
	}

	// importing it into another target copies it into that entry's loads/ folder
	ib, _ := json.Marshal(map[string]string{"path": res.Path, "place": "P1", "target": "T2"})
	req = httptest.NewRequest("POST", "/api/load/import/"+dir, bytes.NewReader(ib))
	w = httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("load/import status = %d: %s", w.Code, w.Body.String())
	}
	var imported loadfile.Info
	if err := json.Unmarshal(w.Body.Bytes(), &imported); err != nil {
		t.Fatal(err)
	}
	if imported.Source != "slload" || imported.Load == nil || imported.Load.Path != imported.Path ||
		!strings.HasPrefix(imported.Path, "loads/") || !strings.HasSuffix(imported.Path, ".slload") {
		t.Errorf("imported info = %+v", imported)
	}
	if _, err := os.Stat(s.Abs(dir, imported.Path)); err != nil {
		t.Errorf("imported local copy missing: %v", err)
	}
	// the stored load path resolves for the load-source link's file browser
	req = httptest.NewRequest("GET", "/api/load/path/"+dir+"?path="+url.QueryEscape(imported.Path), nil)
	w = httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("load/path status = %d: %s", w.Code, w.Body.String())
	}
	var located struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &located); err != nil {
		t.Fatal(err)
	}
	if located.Path != s.Abs(dir, imported.Path) {
		t.Errorf("load/path = %q, want %q", located.Path, s.Abs(dir, imported.Path))
	}
	req = httptest.NewRequest("GET", "/api/load/path/"+dir+"?path=missing.slload", nil)
	w = httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 404 {
		t.Errorf("missing load path status = %d, want 404", w.Code)
	}

	// a target with no load cannot be exported
	nb, _ := json.Marshal(map[string]string{"place": "P1", "target": "T2"})
	req = httptest.NewRequest("POST", "/api/load/export/"+dir, bytes.NewReader(nb))
	w = httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "no load") {
		t.Errorf("empty load export = %d %q", w.Code, w.Body.String())
	}

	// .slload is not launched in an external reloading program
	if role := programRoleForLoad("x.slload", ""); role != "" {
		t.Errorf(".slload role = %q, want none", role)
	}
	if _, err := srv.openInProgram("", "x.slload"); err == nil || !strings.Contains(err.Error(), ".slload") {
		t.Errorf("openInProgram(.slload) error = %v", err)
	}
}
