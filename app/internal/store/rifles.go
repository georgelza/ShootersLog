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
//   Revised               :   18 Dec 2026
//
//   The rifle library: one directory under rifles/ per rifle, holding rifle.json and photos/, its
//   cached shoot history, rifles.json migration, and individual rifle pack import.
//
//   Functions/Types:
//       type rifleFile struct
//       func (Store) RiflesDir()
//       func (Store) RifleDirPath()
//       func RifleDirName()
//       func (Store) uniqueRifleDir()
//       func (Store) migrateRiflesFile()
//       func (Store) LoadRifles()
//       func writeRifleFile()
//       func (Store) SaveRifle()
//       func (Store) DeleteRifle()
//       func (Store) findRifleDir()
//       func usageKey()
//       func (Store) scanRifleUsage()
//       func (Store) UpdateRifleUsage()
//       func (Store) SaveRiflePhoto()
//       func (Store) RiflePhotoPath()
//       func (Store) ImportRiflePack()
//       func (Store) RiflesIndex()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package store

import (
	"bytes"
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

// rifleFile is the older on-disk shape of rifles.json (migrated to rifles/<name>_<caliber>/).
type rifleFile struct {
	Format int           `json:"format"`
	Rifles []model.Rifle `json:"rifles"`
}

// RiflesDir is the rifle library folder: one subdirectory per rifle, each with rifle.json and a
// photos/ folder. It sits beside config.json and index.json, not under data/.
func (s *Store) RiflesDir() string { return filepath.Join(s.Root, "rifles") }

// RifleDirPath is the folder for one rifle directory name under rifles/.
func (s *Store) RifleDirPath(dir string) string { return filepath.Join(s.RiflesDir(), dir) }

// RifleDirName is the folder name for a rifle: <name>_<caliber>, cleaned for the filesystem.
func RifleDirName(name, caliber string) string {
	clean := func(v, fallback string) string {
		v = illegal.ReplaceAllString(v, "_")
		v = strings.ReplaceAll(v, " ", "_")
		v = strings.Trim(v, "._ ")
		if v == "" {
			return fallback
		}
		return v
	}
	return clean(name, "Rifle") + "_" + clean(caliber, "Caliber")
}

// normalizeRiflePhotoPaths rewrites a rifle's photo references to the logbook-root-relative path
// under rifles/<dir>/photos/, keeping only each file's base name.
func normalizeRiflePhotoPaths(r *model.Rifle, dir string) {
	fix := func(rel string) string {
		if rel == "" {
			return ""
		}
		return "rifles/" + dir + "/photos/" + filepath.Base(rel)
	}
	r.Photo = fix(r.Photo)
	for i := range r.Photos {
		r.Photos[i] = fix(r.Photos[i])
	}
}

// moveFile moves src to dst, creating dst's directory; falls back to copy+remove across devices.
func moveFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyFile(src, dst); err != nil {
		return err
	}
	return os.Remove(src)
}

// uniqueRifleDir returns the desired folder name, or the next free _2/_3 suffix if another rifle
// already owns it. keepDir is the rifle's current folder (allowed to keep its name).
func (s *Store) uniqueRifleDir(name, caliber, keepDir string) string {
	base := RifleDirName(name, caliber)
	for i := 1; ; i++ {
		cand := base
		if i > 1 {
			cand = fmt.Sprintf("%s_%d", base, i)
		}
		if cand == keepDir {
			return cand
		}
		if _, err := os.Stat(s.RifleDirPath(cand)); errors.Is(err, os.ErrNotExist) {
			return cand
		}
	}
}

// migrateRiflesFile splits a root rifles.json into rifles/<name>_<caliber>/ folders, copying
// its referenced photos from the root photos/ folder. The old file is renamed .migrated.
func (s *Store) migrateRiflesFile() error {
	oldPath := filepath.Join(s.Root, "rifles.json")
	b, err := os.ReadFile(oldPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var file rifleFile
	if err := json.Unmarshal(b, &file); err != nil {
		return fmt.Errorf("rifles.json: %w", err)
	}
	if err := os.MkdirAll(s.RiflesDir(), 0o755); err != nil {
		return err
	}
	for _, r := range file.Rifles {
		dir := s.uniqueRifleDir(r.Name, r.Caliber, "")
		r.Dir = dir
		if err := os.MkdirAll(filepath.Join(s.RifleDirPath(dir), "photos"), 0o755); err != nil {
			return err
		}
		refs := append([]string{r.Photo}, r.Photos...)
		for _, rel := range refs {
			if rel == "" {
				continue
			}
			base := filepath.Base(rel)
			src := filepath.Join(s.Root, "photos", base)
			dst := filepath.Join(s.RifleDirPath(dir), "photos", base)
			if _, err := os.Stat(src); err == nil {
				if err := moveFile(src, dst); err != nil {
					return err
				}
			}
		}
		normalizeRiflePhotoPaths(&r, dir)
		if err := writeRifleFile(s.RifleDirPath(dir), r); err != nil {
			return err
		}
	}
	_ = os.Rename(oldPath, oldPath+".migrated")
	// the old root photos/ folder is no longer used once its pictures moved into rifles/<dir>/photos/
	if ents, err := os.ReadDir(filepath.Join(s.Root, "photos")); err == nil && len(ents) == 0 {
		_ = os.Remove(filepath.Join(s.Root, "photos"))
	}
	return s.rebuildIndex()
}

// LoadRifles reads every rifles/<dir>/rifle.json. No folder yet is an empty library.
func (s *Store) LoadRifles() ([]model.Rifle, error) {
	if err := s.migrateRiflesFile(); err != nil {
		return nil, err
	}
	ents, err := os.ReadDir(s.RiflesDir())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []model.Rifle{}, nil
		}
		return nil, err
	}
	list := []model.Rifle{}
	for _, e := range ents {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dir := e.Name()
		b, err := os.ReadFile(filepath.Join(s.RifleDirPath(dir), "rifle.json"))
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, err
		}
		var r model.Rifle
		if err := json.Unmarshal(b, &r); err != nil {
			return nil, fmt.Errorf("rifles/%s/rifle.json: %w", dir, err)
		}
		r.Dir = dir
		list = append(list, r)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Dir < list[j].Dir })
	return list, nil
}

// writeRifleFile writes one rifle.json atomically.
func writeRifleFile(dir string, r model.Rifle) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	fh, err := os.CreateTemp(dir, ".rifle.json-*.tmp")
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
	if err := os.Rename(tmp, filepath.Join(dir, "rifle.json")); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// findRifleDir returns the folder name under rifles/ holding the rifle with this id.
func (s *Store) findRifleDir(id string) (string, error) {
	if id == "" {
		return "", nil
	}
	ents, err := os.ReadDir(s.RiflesDir())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	for _, e := range ents {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(s.RifleDirPath(e.Name()), "rifle.json"))
		if err != nil {
			continue
		}
		var r model.Rifle
		if json.Unmarshal(b, &r) == nil && r.ID == id {
			return e.Name(), nil
		}
	}
	return "", nil
}

// SaveRifle inserts or updates one rifle in rifles/<name>_<caliber>/rifle.json and returns the
// whole library. A changed name/caliber renames its folder (photos move with it).
func (s *Store) SaveRifle(r model.Rifle) ([]model.Rifle, error) {
	r.ID = strings.TrimSpace(r.ID)
	if r.ID == "" {
		return nil, fmt.Errorf("a rifle needs an id")
	}
	oldDir, err := s.findRifleDir(r.ID)
	if err != nil {
		return nil, err
	}
	if oldDir == "" && r.Dir != "" && !strings.ContainsAny(r.Dir, `/\`) && r.Dir != "." && r.Dir != ".." {
		oldDir = r.Dir // a new rifle may already have a photo folder from an upload
	}
	now := time.Now().UTC().Format(time.RFC3339)
	var oldRifle model.Rifle
	hasOld := false
	if oldDir != "" {
		if b, err := os.ReadFile(filepath.Join(s.RifleDirPath(oldDir), "rifle.json")); err == nil {
			if json.Unmarshal(b, &oldRifle) == nil {
				hasOld = true
				if oldRifle.CreatedAt != "" {
					r.CreatedAt = oldRifle.CreatedAt
				}
			}
		}
	}
	if r.CreatedAt == "" {
		r.CreatedAt = now
	}
	r.ModifiedAt = now

	desired := s.uniqueRifleDir(r.Name, r.Caliber, oldDir)
	if oldDir != "" && oldDir != desired {
		oldPath := s.RifleDirPath(oldDir)
		if _, err := os.Stat(oldPath); err == nil {
			if err := os.Rename(oldPath, s.RifleDirPath(desired)); err != nil {
				return nil, err
			}
		}
	}
	if err := os.MkdirAll(s.RifleDirPath(desired), 0o755); err != nil {
		return nil, err
	}
	r.Dir = desired
	normalizeRiflePhotoPaths(&r, desired)
	if err := writeRifleFile(s.RifleDirPath(desired), r); err != nil {
		return nil, err
	}
	if hasOld {
		if err := s.removeDeletedRiflePhotos(desired, oldRifle, r); err != nil {
			return nil, err
		}
	}
	if err := s.rebuildIndex(); err != nil {
		return nil, err
	}
	return s.LoadRifles()
}

// removeDeletedRiflePhotos deletes pictures the saved rifle no longer references (a photo removed
// in the Photos tab or replaced as primary). The files live in the rifle's own photos/ folder; a
// renamed rifle folder already holds them when this runs.
func (s *Store) removeDeletedRiflePhotos(dir string, old, now model.Rifle) error {
	keep := map[string]bool{}
	add := func(refs ...string) {
		for _, ref := range refs {
			if ref != "" {
				keep[filepath.Base(ref)] = true
			}
		}
	}
	add(now.Photo)
	add(now.Photos...)
	remove := map[string]bool{}
	oldRefs := append([]string{old.Photo}, old.Photos...)
	for _, ref := range oldRefs {
		if ref == "" {
			continue
		}
		name := filepath.Base(ref)
		if name != "" && name != "." && name != ".." && !keep[name] {
			remove[name] = true
		}
	}
	if len(remove) == 0 {
		return nil
	}
	photosDir := filepath.Join(s.RifleDirPath(dir), "photos")
	for name := range remove {
		if err := os.Remove(filepath.Join(photosDir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// DeleteRifle removes one rifle folder (and its photos) and returns what remains.
func (s *Store) DeleteRifle(id string) ([]model.Rifle, error) {
	dir, err := s.findRifleDir(id)
	if err != nil {
		return nil, err
	}
	if dir != "" {
		if err := os.RemoveAll(s.RifleDirPath(dir)); err != nil {
			return nil, err
		}
	}
	if err := s.rebuildIndex(); err != nil {
		return nil, err
	}
	return s.LoadRifles()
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
		var file struct {
			Entries []idxRow `json:"entries"`
		}
		if json.Unmarshal(b, &file) == nil && len(file.Entries) > 0 {
			idx = file.Entries
		} else {
			_ = json.Unmarshal(b, &idx) // old index.json was a bare entry array
		}
	}
	if len(idx) == 0 {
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
					if !im.Ignored {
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
// scans them all again. The total and the updated timestamp are written to the rifle's rifle.json.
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
	if err := writeRifleFile(s.RifleDirPath(r.Dir), *r); err != nil {
		return nil, model.Rifle{}, err
	}
	return list, *r, nil
}

// SaveRiflePhoto copies a picture into rifles/<dir>/photos/ under its own file name and returns
// its path relative to the logbook root ("rifles/<dir>/photos/<name>") and the rifle folder. The
// folder is resolved from the rifle id when it exists; otherwise the supplied current dir or
// name/caliber gives a new one.
//
// A photo already there with the same name and identical contents is the same import: its path
// is returned without writing a duplicate. A different picture with that name is a collision and
// is refused so neither file is silently overwritten or renamed.
func (s *Store) SaveRiflePhoto(rifleID, name, caliber, currentDir string, src io.Reader, originalName string) (photo, dir string, err error) {
	baseName := riflePhotoBaseName(originalName)
	ext := strings.ToLower(filepath.Ext(baseName))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".heic":
	default:
		return "", "", fmt.Errorf("not a picture: %s", originalName)
	}
	if baseName == "" || baseName == "." || baseName == ".." {
		return "", "", fmt.Errorf("bad picture file name: %s", originalName)
	}
	dir, err = s.findRifleDir(rifleID)
	if err != nil {
		return "", "", err
	}
	if dir == "" && currentDir != "" && !strings.ContainsAny(currentDir, `/\`) && currentDir != "." && currentDir != ".." {
		dir = currentDir
	}
	if dir == "" {
		dir = s.uniqueRifleDir(name, caliber, "")
	}
	photosDir := filepath.Join(s.RifleDirPath(dir), "photos")
	if err := os.MkdirAll(photosDir, 0o755); err != nil {
		return "", "", err
	}
	data, err := io.ReadAll(src)
	if err != nil {
		return "", "", err
	}
	// look for the name case-insensitively: logbooks move between macOS/Windows and Linux
	existingName := ""
	if ents, err := os.ReadDir(photosDir); err == nil {
		for _, e := range ents {
			if !e.IsDir() && strings.EqualFold(e.Name(), baseName) {
				existingName = e.Name()
				break
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", "", err
	}
	if existingName != "" {
		existing, err := os.ReadFile(filepath.Join(photosDir, existingName))
		if err != nil {
			return "", "", err
		}
		rel := "rifles/" + dir + "/photos/" + existingName
		if bytes.Equal(existing, data) {
			return rel, dir, nil
		}
		return "", "", fmt.Errorf("a different photo named %q is already in rifles/%s/photos/ — rename one of them and try again", existingName, dir)
	}
	f, err := os.CreateTemp(photosDir, ".rifle-photo-*.tmp")
	if err != nil {
		return "", "", err
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return "", "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return "", "", err
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		os.Remove(tmp)
		return "", "", err
	}
	dst := filepath.Join(photosDir, baseName)
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return "", "", err
	}
	return "rifles/" + dir + "/photos/" + baseName, dir, nil
}

// riflePhotoBaseName is the imported picture's own file name, stripped of any folder and of
// characters a file system refuses. The same source photo therefore keeps the same name: adding
// it again finds it (and a different picture with that name is reported as a collision).
func riflePhotoBaseName(originalName string) string {
	name := strings.ReplaceAll(originalName, `\`, "/")
	name = filepath.Base(name)
	name = strings.TrimSpace(name)
	name = illegal.ReplaceAllString(name, "_")
	name = strings.Trim(name, ". ")
	return name
}

// RiflePhotoPath resolves a picture name inside one rifle's photos/ folder, refusing traversal.
func (s *Store) RiflePhotoPath(dir, name string) (string, error) {
	baseDir := filepath.Base(dir)
	baseName := filepath.Base(name)
	if dir == "" || baseDir != dir || baseDir == "." || baseDir == ".." ||
		name == "" || baseName != name || baseName == "." || baseName == ".." {
		return "", fmt.Errorf("bad photo path")
	}
	return filepath.Join(s.RifleDirPath(baseDir), "photos", baseName), nil
}

// ImportRiflePack copies one rifle data pack (a folder holding rifle.json and optionally photos/)
// into rifles/<name>_<caliber>/ and rebuilds index.json.
func (s *Store) ImportRiflePack(srcDir string) (string, error) {
	srcAbs, err := filepath.Abs(srcDir)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(srcAbs)
	if err != nil {
		return "", &EntryPackError{Kind: "io", Field: "path", Message: err.Error()}
	}
	if !info.IsDir() {
		return "", &EntryPackError{Kind: "validation", Field: "path", Message: srcDir + " is not a directory"}
	}
	b, err := os.ReadFile(filepath.Join(srcAbs, "rifle.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", &EntryPackError{Kind: "validation", Field: "rifle.json", Message: "not a rifle data pack (no rifle.json)"}
		}
		return "", &EntryPackError{Kind: "io", Field: "rifle.json", Message: err.Error()}
	}
	var r model.Rifle
	if err := json.Unmarshal(b, &r); err != nil {
		return "", &EntryPackError{Kind: "validation", Field: "rifle.json", Message: err.Error()}
	}
	if strings.TrimSpace(r.ID) == "" {
		return "", &EntryPackError{Kind: "validation", Field: "rifle.id", Message: "rifle id is missing"}
	}
	if strings.TrimSpace(r.Name) == "" {
		return "", &EntryPackError{Kind: "validation", Field: "rifle.name", Message: "rifle name is missing"}
	}
	riflesAbs, _ := filepath.Abs(s.RiflesDir())
	if rel, err := filepath.Rel(riflesAbs, srcAbs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "." {
		return "", &EntryPackError{Kind: "validation", Field: "path", Message: "that rifle is already inside this logbook's rifles folder"}
	}
	if existing, err := s.findRifleDir(r.ID); err != nil {
		return "", err
	} else if existing != "" {
		return "", &EntryPackError{Kind: "conflict", Field: "rifle.id", Message: "a rifle with id " + r.ID + " already exists"}
	}
	dir := RifleDirName(r.Name, r.Caliber)
	if _, err := os.Stat(s.RifleDirPath(dir)); err == nil {
		return "", &EntryPackError{Kind: "conflict", Field: "rifle", Dir: dir, Message: "a rifle folder named " + dir + " already exists"}
	}
	if err := os.MkdirAll(s.RiflesDir(), 0o755); err != nil {
		return "", err
	}
	target := s.RifleDirPath(dir)
	if err := copyTree(srcAbs, target); err != nil {
		_ = os.RemoveAll(target)
		return "", err
	}
	r.Dir = dir
	normalizeRiflePhotoPaths(&r, dir)
	if err := writeRifleFile(target, r); err != nil {
		_ = os.RemoveAll(target)
		return "", err
	}
	if err := s.rebuildIndex(); err != nil {
		return "", err
	}
	return dir, nil
}

// RiflesIndex lists the directories under rifles/ that contain rifle.json, for index.json.
func (s *Store) RiflesIndex() []string {
	ents, err := os.ReadDir(s.RiflesDir())
	if err != nil {
		return []string{}
	}
	out := []string{}
	for _, e := range ents {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if _, err := os.Stat(filepath.Join(s.RifleDirPath(e.Name()), "rifle.json")); err == nil {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}
