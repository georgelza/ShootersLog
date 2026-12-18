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
	if saved[0].Dir == "" {
		t.Errorf("a saved rifle should report its rifles/ folder")
	}
	if _, err := os.Stat(filepath.Join(root, "rifles", saved[0].Dir, "rifle.json")); err != nil {
		t.Errorf("rifle.json should sit under rifles/<name>_<caliber>/: %v", err)
	}

	// updating keeps created_at and the same id
	saved, err = s.SaveRifle(model.Rifle{ID: "R-1", Name: "Emirates 300 PRC v2", Caliber: "300 PRC", Notes: "rebarrel",
		GunLicenseIssueDate: "2026-01-15", GunLicenseExpiryDate: "2027-01-15"})
	if err != nil {
		t.Fatalf("SaveRifle update: %v", err)
	}
	if len(saved) != 1 || saved[0].Name != "Emirates 300 PRC v2" || saved[0].CreatedAt != created || saved[0].Notes != "rebarrel" ||
		saved[0].GunLicenseIssueDate != "2026-01-15" || saved[0].GunLicenseExpiryDate != "2027-01-15" {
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
	raw, _ := os.ReadFile(filepath.Join(root, "index.json"))
	if !strings.Contains(string(raw), `"rifles"`) || !strings.Contains(string(raw), `"Tika_T3X_6.5CM"`) {
		t.Errorf("index.json should list the rifle folders: %s", raw)
	}
}

func TestRiflePhoto(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	saved, err := s.SaveRifle(model.Rifle{ID: "R-1", Name: "Emirates", Caliber: "300 PRC"})
	if err != nil {
		t.Fatalf("SaveRifle: %v", err)
	}
	dir := saved[0].Dir
	picture := []byte{0x89, 'P', 'N', 'G', 1}
	rel, gotDir, err := s.SaveRiflePhoto("R-1", "Emirates", "300 PRC", "", bytes.NewReader(picture), "Rifle Photo.PNG")
	if err != nil {
		t.Fatalf("SaveRiflePhoto: %v", err)
	}
	if rel != "rifles/"+dir+"/photos/Rifle Photo.PNG" || gotDir != dir {
		t.Errorf("photo path = %q dir = %q, want the original file name kept", rel, gotDir)
	}
	abs, err := s.RiflePhotoPath(dir, filepath.Base(rel))
	if err != nil {
		t.Fatalf("RiflePhotoPath: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "rifles", dir, "photos", filepath.Base(rel))); err != nil {
		t.Errorf("photo should live in rifles/<dir>/photos/: %v", err)
	}
	if abs != filepath.Join(root, "rifles", dir, "photos", filepath.Base(rel)) {
		t.Errorf("photo path on disk = %q", abs)
	}
	// the same picture under the same name is the same import: same path, no second file
	again, againDir, err := s.SaveRiflePhoto("R-1", "Emirates", "300 PRC", "", bytes.NewReader(picture), "Rifle Photo.PNG")
	if err != nil || again != rel || againDir != dir {
		t.Errorf("re-importing the same photo = %q %q %v, want %q %q", again, againDir, err, rel, dir)
	}
	ents, _ := os.ReadDir(filepath.Join(root, "rifles", dir, "photos"))
	if len(ents) != 1 {
		t.Errorf("re-importing the same photo should not create another file: %v", ents)
	}
	// a different picture with that name is a collision, not a silent rename/overwrite
	if _, _, err := s.SaveRiflePhoto("R-1", "Emirates", "300 PRC", "", bytes.NewReader([]byte("other")), "Rifle Photo.PNG"); err == nil || !strings.Contains(err.Error(), "already") {
		t.Errorf("a different photo with the same name should be refused, got %v", err)
	}
	if _, _, err := s.SaveRiflePhoto("R-1", "Emirates", "300 PRC", "", bytes.NewReader([]byte("x")), "not-a-picture.txt"); err == nil {
		t.Errorf("a non-picture should be refused")
	}
	if _, err := s.RiflePhotoPath("../secret", "x.jpg"); err == nil {
		t.Errorf("a traversal name should be refused")
	}
	if _, err := s.RiflePhotoPath(dir, "../secret.jpg"); err == nil {
		t.Errorf("a traversal photo name should be refused")
	}
}

// Removing a photo in the Photos tab and saving the rifle deletes the picture from the rifle's
// photos/ folder on disk; photos still referenced remain.
func TestSaveRifleDeletesRemovedPhotos(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	saved, err := s.SaveRifle(model.Rifle{ID: "R-1", Name: "Emirates", Caliber: "300 PRC"})
	if err != nil {
		t.Fatalf("SaveRifle: %v", err)
	}
	r := saved[0]
	p1, _, err := s.SaveRiflePhoto(r.ID, r.Name, r.Caliber, r.Dir, bytes.NewReader([]byte("one")), "one.png")
	if err != nil {
		t.Fatalf("SaveRiflePhoto one: %v", err)
	}
	p2, _, err := s.SaveRiflePhoto(r.ID, r.Name, r.Caliber, r.Dir, bytes.NewReader([]byte("two")), "two.png")
	if err != nil {
		t.Fatalf("SaveRiflePhoto two: %v", err)
	}
	r.Photo = p1
	r.Photos = []string{p2}
	saved, err = s.SaveRifle(r)
	if err != nil {
		t.Fatalf("SaveRifle refs: %v", err)
	}
	r = saved[0]
	// remove the primary; the extra becomes primary
	r.Photo = p2
	r.Photos = nil
	if _, err := s.SaveRifle(r); err != nil {
		t.Fatalf("SaveRifle after remove: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p1))); !os.IsNotExist(err) {
		t.Errorf("a removed photo should be deleted from disk: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p2))); err != nil {
		t.Errorf("a photo still referenced should remain on disk: %v", err)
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

// A fresh root gets the minimum logbook shape: the root, data/, rifles/, config.json and
// index.json, with empty defaults.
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
		filepath.Join(root, "rifles"),
		filepath.Join(root, "data"),
		filepath.Join(root, "data", "report"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("bootstrap should create %s: %v", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "photos")); !os.IsNotExist(err) {
		t.Errorf("a fresh root should not create a root photos/ folder: %v", err)
	}
	list, err := s.LoadRifles()
	if err != nil || len(list) != 0 {
		t.Errorf("a fresh rifles/ folder should be an empty library: %v %v", list, err)
	}
	raw, _ := os.ReadFile(filepath.Join(root, "index.json"))
	if !strings.Contains(string(raw), `"entries": []`) || !strings.Contains(string(raw), `"rifles": []`) {
		t.Errorf("a fresh index.json should list entries and rifles arrays, got %q", raw)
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

// An older root rifles.json (and its photos in root photos/) migrates into rifles/<name>_<caliber>/
// with rifle.json and photos/, and the old file is renamed .migrated.
func TestRifleFileMigration(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "photos"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "photos", "rifle_1.png"), []byte("pic"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldRifles := `{"format":1,"rifles":[{"id":"R-1","name":"Emirates","caliber":"300 PRC","photo":"photos/rifle_1.png"}]}`
	if err := os.WriteFile(filepath.Join(root, "rifles.json"), []byte(oldRifles), 0o644); err != nil {
		t.Fatal(err)
	}
	s := New(root)
	list, err := s.LoadRifles()
	if err != nil {
		t.Fatalf("LoadRifles after migration: %v", err)
	}
	if len(list) != 1 || list[0].Dir != "Emirates_300_PRC" || list[0].Photo != "rifles/Emirates_300_PRC/photos/rifle_1.png" {
		t.Fatalf("migrated list = %+v", list)
	}
	if _, err := os.Stat(filepath.Join(root, "rifles", "Emirates_300_PRC", "rifle.json")); err != nil {
		t.Errorf("rifle.json missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "rifles", "Emirates_300_PRC", "photos", "rifle_1.png")); err != nil {
		t.Errorf("migrated photo missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "rifles.json.migrated")); err != nil {
		t.Errorf("old rifles.json should be kept as .migrated: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "photos")); !os.IsNotExist(err) {
		t.Errorf("empty root photos/ should have been removed: %v", err)
	}
}

// Importing a rifle data pack copies rifle.json and its photos/ folder into rifles/<name>_<caliber>/.
func TestImportRiflePack(t *testing.T) {
	src := filepath.Join(t.TempDir(), "pack")
	if err := os.MkdirAll(filepath.Join(src, "photos"), 0o755); err != nil {
		t.Fatal(err)
	}
	rifle := `{"id":"R-9","name":"Imported","caliber":"6.5CM","photo":"photos/rifle_9.png"}`
	if err := os.WriteFile(filepath.Join(src, "rifle.json"), []byte(rifle), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "photos", "rifle_9.png"), []byte("pic"), 0o644); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	s := New(root)
	dir, err := s.ImportRiflePack(src)
	if err != nil {
		t.Fatalf("ImportRiflePack: %v", err)
	}
	if dir != "Imported_6.5CM" {
		t.Errorf("imported dir = %q", dir)
	}
	if _, err := os.Stat(filepath.Join(root, "rifles", dir, "photos", "rifle_9.png")); err != nil {
		t.Errorf("photo not copied: %v", err)
	}
	list, err := s.LoadRifles()
	if err != nil || len(list) != 1 || list[0].Dir != dir || list[0].ID != "R-9" {
		t.Errorf("loaded after import = %+v (%v)", list, err)
	}
	if _, err := s.ImportRiflePack(src); err == nil {
		t.Error("a duplicate rifle import must fail")
	}
}
