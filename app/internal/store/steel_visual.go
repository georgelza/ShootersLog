////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   store
//   Version               :   0.21.0
//   File                  :   steel_visual.go
//   Created               :   19 Dec 2026
//   Revised               :   19 Dec 2026
//
//   Pictures attached to steel plates for visual reference: stored in the entry's own photos/
//   folder (data/<entry>/photos/steel_<plate-id>.<ext>) and referenced relative to the entry, the
//   same way as the entry's picture library. They are not used for measurements, overlay or the
//   report. The older root photos/ storage is migrated here.
//
//   Functions/Types:
//       func (Store) SaveSteelVisual()
//       func (Store) DeleteSteelVisual()
//       func (Store) migrateEntryVisuals()
//       func (Store) migrateSteelVisuals()
//       func cleanVisualID()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"logbook/internal/model"
)

func cleanVisualID(id string) string {
	id = illegal.ReplaceAllString(strings.TrimSpace(id), "_")
	id = strings.ReplaceAll(id, " ", "_")
	id = strings.Trim(id, "._")
	if id == "" {
		return "target"
	}
	return id
}

func (s *Store) targetPhotosDir(dir string) (string, error) {
	if dir == "" || filepath.Base(dir) != dir || strings.ContainsAny(dir, `/\`) || dir == "." || dir == ".." {
		return "", fmt.Errorf("bad entry")
	}
	return filepath.Join(s.entriesDir(), dir, "photos"), nil
}

// SaveSteelVisual copies a plate's visualization picture into the entry's photos/ folder as
// steel_<plate-id>.<ext> (HEIC converted to JPEG) and returns the entry-relative path
// photos/<name>. Any previous picture for this plate is replaced.
func (s *Store) SaveSteelVisual(dir, targetID, srcPath string) (string, error) {
	if strings.TrimSpace(targetID) == "" {
		return "", fmt.Errorf("no steel plate")
	}
	ext := strings.ToLower(filepath.Ext(srcPath))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".heic", ".heif":
	default:
		return "", fmt.Errorf("not a picture: %s", filepath.Base(srcPath))
	}
	id := cleanVisualID(targetID)
	photosDir, err := s.targetPhotosDir(dir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(photosDir, 0o755); err != nil {
		return "", err
	}
	name := "steel_" + id + ext
	dst := filepath.Join(photosDir, name)
	if ext == ".heic" || ext == ".heif" {
		name = "steel_" + id + ".jpg"
		dst = filepath.Join(photosDir, name)
		if err := convertHEIC(srcPath, dst); err != nil {
			return "", fmt.Errorf("HEIC conversion failed (%w): upload a JPEG instead", err)
		}
	} else if err := copyFile(srcPath, dst); err != nil {
		return "", err
	}
	// removing the old extension is only done after the new picture is safely in place
	prefix := "steel_" + id + "."
	if ents, err := os.ReadDir(photosDir); err == nil {
		for _, e := range ents {
			if !e.IsDir() && e.Name() != name && strings.HasPrefix(e.Name(), prefix) {
				_ = os.Remove(filepath.Join(photosDir, e.Name()))
			}
		}
	}
	return "photos/" + name, nil
}

// DeleteSteelVisual removes one picture from an entry's photos/ folder.
func (s *Store) DeleteSteelVisual(dir, rel string) error {
	rel = filepath.ToSlash(rel)
	if !strings.HasPrefix(rel, "photos/") {
		return fmt.Errorf("bad photo path")
	}
	name := strings.TrimPrefix(rel, "photos/")
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("bad photo path")
	}
	photosDir, err := s.targetPhotosDir(dir)
	if err != nil {
		return err
	}
	err = os.Remove(filepath.Join(photosDir, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// migrateEntryVisuals moves older root photos/ steel visualizations into each entry's photos/
// folder and attaches them to the first plate that has none; an emptied root photos/ is removed.
func (s *Store) migrateEntryVisuals() error {
	ents, err := os.ReadDir(s.entriesDir())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, e := range ents {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		doc, err := s.Load(e.Name())
		if err != nil {
			continue
		}
		changed, err := s.migrateSteelVisuals(e.Name(), doc)
		if err != nil {
			return err
		}
		if changed {
			if err := s.Save(e.Name(), doc); err != nil {
				return err
			}
		}
	}
	if rootPhotos := filepath.Join(s.Root, "photos"); rootPhotos != "" {
		if rest, err := os.ReadDir(rootPhotos); err == nil && len(rest) == 0 {
			_ = os.Remove(rootPhotos)
		}
	}
	return nil
}

func (s *Store) migrateSteelVisuals(dir string, doc *model.Document) (bool, error) {
	changed := false
	photosDir, err := s.targetPhotosDir(dir)
	if err != nil {
		return false, err
	}
	rootPhotos := filepath.Join(s.Root, "photos")
	for pi := range doc.Entry.Places {
		place := &doc.Entry.Places[pi]
		legacy := strings.TrimSpace(place.Visual)
		if legacy == "" {
			continue
		}
		if len(place.Targets) == 0 {
			continue // keep the legacy reference until a plate exists
		}
		plate := -1
		for ti := range place.Targets {
			if place.Targets[ti].Visual == "" {
				plate = ti
				break
			}
		}
		if plate < 0 {
			plate = 0
		}
		base := filepath.Base(legacy)
		rel := filepath.ToSlash(filepath.Join("photos", base))
		if strings.HasPrefix(filepath.ToSlash(legacy), "photos/") && filepath.Base(legacy) == base {
			_ = os.MkdirAll(photosDir, 0o755)
			src := filepath.Join(rootPhotos, base)
			dst := filepath.Join(photosDir, base)
			if _, err := os.Stat(src); err == nil {
				if err := moveFile(src, dst); err != nil {
					return false, err
				}
			}
		}
		place.Targets[plate].Visual = rel
		place.Visual = ""
		changed = true
	}
	return changed, nil
}
