////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   store
//   Version               :   0.21.0
//   File                  :   rifles.go
//   Created               :   15 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   The rifle library: rifles.json next to config.json and index.json, its photos and its cached shoot history.
//
//   Functions/Types:
//       type rifleFile struct
//       func (Store) RiflesPath()
//       func (Store) LoadRifles()
//       func writeRifles()
//       func (Store) SaveRifle()
//       func (Store) DeleteRifle()
//       func usageKey()
//       func (Store) scanRifleUsage()
//       func (Store) UpdateRifleUsage()
//       func (Store) SaveRiflePhoto()
//       func (Store) RiflePhotoPath()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"logbook/internal/model"
)

// rifleFile is the on-disk shape of rifles.json.
type rifleFile struct {
	Format int           `json:"format"`
	Rifles []model.Rifle `json:"rifles"`
}

// RiflesPath is the rifle library: next to config.json and index.json, not under data/ (which is
// the entry folders).
func (s *Store) RiflesPath() string { return filepath.Join(s.Root, "rifles.json") }

// LoadRifles reads the rifle library. No file yet is an empty library, not an error.
func (s *Store) LoadRifles() ([]model.Rifle, error) {
	b, err := os.ReadFile(s.RiflesPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []model.Rifle{}, nil
		}
		return nil, err
	}
	var file rifleFile
	if err := json.Unmarshal(b, &file); err != nil {
		return nil, fmt.Errorf("rifles.json: %w", err)
	}
	if file.Rifles == nil {
		file.Rifles = []model.Rifle{}
	}
	return file.Rifles, nil
}

// writeRifles writes the library atomically: a temporary file beside it, then a rename.
func writeRifles(path string, list []model.Rifle) error {
	if list == nil {
		list = []model.Rifle{}
	}
	b, err := json.MarshalIndent(rifleFile{Format: 1, Rifles: list}, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	fh, err := os.CreateTemp(filepath.Dir(path), ".rifles-*.tmp")
	if err != nil {
		return err
	}
	tmp := fh.Name()
	if _, err := fh.Write(b); err != nil {
		fh.Close()
		os.Remove(tmp)
		return err
	}
	if err := fh.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// SaveRifle inserts or updates one rifle by id and returns the whole library. A new rifle gets
// created_at; an existing rifle keeps the one it had.
func (s *Store) SaveRifle(r model.Rifle) ([]model.Rifle, error) {
	r.ID = strings.TrimSpace(r.ID)
	if r.ID == "" {
		return nil, fmt.Errorf("a rifle needs an id")
	}
	list, err := s.LoadRifles()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	found := false
	for i := range list {
		if list[i].ID == r.ID {
			if list[i].CreatedAt != "" {
				r.CreatedAt = list[i].CreatedAt
			}
			if r.CreatedAt == "" {
				r.CreatedAt = now
			}
			r.ModifiedAt = now
			list[i] = r
			found = true
			break
		}
	}
	if !found {
		if r.CreatedAt == "" {
			r.CreatedAt = now
		}
		if r.ModifiedAt == "" {
			r.ModifiedAt = r.CreatedAt
		}
		list = append(list, r)
	}
	if err := writeRifles(s.RiflesPath(), list); err != nil {
		return nil, err
	}
	return list, nil
}

// DeleteRifle removes one rifle from the library and returns what remains.
func (s *Store) DeleteRifle(id string) ([]model.Rifle, error) {
	list, err := s.LoadRifles()
	if err != nil {
		return nil, err
	}
	out := make([]model.Rifle, 0, len(list))
	for _, r := range list {
		if r.ID != id {
			out = append(out, r)
		}
	}
	if err := writeRifles(s.RiflesPath(), out); err != nil {
		return nil, err
	}
	return out, nil
}

// usageKey identifies one entry in a rifle's cached history: its id when it has one, else its dir.
func usageKey(u model.RifleShotUsage) string {
	if u.EntryID != "" {
		return "id:" + u.EntryID
	}
	return "dir:" + u.Dir
}

// scanRifleUsage walks index.json and each entry's logbook.json, counting the holes recorded on
// targets that point at rifleID. Entries with no such target (or no holes yet) are left out.
func (s *Store) scanRifleUsage(rifleID string) ([]model.RifleShotUsage, error) {
	type idxRow struct {
		Dir string `json:"dir"`
	}
	var idx []idxRow
	if b, err := os.ReadFile(filepath.Join(s.Root, "index.json")); err == nil {
		_ = json.Unmarshal(b, &idx)
	}
	if len(idx) == 0 {
		// no usable index: fall back to the entry folders on disk
		if ents, err := os.ReadDir(s.entriesDir()); err == nil {
			for _, e := range ents {
				if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
					idx = append(idx, idxRow{Dir: e.Name()})
				}
			}
		}
	}
	rows := []model.RifleShotUsage{}
	for _, e := range idx {
		doc, err := s.Load(e.Dir)
		if err != nil {
			continue
		}
		shots := 0
		for _, place := range doc.Entry.Places {
			for _, t := range place.Targets {
				if t.Gun.ID != rifleID {
					continue
				}
				for _, im := range t.Impacts {
					if !im.Ignored { // only counted (marked) holes
						shots++
					}
				}
			}
		}
		if shots == 0 {
			continue
		}
		rows = append(rows, model.RifleShotUsage{
			EntryID:  doc.Entry.ID,
			Dir:      e.Dir,
			Date:     doc.Entry.Date,
			Location: doc.Entry.Location.Name,
			Shots:    shots,
		})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Date != rows[j].Date {
			return rows[i].Date < rows[j].Date
		}
		return rows[i].Dir < rows[j].Dir
	})
	return rows, nil
}

// UpdateRifleUsage refreshes one rifle's cached shoot history. Update (reset false) scans every
// entry and adds only those not already reflected; Count (reset true) clears the rows first and
// scans them all again. The total and the updated timestamp are written to rifles.json.
func (s *Store) UpdateRifleUsage(id string, reset bool) ([]model.Rifle, model.Rifle, error) {
	list, err := s.LoadRifles()
	if err != nil {
		return nil, model.Rifle{}, err
	}
	idx := -1
	for i := range list {
		if list[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, model.Rifle{}, fmt.Errorf("no such rifle: %s", id)
	}
	fresh, err := s.scanRifleUsage(id)
	if err != nil {
		return nil, model.Rifle{}, err
	}
	r := &list[idx]
	if reset {
		r.ShotUsage = fresh
	} else {
		seen := map[string]bool{}
		for _, u := range r.ShotUsage {
			seen[usageKey(u)] = true
		}
		merged := append([]model.RifleShotUsage{}, r.ShotUsage...)
		for _, u := range fresh {
			if k := usageKey(u); !seen[k] {
				merged = append(merged, u)
				seen[k] = true
			}
		}
		r.ShotUsage = merged
	}
	sort.SliceStable(r.ShotUsage, func(i, j int) bool {
		if r.ShotUsage[i].Date != r.ShotUsage[j].Date {
			return r.ShotUsage[i].Date < r.ShotUsage[j].Date
		}
		return r.ShotUsage[i].Dir < r.ShotUsage[j].Dir
	})
	total := 0
	for _, u := range r.ShotUsage {
		total += u.Shots
	}
	r.ShotCount = total
	r.ShotCountUpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := writeRifles(s.RiflesPath(), list); err != nil {
		return nil, model.Rifle{}, err
	}
	return list, *r, nil
}

// SaveRiflePhoto copies a picture into photos/ beside rifles.json and returns its path relative to
// the logbook root ("photos/<name>"). Only picture extensions are accepted.
func (s *Store) SaveRiflePhoto(src io.Reader, originalName string) (string, error) {
	ext := strings.ToLower(filepath.Ext(originalName))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".heic":
	default:
		return "", fmt.Errorf("not a picture: %s", originalName)
	}
	dir := filepath.Join(s.Root, "photos")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := fmt.Sprintf("rifle_%d%s", time.Now().UnixNano(), ext)
	dst := filepath.Join(dir, name)
	f, err := os.Create(dst)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, src); err != nil {
		f.Close()
		os.Remove(dst)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(dst)
		return "", err
	}
	return "photos/" + name, nil
}

// RiflePhotoPath resolves a picture name in the root photos/ folder to its path on disk, refusing
// anything that is not a bare file name.
func (s *Store) RiflePhotoPath(name string) (string, error) {
	base := filepath.Base(name)
	if base == "" || base == "." || base == string(filepath.Separator) || strings.ContainsAny(name, "/\\") {
		return "", fmt.Errorf("bad photo name")
	}
	return filepath.Join(s.Root, "photos", base), nil
}
