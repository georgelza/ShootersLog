////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   store
//   Version               :   0.21.0
//   File                  :   entryimport.go
//   Created               :   18 Dec 2026
//   Revised               :   18 Dec 2026
//
//   Importing complete entry data packs: validation with the offending field, canonical entry
//   folder names, and conflicts the caller can resolve by changing shooter/location.
//
//   Functions/Types:
//       type EntryPackEdit struct
//       type EntryPackError struct
//       type EntryPackInfo struct
//       func validateEntryDocument()
//       func (Store) loadEntryPack()
//       func (Store) InspectEntryPack()
//       func (Store) ImportEntryPack()
//       func copyTree()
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
	"os"
	"path/filepath"
	"strings"
	"time"

	"logbook/internal/model"
)

// EntryPackEdit lets the user change the entry's identity while importing (to resolve a folder
// name conflict).
type EntryPackEdit struct {
	Date     string `json:"date,omitempty"`
	Location string `json:"location,omitempty"`
	Shooter  string `json:"shooter,omitempty"`
}

// EntryPackError is a structured import failure: validation errors name the field/element that
// failed; conflict errors carry the desired folder name and identity so the UI can ask for a new
// shooter or location.
type EntryPackError struct {
	Kind     string `json:"kind"` // "validation" | "conflict" | "io"
	Field    string `json:"field,omitempty"`
	Message  string `json:"message"`
	Dir      string `json:"dir,omitempty"`
	Date     string `json:"date,omitempty"`
	Location string `json:"location,omitempty"`
	Shooter  string `json:"shooter,omitempty"`
}

func (e *EntryPackError) Error() string {
	if e.Field != "" {
		return e.Field + ": " + e.Message
	}
	return e.Message
}

// EntryPackInfo is what an entry pack says about itself before it is imported.
type EntryPackInfo struct {
	Source   string `json:"source"`
	Dir      string `json:"dir"`
	Date     string `json:"date"`
	Location string `json:"location"`
	Shooter  string `json:"shooter"`
}

func validationErr(field, format string, args ...any) *EntryPackError {
	return &EntryPackError{Kind: "validation", Field: field, Message: fmt.Sprintf(format, args...)}
}

// validateEntryDocument checks the document's shape and essential fields, naming the first bad
// field so the import popup can say what failed.
func validateEntryDocument(d *model.Document) *EntryPackError {
	if d.Format != 1 {
		return validationErr("format", "expected entry format 1, got %d", d.Format)
	}
	if strings.TrimSpace(d.Entry.ID) == "" {
		return validationErr("entry.id", "entry id is missing")
	}
	if strings.TrimSpace(d.Entry.Date) == "" {
		return validationErr("entry.date", "entry date is missing")
	}
	if _, err := time.Parse("2006-01-02", d.Entry.Date); err != nil {
		return validationErr("entry.date", "date %q is not yyyy-mm-dd", d.Entry.Date)
	}
	if strings.TrimSpace(d.Entry.Shooter) == "" {
		return validationErr("entry.shooter", "shooter name is missing")
	}
	if strings.TrimSpace(d.Entry.Location.Name) == "" {
		return validationErr("entry.location.name", "location name is missing")
	}
	for pi := range d.Entry.Places {
		place := &d.Entry.Places[pi]
		if strings.TrimSpace(place.ID) == "" {
			return validationErr(fmt.Sprintf("entry.shotPlaces[%d].id", pi), "page id is missing")
		}
		for ti := range place.Targets {
			t := &place.Targets[ti]
			if strings.TrimSpace(t.ID) == "" {
				return validationErr(fmt.Sprintf("entry.shotPlaces[%d].targets[%d].id", pi, ti), "target id is missing")
			}
			for ii := range t.Impacts {
				if t.Impacts[ii].N <= 0 {
					return validationErr(fmt.Sprintf("entry.shotPlaces[%d].targets[%d].impacts[%d].n", pi, ti, ii),
						"shot number must be positive, got %d", t.Impacts[ii].N)
				}
			}
		}
	}
	return nil
}

// loadEntryPack reads and validates one entry pack directory.
func (s *Store) loadEntryPack(srcDir string) (*model.Document, string, error) {
	srcAbs, err := filepath.Abs(srcDir)
	if err != nil {
		return nil, "", err
	}
	info, err := os.Stat(srcAbs)
	if err != nil {
		return nil, "", &EntryPackError{Kind: "io", Field: "path", Message: err.Error()}
	}
	if !info.IsDir() {
		return nil, "", &EntryPackError{Kind: "validation", Field: "path", Message: srcDir + " is not a directory"}
	}
	b, err := os.ReadFile(filepath.Join(srcAbs, "logbook.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, "", &EntryPackError{Kind: "validation", Field: "logbook.json", Message: "not an entry data pack (no logbook.json)"}
		}
		return nil, "", &EntryPackError{Kind: "io", Field: "logbook.json", Message: err.Error()}
	}
	doc, err := decodeJSON(b, s.Units)
	if err != nil {
		var typeErr *json.UnmarshalTypeError
		var syntaxErr *json.SyntaxError
		switch {
		case errors.As(err, &typeErr):
			field := typeErr.Field
			if field == "" {
				field = "logbook.json"
			}
			return nil, "", &EntryPackError{Kind: "validation", Field: field,
				Message: fmt.Sprintf("invalid value %q (expected %s)", typeErr.Value, typeErr.Type)}
		case errors.As(err, &syntaxErr):
			return nil, "", &EntryPackError{Kind: "validation", Field: "logbook.json",
				Message: fmt.Sprintf("invalid JSON near byte %d", syntaxErr.Offset)}
		default:
			return nil, "", &EntryPackError{Kind: "validation", Field: "logbook.json", Message: err.Error()}
		}
	}
	if verr := validateEntryDocument(doc); verr != nil {
		return nil, "", verr
	}
	return doc, srcAbs, nil
}

// InspectEntryPack validates a pack without copying it.
func (s *Store) InspectEntryPack(srcDir string) (*EntryPackInfo, error) {
	doc, srcAbs, err := s.loadEntryPack(srcDir)
	if err != nil {
		return nil, err
	}
	return &EntryPackInfo{
		Source:   srcAbs,
		Dir:      FolderName(doc.Entry.Date, doc.Entry.Location.Name, doc.Entry.Shooter),
		Date:     doc.Entry.Date,
		Location: doc.Entry.Location.Name,
		Shooter:  doc.Entry.Shooter,
	}, nil
}

// ImportEntryPack copies a complete entry data pack into this logbook's data/ folder. The target
// folder is named from the entry's date/location/shooter; if it already exists a conflict error
// is returned so the caller can ask for another shooter or location (or pass edits to retry).
func (s *Store) ImportEntryPack(srcDir string, edits ...EntryPackEdit) (string, error) {
	doc, srcAbs, err := s.loadEntryPack(srcDir)
	if err != nil {
		return "", err
	}
	if len(edits) > 0 {
		e := edits[0]
		if strings.TrimSpace(e.Date) != "" {
			doc.Entry.Date = strings.TrimSpace(e.Date)
		}
		if strings.TrimSpace(e.Location) != "" {
			doc.Entry.Location.Name = strings.TrimSpace(e.Location)
		}
		if strings.TrimSpace(e.Shooter) != "" {
			doc.Entry.Shooter = strings.TrimSpace(e.Shooter)
		}
		if verr := validateEntryDocument(doc); verr != nil {
			return "", verr
		}
	}
	entriesAbs, _ := filepath.Abs(s.entriesDir())
	if rel, err := filepath.Rel(entriesAbs, srcAbs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "." {
		return "", &EntryPackError{Kind: "validation", Field: "path", Message: "that entry is already inside this logbook's data folder"}
	}
	dir := FolderName(doc.Entry.Date, doc.Entry.Location.Name, doc.Entry.Shooter)
	final := filepath.Join(s.entriesDir(), dir)
	if _, err := os.Stat(final); err == nil {
		return "", &EntryPackError{
			Kind: "conflict", Field: "entry", Dir: dir,
			Date: doc.Entry.Date, Location: doc.Entry.Location.Name, Shooter: doc.Entry.Shooter,
			Message: fmt.Sprintf("an entry folder named %q already exists", dir),
		}
	}
	if err := os.MkdirAll(s.entriesDir(), 0o755); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(s.entriesDir(), ".import-*")
	if err != nil {
		return "", err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(tmp)
		}
	}()
	if err := copyTree(srcAbs, tmp); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, final); err != nil {
		return "", err
	}
	cleanup = false
	doc.Entry.Folder = dir
	if err := s.Save(dir, doc); err != nil {
		_ = os.RemoveAll(final)
		return "", err
	}
	return dir, nil
}

// copyTree copies regular files and directories from src into dst (created), skipping symlinks.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if err := copyFile(path, target); err != nil {
			return err
		}
		if fi, err := d.Info(); err == nil {
			_ = os.Chmod(target, fi.Mode().Perm())
		}
		return nil
	})
}
