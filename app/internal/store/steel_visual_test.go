////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   store
//   Version               :   0.21.0
//   File                  :   steel_visual_test.go
//   Created               :   19 Dec 2026
//   Revised               :   19 Dec 2026
//
//   Steel plate visualization pictures: stored in the entry's photos/ folder, replaced/deleted
//   cleanly, and older root photos/ references migrated onto the first plate.
//
//   Functions/Types:
//       func TestSteelVisual()
//       func TestSteelVisualMigration()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"logbook/internal/model"
)

func TestSteelVisual(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	if err := s.Ensure(); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	dir, _, err := s.Create("2026-12-19", "Range", "Shooter")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	srcDir := t.TempDir()
	png := filepath.Join(srcDir, "plate.png")
	if err := os.WriteFile(png, []byte("png-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	rel, err := s.SaveSteelVisual(dir, "T-1", png)
	if err != nil {
		t.Fatalf("SaveSteelVisual: %v", err)
	}
	if rel != "photos/steel_T-1.png" {
		t.Errorf("visual path = %q", rel)
	}
	photosDir := filepath.Join(root, "data", dir, "photos")
	if b, err := os.ReadFile(filepath.Join(photosDir, "steel_T-1.png")); err != nil || string(b) != "png-bytes" {
		t.Errorf("visual should be in the entry photos/ folder: %v %q", err, b)
	}
	// replacing with another extension removes the old file for this plate
	jpg := filepath.Join(srcDir, "plate.jpg")
	if err := os.WriteFile(jpg, []byte("jpg-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	rel, err = s.SaveSteelVisual(dir, "T-1", jpg)
	if err != nil {
		t.Fatalf("SaveSteelVisual replace: %v", err)
	}
	if rel != "photos/steel_T-1.jpg" {
		t.Errorf("replaced visual path = %q", rel)
	}
	if _, err := os.Stat(filepath.Join(photosDir, "steel_T-1.png")); !os.IsNotExist(err) {
		t.Errorf("old picture should have been removed: %v", err)
	}
	if _, err := s.SaveSteelVisual(dir, "T-1", filepath.Join(srcDir, "notes.txt")); err == nil || !strings.Contains(err.Error(), "not a picture") {
		t.Errorf("a non-picture should be refused, got %v", err)
	}
	if err := s.DeleteSteelVisual(dir, rel); err != nil {
		t.Fatalf("DeleteSteelVisual: %v", err)
	}
	if _, err := os.Stat(filepath.Join(photosDir, "steel_T-1.jpg")); !os.IsNotExist(err) {
		t.Errorf("deleted visual should be gone: %v", err)
	}
	if err := s.DeleteSteelVisual(dir, "../outside.txt"); err == nil {
		t.Error("a traversal delete should be refused")
	}
}

func TestSteelVisualMigration(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	if err := s.Ensure(); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	dir, doc, err := s.Create("2026-12-19", "Range", "Shooter")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	doc.Entry.Places = []model.ShotPlace{{
		ID: "P-1", Label: "300 m", DistanceM: 300, Kind: model.PlaceSteel,
		Visual:  "photos/steel_P-1.jpeg",
		Targets: []model.Target{{ID: "T-1", Label: "Plate 1"}},
	}}
	if err := s.Save(dir, doc); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "photos"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "photos", "steel_P-1.jpeg"), []byte("jpeg"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Ensure(); err != nil {
		t.Fatalf("Ensure migration: %v", err)
	}
	migrated, err := s.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	place := migrated.Entry.Places[0]
	if place.Visual != "" {
		t.Errorf("legacy place visual should be cleared, got %q", place.Visual)
	}
	if len(place.Targets) != 1 || place.Targets[0].Visual != "photos/steel_P-1.jpeg" {
		t.Errorf("visual should move onto the plate, got %+v", place.Targets)
	}
	if b, err := os.ReadFile(filepath.Join(root, "data", dir, "photos", "steel_P-1.jpeg")); err != nil || string(b) != "jpeg" {
		t.Errorf("picture should be relocated into data/<entry>/photos/: %v %q", err, b)
	}
	if _, err := os.Stat(filepath.Join(root, "photos")); !os.IsNotExist(err) {
		t.Errorf("the emptied root photos/ folder should be removed: %v", err)
	}
}
