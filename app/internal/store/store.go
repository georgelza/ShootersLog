////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   store
//   Version               :   0.22.7.1
//   File                  :   store.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   Entry directories under data/, the derived index.json at the root, atomic saves and the imports.
//
//   Functions/Types:
//       type Store struct
//       func New()
//       func (Store) entriesDir()
//       func (Store) Ensure()
//       type Summary struct
//       type PageSummary struct
//       type TargetSummary struct
//       func FolderName()
//       func (Store) Entries()
//       func (Store) Load()
//       func (Store) Save()
//       func (Store) RebuildIndex()
//       func (Store) rebuildIndex()
//       func (Store) Create()
//       func (Store) ImportChrono()
//       func (Store) ReadChrono()
//       func (Store) ImportPhoto()
//       func convertHEIC()
//       func copyFile()
//       func safeLoadFolder()
//       func (Store) ImportLoadFile()
//       func (Store) Abs()
//       type FileInfo struct
//       func (Store) Files()
//       func (Store) RenameEntry()
//       func (Store) FolderFor()
//       func (Store) DeleteEntry()
//       func (Store) DeleteFile()
//       func (Store) ImportFile()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

// Package store is the on-disk logbook: one directory per entry, each with logbook.json, chrono/,
// source_artefacts/ and output_artefacts/, plus a derived index.json at the root.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"logbook/internal/chrono"
	"logbook/internal/config"
	"logbook/internal/model"
)

const (
	Author    = "George Leonard"
	Email     = "georgelza@gmail.com"
	Version   = "0.22.7.1"
	Copyright = "Copyright 2026, - G Leonard"
)

// AppName is stamped into every document; main sets it from the binary's version.
var AppName = "shooterslog"

// Store is a logbook root. Units decides how numbers are written into logbook.json.
type Store struct {
	Root  string
	Units *config.Config
}

// New returns a store rooted at dir.
func New(root string) *Store { return &Store{Root: root} }

// entriesDir is where the entry directories live: <root>/data. The root itself holds the settings
// (config.json), the derived index (index.json) and this folder — so a logbook stays one folder to
// copy and its working files do not mix with the shoot records.
func (s *Store) entriesDir() string { return filepath.Join(s.Root, "data") }

// Ensure is the minimum bootstrap of a logbook root: the root, data/, data/report and rifles/ folders exist; a
// older root rifles.json is migrated into rifles/<name>_<caliber>/; and index.json is written in
// its current shape ({entries, rifles}). config.json is made by config.Ensure.
func (s *Store) Ensure() error {
	if err := os.MkdirAll(s.Root, 0o755); err != nil {
		return err
	}
	for _, dir := range []string{s.entriesDir(), filepath.Join(s.entriesDir(), "report"), s.RiflesDir()} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := s.migrateRiflesFile(); err != nil {
		return err
	}
	if err := s.migrateEntryVisuals(); err != nil {
		return err
	}
	// index.json is derived: refresh it at startup so an older bare-array index (or a migrated
	// rifle library) picks up the current entries + rifles shape.
	if err := s.RebuildIndex(); err != nil {
		return err
	}
	return nil
}

// Summary is one line of index.json: the entry, with each of its pages as a record of its own and
// that page's targets beneath it — the shape the record has, not three counts that have to be
// opened to mean anything.
type Summary struct {
	Dir      string        `json:"dir"`
	Date     string        `json:"date"`
	Location string        `json:"location"`
	Shooter  string        `json:"shooter"`
	Pages    []PageSummary `json:"pages"`
	Targets  int           `json:"targets"` // totals, for a list that does not expand the pages
	Holes    int           `json:"holes"`
}

// PageSummary is one target page in the index: where it was, and what was shot at it.
type PageSummary struct {
	ID        string          `json:"id"`
	Label     string          `json:"label"`
	DistanceM float64         `json:"distance_m"`
	Photo     string          `json:"photo,omitempty"`
	Targets   []TargetSummary `json:"targets"`
}

// TargetSummary is one target of a page: its label, its calibre and how many holes it carries.
type TargetSummary struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Caliber string `json:"caliber,omitempty"`
	Holes   int    `json:"holes"`
	Dataset string `json:"dataset,omitempty"`
}

var illegal = regexp.MustCompile(`[\\/:*?"<>|\x00-\x1f]`)

// FolderName is ddmmyyyy_<location>_<shooter>, exactly as typed apart from what a file system forbids.
func FolderName(date, location, shooter string) string {
	clean := func(s, fallback string) string {
		s = illegal.ReplaceAllString(s, "_")
		s = strings.ReplaceAll(s, " ", "_")
		s = strings.Trim(s, "._ ")
		if s == "" {
			return fallback
		}
		return s
	}
	d := strings.ReplaceAll(date, "-", "") // 2026-12-12 -> 20261212
	if len(d) == 8 {                       // yyyymmdd -> ddmmyyyy
		d = d[6:8] + d[4:6] + d[0:4]
	}
	return clean(d, "00000000") + "_" + clean(location, "Range") + "_" + clean(shooter, "Unknown")
}

// Entries scans the root for entry directories, newest first.
func (s *Store) Entries() ([]Summary, error) {
	ents, err := os.ReadDir(s.entriesDir())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Summary{}, nil // a logbook with no data folder yet is simply empty
		}
		return nil, err
	}
	out := []Summary{}
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		dir := e.Name()
		if strings.HasPrefix(dir, ".") {
			continue
		}
		doc, err := s.Load(dir)
		if err != nil {
			continue // a directory without a readable document is not an entry
		}
		sum := Summary{Dir: dir, Date: doc.Entry.Date, Location: doc.Entry.Location.Name, Shooter: doc.Entry.Shooter,
			Pages: []PageSummary{}}
		for _, p := range doc.Entry.Places {
			page := PageSummary{ID: p.ID, Label: p.Label, DistanceM: p.DistanceM, Photo: p.Photo, Targets: []TargetSummary{}}
			for _, t := range p.Targets {
				page.Targets = append(page.Targets, TargetSummary{
					ID: t.ID, Label: t.Label, Caliber: t.Caliber, Holes: len(t.Impacts), Dataset: t.Dataset,
				})
				sum.Holes += len(t.Impacts)
			}
			sum.Targets += len(page.Targets)
			sum.Pages = append(sum.Pages, page)
		}
		out = append(out, sum)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date > out[j].Date
		}
		return out[i].Dir < out[j].Dir
	})
	return out, nil
}

// Load reads one entry's document.
func (s *Store) Load(dir string) (*model.Document, error) {
	b, err := os.ReadFile(filepath.Join(s.entriesDir(), dir, "logbook.json"))
	if err != nil {
		return nil, err
	}
	d, err := decodeJSON(b, s.Units)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	// The same session imported as a CSV, an XLSX and a FIT file is one session: fold them, so a
	// page maps to a session and not to a file. Saved in this shape on the next write.
	datasets, renamed := FoldSessions(d.Entry.Datasets)
	d.Entry.Datasets = datasets
	RepointTargets(d, renamed)
	return d, nil
}

// Save writes the document atomically and rebuilds index.json.
func (s *Store) Save(dir string, d *model.Document) error {
	path := filepath.Join(s.entriesDir(), dir)
	if err := os.MkdirAll(path, 0o755); err != nil {
		return err
	}
	// created_at belongs to the record, not to the copy the page is holding: if the incoming
	// document has none (an older entry, or a stale page copy), keep the one already on disk
	now := time.Now().UTC().Format(time.RFC3339)
	if d.CreatedAt == "" {
		if b, err := os.ReadFile(filepath.Join(path, "logbook.json")); err == nil {
			var old struct {
				CreatedAt string `json:"created_at"`
			}
			if json.Unmarshal(b, &old) == nil {
				d.CreatedAt = old.CreatedAt
			}
		}
	}
	if d.CreatedAt == "" {
		d.CreatedAt = now
	}
	d.ModifiedAt = now
	b, err := encodeJSON(d, s.Units)
	if err != nil {
		return err
	}
	// a unique temp file per write: two saves landing together must not rename the same temp away
	// under each other
	fh, err := os.CreateTemp(path, ".logbook.json-*.tmp")
	if err != nil {
		return err
	}
	tmp := fh.Name()
	if _, err := fh.Write(b); err != nil {
		fh.Close()
		os.Remove(tmp)
		return err
	}
	if err := fh.Sync(); err != nil {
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
	if err := os.Rename(tmp, filepath.Join(path, "logbook.json")); err != nil {
		os.Remove(tmp)
		return err
	}
	return s.rebuildIndex()
}

// RebuildIndex writes index.json from the directories on disk.
func (s *Store) RebuildIndex() error { return s.rebuildIndex() }

func (s *Store) rebuildIndex() error {
	entries, err := s.Entries()
	if err != nil {
		return err
	}
	if entries == nil {
		entries = []Summary{}
	}
	index := struct {
		Entries []Summary `json:"entries"`
		Rifles  []string  `json:"rifles"`
	}{Entries: entries, Rifles: s.RiflesIndex()}
	b, err := json.MarshalIndent(index, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.Root, ".index.json.tmp")
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.Root, "index.json"))
}

// Create makes a new entry directory and its document.
func (s *Store) Create(date, location, shooter string) (string, *model.Document, error) {
	dir := FolderName(date, location, shooter)
	for i := 2; ; i++ {
		if _, err := os.Stat(filepath.Join(s.entriesDir(), dir)); errors.Is(err, os.ErrNotExist) {
			break
		}
		dir = fmt.Sprintf("%s_%d", FolderName(date, location, shooter), i)
	}
	for _, sub := range []string{"source_artefacts", "output_artefacts", "chrono", "kestrel"} {
		if err := os.MkdirAll(filepath.Join(s.entriesDir(), dir, sub), 0o755); err != nil {
			return "", nil, err
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	d := &model.Document{Format: 1, App: AppName, CreatedAt: now, ModifiedAt: now}
	d.Entry = model.Entry{
		Datasets: []model.Dataset{},
		Places:   []model.ShotPlace{},
		ID:       newID(),
		Folder:   dir,
		Date:     date,
		Shooter:  shooter,
		Location: model.Location{Name: location},
	}
	if err := s.Save(dir, d); err != nil {
		return "", nil, err
	}
	return dir, d, nil
}

// ImportChrono copies a chronograph file into chrono/ under `name` (its original file name) and
// returns the datasets it produced. An empty name uses the source's own base name.
func (s *Store) ImportChrono(dir string, srcPath string, name string) ([]model.Dataset, error) {
	datasets, err := chrono.Parse(srcPath)
	if err != nil {
		return nil, err
	}
	if name == "" {
		name = filepath.Base(srcPath)
	}
	dst := filepath.Join(s.entriesDir(), dir, "chrono", name)
	if si, err := os.Stat(srcPath); err == nil {
		if di, err := os.Stat(dst); err == nil && os.SameFile(si, di) {
			// already in place: parse it, do not copy it onto itself
		} else if err := copyFile(srcPath, dst); err != nil {
			return nil, err
		}
	} else if err := copyFile(srcPath, dst); err != nil {
		return nil, err
	}
	rel := filepath.ToSlash(filepath.Join("chrono", name))
	for i := range datasets {
		datasets[i].ID = newID()
		datasets[i].File = rel
		datasets[i].Files = []string{rel}
		datasets[i].ImportedAt = time.Now()
	}
	return datasets, nil
}

// ReadChrono parses a chronograph file that is already in the entry's chrono/ directory, without
// copying anything: the same session can be read from any of the files it was imported from.
func (s *Store) ReadChrono(dir, name string) ([]model.Dataset, error) {
	datasets, err := chrono.Parse(filepath.Join(s.entriesDir(), dir, "chrono", name))
	if err != nil {
		return nil, err
	}
	rel := filepath.ToSlash(filepath.Join("chrono", name))
	for i := range datasets {
		datasets[i].File = rel
	}
	return datasets, nil
}

// ImportPhoto copies a photo into source_artefacts/ and returns the path to render, the path to the
// original as uploaded, and the original file name.
func (s *Store) ImportPhoto(dir, placeID, srcPath string) (photo, source, originalName string, err error) {
	ext := strings.ToLower(filepath.Ext(srcPath))
	originalName = filepath.Base(srcPath)
	dstDir := filepath.Join(s.entriesDir(), dir, "source_artefacts")
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return "", "", "", err
	}
	storedName := placeID + ext
	if err := copyFile(srcPath, filepath.Join(dstDir, storedName)); err != nil {
		return "", "", "", err
	}
	source = filepath.ToSlash(filepath.Join("source_artefacts", storedName))

	photo = source
	if ext == ".heic" || ext == ".heif" {
		// Go cannot decode HEIC without cgo, so a JPEG working copy is made at import.
		jpegName := placeID + ".jpg"
		if err := convertHEIC(srcPath, filepath.Join(dstDir, jpegName)); err != nil {
			return "", source, originalName, fmt.Errorf("HEIC conversion failed (%w): upload a JPEG instead", err)
		}
		photo = filepath.ToSlash(filepath.Join("source_artefacts", jpegName))
	}
	return photo, source, originalName, nil
}

// convertHEIC uses whatever the platform offers; it is best effort and its failure is explained.
func convertHEIC(src, dst string) error {
	candidates := [][]string{
		{"sips", "-s", "format", "jpeg", src, "--out", dst}, // macOS
		{"heif-convert", "-q", "92", src, dst},              // libheif
		{"magick", src, dst},                                // ImageMagick
	}
	var last error
	for _, c := range candidates {
		if _, err := exec.LookPath(c[0]); err != nil {
			continue
		}
		if out, err := exec.Command(c[0], c[1:]...).CombinedOutput(); err != nil {
			last = fmt.Errorf("%s: %v: %s", c[0], err, strings.TrimSpace(string(out)))
			continue
		}
		return nil
	}
	if last == nil {
		last = errors.New("no HEIC converter found (sips, heif-convert or magick)")
	}
	return last
}

func copyFile(src, dst string) error {
	// Never copy a file onto itself: os.Create would truncate the source before it is read.
	if si, err := os.Stat(src); err == nil {
		if di, err := os.Stat(dst); err == nil && os.SameFile(si, di) {
			return nil
		}
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// safeLoadFolder turns a page or target name into a folder name that is safe on disk.
func safeLoadFolder(name string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(name) {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			b.WriteRune('_')
		default:
			if r < 32 {
				b.WriteRune('_')
			} else {
				b.WriteRune(r)
			}
		}
	}
	out := strings.Trim(strings.TrimSpace(b.String()), ".")
	if out == "" {
		return "untitled"
	}
	return out
}

// ImportLoadFile copies a load file (ChamberSim, GRT, QuickLoad, ...) into the entry's own folder,
// under loads/<target page>/<target>/<file name>, and returns the path relative to the entry.
// The source may change later; this local copy is the original that was used.
func (s *Store) ImportLoadFile(dir, pageName, targetName, sourcePath string) (string, error) {
	if dir == "" || sourcePath == "" {
		return "", fmt.Errorf("no entry or source file")
	}
	base := filepath.Base(sourcePath)
	if base == "" || base == "." || base == string(filepath.Separator) {
		return "", fmt.Errorf("bad load file name")
	}
	relDir := filepath.Join("loads", safeLoadFolder(pageName), safeLoadFolder(targetName))
	dstDir := filepath.Join(s.entriesDir(), dir, relDir)
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(dstDir, base)
	rel := filepath.ToSlash(filepath.Join(relDir, base))
	absSrc, _ := filepath.Abs(sourcePath)
	absDst, _ := filepath.Abs(dst)
	if absSrc == absDst {
		return rel, nil // already the local copy
	}
	src, err := os.Open(sourcePath)
	if err != nil {
		return "", err
	}
	defer src.Close()
	fh, err := os.CreateTemp(dstDir, ".load-*.tmp")
	if err != nil {
		return "", err
	}
	tmp := fh.Name()
	if _, err := io.Copy(fh, src); err != nil {
		fh.Close()
		os.Remove(tmp)
		return "", err
	}
	if err := fh.Close(); err != nil {
		os.Remove(tmp)
		return "", err
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return rel, nil
}

// Abs resolves a path stored in the document against the entry directory.
func (s *Store) Abs(dir, rel string) string {
	if filepath.IsAbs(rel) {
		return rel
	}
	return filepath.Join(s.entriesDir(), dir, filepath.FromSlash(rel))
}

// FileInfo is one file in an entry's sub-directory.
type FileInfo struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Used int    `json:"used"` // datasets that point at it (chrono only)
}

// Files lists a sub-directory of an entry, newest name first.
func (s *Store) Files(dir, sub string) ([]FileInfo, error) {
	ents, err := os.ReadDir(filepath.Join(s.entriesDir(), dir, sub))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []FileInfo{}, nil
		}
		return nil, err
	}
	out := []FileInfo{}
	for _, e := range ents {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, FileInfo{Name: e.Name(), Size: info.Size()})
	}
	return out, nil
}

// RenameEntry changes the date, location or shooter and renames the directory to match, keeping
// the document and every artefact with it. Returns the new directory name.
func (s *Store) RenameEntry(dir, date, location, shooter string) (string, error) {
	doc, err := s.Load(dir)
	if err != nil {
		return dir, err
	}
	doc.Entry.Date = date
	doc.Entry.Location.Name = location
	doc.Entry.Shooter = shooter
	newDir := s.FolderFor(dir, date, location, shooter)
	if newDir == dir {
		if err := s.Save(dir, doc); err != nil {
			return dir, err
		}
		return dir, nil
	}
	if err := os.Rename(filepath.Join(s.entriesDir(), dir), filepath.Join(s.entriesDir(), newDir)); err != nil {
		return dir, err
	}
	doc.Entry.Folder = newDir
	if err := s.Save(newDir, doc); err != nil {
		return newDir, err
	}
	return newDir, nil
}

// FolderFor is the directory this date, location and shooter get: the folder name, or the next free
// one beside it. RenameEntry uses it, so the question can name the directory that will result.
func (s *Store) FolderFor(dir, date, location, shooter string) string {
	name := FolderName(date, location, shooter)
	if name == dir {
		return dir
	}
	if _, err := os.Stat(filepath.Join(s.entriesDir(), name)); err == nil {
		for i := 2; ; i++ {
			cand := fmt.Sprintf("%s_%d", name, i)
			if _, err := os.Stat(filepath.Join(s.entriesDir(), cand)); errors.Is(err, os.ErrNotExist) {
				return cand
			}
		}
	}
	return name
}

// DeleteEntry removes an entry directory and everything in it.
func (s *Store) DeleteEntry(dir string) error {
	if dir == "" || strings.Contains(dir, "..") || strings.ContainsAny(dir, `/\`) {
		return errors.New("invalid entry")
	}
	if err := os.RemoveAll(filepath.Join(s.entriesDir(), dir)); err != nil {
		return err
	}
	return s.rebuildIndex()
}

// DeleteFile removes one file from a sub-directory.
func (s *Store) DeleteFile(dir, sub, name string) error {
	if name == "" || strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return errors.New("invalid file name")
	}
	return os.Remove(filepath.Join(s.entriesDir(), dir, sub, name))
}

// ImportFile copies a file into a sub-directory, keeping its name and adding a suffix on a clash.
func (s *Store) ImportFile(dir, sub, srcPath, name string) (string, error) {
	if name == "" {
		name = filepath.Base(srcPath)
	}
	dstDir := filepath.Join(s.entriesDir(), dir, sub)
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return "", err
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	final := name
	for i := 2; ; i++ {
		if _, err := os.Stat(filepath.Join(dstDir, final)); errors.Is(err, os.ErrNotExist) {
			break
		}
		final = fmt.Sprintf("%s_%d%s", base, i, ext)
	}
	if err := copyFile(srcPath, filepath.Join(dstDir, final)); err != nil {
		return "", err
	}
	return filepath.ToSlash(filepath.Join(sub, final)), nil
}
