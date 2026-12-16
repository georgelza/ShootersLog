////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   store
//   Version               :   0.21.0
//   File                  :   rifles_test.go
//   Created               :   15 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   The rifle library, its photos, its cached shoot history and the logbook bootstrap.
//
//   Functions/Types:
//       func TestRifleLibraryRoundTrip()
//       func TestRiflePhoto()
//       func TestEntryTimestamps()
//       func TestEnsureBootstrap()
//       func TestRifleUsageUpdateAndReset()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package store

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"logbook/internal/config"
	"logbook/internal/model"
)

func TestRifleLibraryRoundTrip(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	list, err := s.LoadRifles()
	if err != nil || len(list) != 0 {
		t.Fatalf("a logbook with no rifles.json should be an empty library: %v %v", list, err)
	}
	saved, err := s.SaveRifle(model.Rifle{ID: "R-1", Name: "Emirates 300 PRC", Caliber: "300 PRC"})
	if err != nil {
		t.Fatalf("SaveRifle: %v", err)
	}
	if len(saved) != 1 || saved[0].Name != "Emirates 300 PRC" {
		t.Fatalf("saved = %+v", saved)
	}
	if saved[0].CreatedAt == "" {
		t.Errorf("a new rifle should get created_at")
	}
	if saved[0].ModifiedAt == "" {
		t.Errorf("a new rifle should get modified_at")
	}
	created := saved[0].CreatedAt
	if _, err := os.Stat(filepath.Join(root, "rifles.json")); err != nil {
		t.Errorf("rifles.json should sit at the logbook root: %v", err)
	}

	// updating keeps created_at and the same id
	saved, err = s.SaveRifle(model.Rifle{ID: "R-1", Name: "Emirates 300 PRC v2", Caliber: "300 PRC", Notes: "rebarrel"})
	if err != nil {
		t.Fatalf("SaveRifle update: %v", err)
	}
	if len(saved) != 1 || saved[0].Name != "Emirates 300 PRC v2" || saved[0].CreatedAt != created || saved[0].Notes != "rebarrel" {
		t.Errorf("updated = %+v", saved)
	}
	if saved[0].ModifiedAt == "" {
		t.Errorf("an updated rifle should get modified_at")
	}

	// adding another and deleting the first
	if _, err := s.SaveRifle(model.Rifle{ID: "R-2", Name: "Tika T3X", Caliber: "6.5CM"}); err != nil {
		t.Fatalf("SaveRifle 2: %v", err)
	}
	list, err = s.DeleteRifle("R-1")
	if err != nil || len(list) != 1 || list[0].ID != "R-2" {
		t.Errorf("after delete = %+v (%v)", list, err)
	}
	raw, _ := os.ReadFile(filepath.Join(root, "rifles.json"))
	if !strings.Contains(string(raw), `"format": 1`) {
		t.Errorf("rifles.json should carry the format: %s", raw)
	}
}

func TestRiflePhoto(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	rel, err := s.SaveRiflePhoto(bytes.NewReader([]byte{0x89, 'P', 'N', 'G'}), "Rifle Photo.PNG")
	if err != nil {
		t.Fatalf("SaveRiflePhoto: %v", err)
	}
	if !strings.HasPrefix(rel, "photos/") || !strings.HasSuffix(rel, ".png") {
		t.Errorf("photo path = %q", rel)
	}
	abs, err := s.RiflePhotoPath(filepath.Base(rel))
	if err != nil {
		t.Fatalf("RiflePhotoPath: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "photos", filepath.Base(rel))); err != nil {
		t.Errorf("photo should live in root photos/: %v", err)
	}
	if abs != filepath.Join(root, "photos", filepath.Base(rel)) {
		t.Errorf("photo path on disk = %q", abs)
	}
	if _, err := s.SaveRiflePhoto(bytes.NewReader([]byte("x")), "not-a-picture.txt"); err == nil {
		t.Errorf("a non-picture should be refused")
	}
	if _, err := s.RiflePhotoPath("../secret.jpg"); err == nil {
		t.Errorf("a traversal name should be refused")
	}
}

// An entry's logbook.json keeps created_at when it is saved again, even if the page's copy has
// lost it; modified_at is stamped on every save.
func TestEntryTimestamps(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	dir, doc, err := s.Create("2026-12-05", "Range", "Shooter")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if doc.CreatedAt == "" || doc.ModifiedAt == "" {
		t.Fatalf("a new entry should carry created_at and modified_at: %+v", doc)
	}
	created := doc.CreatedAt
	doc.CreatedAt = "" // a stale page copy saving later
	doc.Entry.Note = "edited"
	if err := s.Save(dir, doc); err != nil {
		t.Fatalf("Save: %v", err)
	}
	back, err := s.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if back.CreatedAt != created {
		t.Errorf("created_at changed on save: %q -> %q", created, back.CreatedAt)
	}
	if back.ModifiedAt == "" {
		t.Errorf("modified_at should be set on save")
	}
}

// A fresh root gets the minimum logbook shape: the root, data/, photos/, config.json, index.json and
// rifles.json, with empty defaults.
func TestEnsureBootstrap(t *testing.T) {
	root := filepath.Join(t.TempDir(), "newlogbook")
	if _, err := config.Ensure(root); err != nil {
		t.Fatalf("config.Ensure: %v", err)
	}
	s := New(root)
	if err := s.Ensure(); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	for _, p := range []string{
		filepath.Join(root, "config.json"),
		filepath.Join(root, "index.json"),
		filepath.Join(root, "rifles.json"),
		filepath.Join(root, "photos"),
		filepath.Join(root, "data"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("bootstrap should create %s: %v", p, err)
		}
	}
	list, err := s.LoadRifles()
	if err != nil || len(list) != 0 {
		t.Errorf("a fresh rifles.json should be an empty library: %v %v", list, err)
	}
	raw, _ := os.ReadFile(filepath.Join(root, "index.json"))
	if strings.TrimSpace(string(raw)) != "[]" {
		t.Errorf("a fresh index.json should be [], got %q", raw)
	}
}

// The rifle's cached shoot history: Update adds only entries not yet reflected, Count (reset)
// clears and scans every entry again, counting the holes on targets linked to that rifle.
func TestRifleUsageUpdateAndReset(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	if _, err := s.SaveRifle(model.Rifle{ID: "R-1", Name: "Rifle one"}); err != nil {
		t.Fatalf("SaveRifle: %v", err)
	}
	mk := func(dir, date, loc, id string, shots int) {
		d := &model.Document{Format: 1, App: "test"}
		impacts := make([]model.Impact, 0, shots)
		for i := 0; i < shots; i++ {
			impacts = append(impacts, model.Impact{N: i + 1})
		}
		// an ignored hole is marked out of the group and must not count as a shot
		impacts = append(impacts, model.Impact{N: shots + 1, Ignored: true})
		d.Entry = model.Entry{
			ID: id, Folder: dir, Date: date, Shooter: "S",
			Location: model.Location{Name: loc},
			Places: []model.ShotPlace{{
				ID: "P-1", Label: "50 m", DistanceM: 50,
				Targets: []model.Target{
					{ID: "T-1", Label: "Target 1", Gun: model.Gun{ID: "R-1"}, Impacts: impacts},
					{ID: "T-2", Label: "Target 2", Gun: model.Gun{ID: "R-2"}, Impacts: []model.Impact{{N: 1}}},
				},
			}},
		}
		if err := s.Save(dir, d); err != nil {
			t.Fatalf("Save %s: %v", dir, err)
		}
	}
	mk("e1", "2026-12-05", "Range A", "E-1", 3)
	mk("e2", "2026-12-06", "Range B", "E-2", 2)

	list, r, err := s.UpdateRifleUsage("R-1", false)
	if err != nil {
		t.Fatalf("UpdateRifleUsage: %v", err)
	}
	if len(r.ShotUsage) != 2 || r.ShotCount != 5 || r.ShotCountUpdatedAt == "" {
		t.Errorf("first update = %+v (list %d)", r, len(list))
	}
	if r.ShotUsage[0].Date != "2026-12-05" || r.ShotUsage[0].Shots != 3 || r.ShotUsage[1].Shots != 2 {
		t.Errorf("usage rows = %+v", r.ShotUsage)
	}

	// a new entry: Update adds only that one
	mk("e3", "2026-12-07", "Range C", "E-3", 4)
	_, r, err = s.UpdateRifleUsage("R-1", false)
	if err != nil {
		t.Fatalf("second update: %v", err)
	}
	if len(r.ShotUsage) != 3 || r.ShotCount != 9 {
		t.Errorf("incremental update = %+v", r)
	}
	// Count (reset) clears and rescans everything, picking up a changed entry too
	mk("e1", "2026-12-05", "Range A", "E-1", 5)
	_, r, err = s.UpdateRifleUsage("R-1", true)
	if err != nil {
		t.Fatalf("reset update: %v", err)
	}
	if len(r.ShotUsage) != 3 || r.ShotCount != 11 || r.ShotUsage[0].Shots != 5 {
		t.Errorf("reset update = %+v", r)
	}
}
