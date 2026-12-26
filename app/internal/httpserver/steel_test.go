////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.22.7.1
//   File                  :   steel_test.go
//   Created               :   18 Dec 2026
//   Revised               :   18 Dec 2026
//
//   Steel target pages: no paper geometry or group statistics, but chronograph values and hit/miss.
//
//   Functions/Types:
//       func TestSteelReportAndDerived()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"logbook/internal/config"
	"logbook/internal/model"
	"logbook/internal/store"
)

func steelTestServer(t *testing.T) (*Server, string, *model.Document) {
	t.Helper()
	root := t.TempDir()
	cfg := config.Default()
	s := store.New(root)
	s.Units = cfg
	if err := s.Ensure(); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	dir, doc, err := s.Create("2026-12-12", "Matroosberg", "G Leonard")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	doc.Entry.Datasets = []model.Dataset{{
		ID: "D1", Name: "steel string", File: "chrono/steel.csv",
		Shots: []model.ChronoShot{
			{N: 1, Velocity: 800},
			{N: 2, Velocity: 810},
		},
	}}
	doc.Entry.Places = []model.ShotPlace{{
		ID: "P1", Label: "300 m", DistanceM: 300, Kind: model.PlaceSteel,
		Targets: []model.Target{{
			ID: "T1", Label: "Plate 1", Caliber: "300 PRC", Dataset: "D1", First: 1,
			Impacts: []model.Impact{
				{N: 1, DatasetShot: 1, Hit: true},
				{N: 2, DatasetShot: 2}, // miss
			},
		}},
	}}
	if err := s.Save(dir, doc); err != nil {
		t.Fatalf("Save: %v", err)
	}
	return &Server{Store: s, Config: cfg}, dir, doc
}

func TestSteelReportAndDerived(t *testing.T) {
	srv, dir, doc := steelTestServer(t)

	dv := derive(doc)["P1"]["T1"]
	if dv.Group.Count != 0 {
		t.Errorf("steel should have no group count, got %d", dv.Group.Count)
	}
	if dv.Session.Count != 2 {
		t.Errorf("steel chronograph session count = %d, want 2 (hit and miss both count)", dv.Session.Count)
	}
	if dv.Session.Average == nil || *dv.Session.Average != 805 {
		t.Errorf("steel session average = %v, want 805 m/s", dv.Session.Average)
	}

	req := httptest.NewRequest("GET", "/report/"+dir, nil)
	w := httptest.NewRecorder()
	srv.handleReport(w, req)
	if w.Code != 200 {
		t.Fatalf("report status = %d: %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	for _, want := range []string{"steel / plate", "shots", "hits", "misses", "hit %", ">hit<", ">miss<", "Plate 1"} {
		if !strings.Contains(body, want) {
			t.Errorf("steel report missing %q", want)
		}
	}
	for _, gone := range []string{"W / H", "CEP", `alt="300 m · Plate 1"`} {
		if strings.Contains(body, gone) {
			t.Errorf("steel report should not contain %q", gone)
		}
	}

	if _, err := srv.export(dir, doc, "P1", "T1", true); err == nil || !strings.Contains(err.Error(), "no overlay") {
		t.Errorf("steel overlay export should be refused, got %v", err)
	}

	rtf, err := srv.ReportRTF(dir)
	if err != nil {
		t.Fatalf("ReportRTF: %v", err)
	}
	if !strings.Contains(string(rtf), "steel / plate") || !strings.Contains(string(rtf), "Plate 1") {
		t.Errorf("steel RTF missing the steel report content")
	}
}

// A steel plate can record shots without any chronograph data: rows unlinked from a chronograph
// record (datasetShot: -1) still count as shots and hits/misses, contribute no chronograph
// readings, and stay as unlinked rows when saved and read back.
func TestSteelUnlinkedShotsWithoutChronograph(t *testing.T) {
	srv, dir, doc := steelTestServer(t)
	doc.Entry.Datasets = nil
	doc.Entry.Places[0].Targets[0].Dataset = ""
	doc.Entry.Places[0].Targets[0].First = 0
	doc.Entry.Places[0].Targets[0].Impacts = []model.Impact{
		{N: 1, DatasetShot: -1, Hit: true},
		{N: 2, DatasetShot: -1}, // miss
	}
	if err := srv.Store.Save(dir, doc); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := srv.Store.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(loaded.Entry.Places) != 1 || len(loaded.Entry.Places[0].Targets) != 1 ||
		len(loaded.Entry.Places[0].Targets[0].Impacts) != 2 ||
		loaded.Entry.Places[0].Targets[0].Impacts[0].DatasetShot != -1 ||
		!loaded.Entry.Places[0].Targets[0].Impacts[0].Hit {
		t.Errorf("unlinked steel rows did not round-trip: %+v", loaded.Entry.Places)
	}
	dv := derive(doc)["P1"]["T1"]
	if dv.Group.Count != 0 || dv.Session.Count != 0 {
		t.Errorf("unlinked steel shots should have no group or chronograph session: group=%d session=%d", dv.Group.Count, dv.Session.Count)
	}
	if len(dv.Speeds) != 2 || dv.Speeds[0].Velocity != nil || dv.Speeds[0].Time != nil || dv.Speeds[0].Shot != 0 {
		t.Errorf("unlinked steel rows should have no velocity/time/shot: %+v", dv.Speeds)
	}
	req := httptest.NewRequest("GET", "/report/"+dir, nil)
	w := httptest.NewRecorder()
	srv.handleReport(w, req)
	if w.Code != 200 {
		t.Fatalf("report status = %d: %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	for _, want := range []string{"steel / plate", "chrono file: <b>—</b>", ">hit<", ">miss<"} {
		if !strings.Contains(body, want) {
			t.Errorf("steel report missing %q", want)
		}
	}
}

// Plate visualization pictures live in the entry's photos/ folder but must not clutter the
// Photos library list beside the entry's own pictures.
func TestSteelVisualNotInPhotosLibrary(t *testing.T) {
	srv, dir, _ := steelTestServer(t)
	srcDir := t.TempDir()
	plate := filepath.Join(srcDir, "plate.png")
	if err := os.WriteFile(plate, []byte("plate"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.Store.SaveSteelVisual(dir, "T1", plate); err != nil {
		t.Fatalf("SaveSteelVisual: %v", err)
	}
	photo := filepath.Join(srcDir, "holiday.png")
	if err := os.WriteFile(photo, []byte("photo"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.Store.ImportFile(dir, "photos", photo, "holiday.png"); err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	req := httptest.NewRequest("GET", "/api/photos/"+dir, nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("photos status = %d: %s", w.Code, w.Body.String())
	}
	var list []PhotoFile
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("photos JSON: %v", err)
	}
	var names []string
	for _, f := range list {
		names = append(names, f.Name)
	}
	if len(names) != 1 || names[0] != "holiday.png" {
		t.Errorf("Photos library = %v, want only holiday.png (no steel visual)", names)
	}
}
