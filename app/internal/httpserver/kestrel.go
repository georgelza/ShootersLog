////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.22.7.1
//   File                  :   kestrel.go
//   Created               :   26 Dec 2026
//   Revised               :   26 Dec 2026 @ 12:00
//
//   Kestrel CSV files stored in the entry's kestrel/ folder: list, read, upload and remove.
//
//   Functions/Types:
//       func (Server) kestrelDayFirst()
//       func (Server) kestrelFiles()
//       func (Server) parseKestrelFile()
//       func (Server) handleKestrelFiles()
//       func (Server) handleKestrel()
//       func (Server) handleKestrelPath()
//       func (Server) handleKestrelFile()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	kestrelcsv "logbook/internal/kestrel"
	"logbook/internal/logging"
)

// kestrelDayFirst says how an ambiguous slash date in a weather log CSV is read: the Settings
// date format is dd/mm/yyyy unless the user chose mm/dd/yyyy.
func (s *Server) kestrelDayFirst() bool {
	return s.Config == nil || s.Config.DateFormat != "mm/dd/yyyy"
}

// weatherDeviceKey normalises the three supported environmental devices to their folder/name:
// kestrel, calypso (Mini All-in-One) and vortex (ACE Ballistic Weather Meter).
func weatherDeviceKey(device string) string {
	switch strings.ToLower(strings.TrimSpace(device)) {
	case "calypso":
		return "calypso"
	case "vortex":
		return "vortex"
	default:
		return "kestrel"
	}
}

func weatherDeviceFormat(key string) string {
	switch key {
	case "calypso":
		return "calypso-anemotracker/csv"
	case "vortex":
		return "vortex-geoballistics/csv"
	default:
		return "kestrel-link/csv"
	}
}

func (s *Server) kestrelFiles(dir, sub string) ([]string, error) {
	files, err := s.Store.Files(dir, sub)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.Name)
	}
	return out, nil
}

func (s *Server) parseKestrelFile(dir, sub, name string) (*kestrelcsv.Log, string, error) {
	rel := filepath.ToSlash(filepath.Join(sub, name))
	data, err := os.ReadFile(s.Store.Abs(dir, rel))
	if err != nil {
		return nil, rel, err
	}
	log, err := kestrelcsv.Parse(data, kestrelcsv.Options{Name: name, DayFirst: s.kestrelDayFirst()})
	if log != nil {
		log.Format = weatherDeviceFormat(sub)
	}
	return log, rel, err
}

// handleKestrelFiles serves GET /api/kestrel-files/<dir>: the CSV files in the entry's kestrel/.
func (s *Server) handleKestrelFiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	dir := strings.TrimPrefix(r.URL.Path, "/api/kestrel-files/")
	device := weatherDeviceKey(r.URL.Query().Get("device"))
	files, err := s.Store.Files(dir, device)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"files": files, "device": device})
}

// handleKestrel serves GET /api/kestrel/<dir>?name=<file> (parsed readings) and
// POST /api/kestrel/<dir> (multipart upload into kestrel/).
func (s *Server) handleKestrel(w http.ResponseWriter, r *http.Request) {
	dir := strings.TrimPrefix(r.URL.Path, "/api/kestrel/")
	switch r.Method {
	case http.MethodGet:
		name := strings.TrimSpace(r.URL.Query().Get("name"))
		if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
			http.Error(w, "a valid weather log file name is required", http.StatusBadRequest)
			return
		}
		device := weatherDeviceKey(r.URL.Query().Get("device"))
		log, rel, err := s.parseKestrelFile(dir, device, name)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"name": name, "path": rel, "device": device, "log": log})
	case http.MethodPost:
		if s.Store == nil {
			http.Error(w, "no logbook open", http.StatusInternalServerError)
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		defer file.Close()
		tmp, err := tempFile(file, header.Filename)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer os.Remove(tmp)
		device := weatherDeviceKey(r.FormValue("device"))
		data, err := os.ReadFile(tmp)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		log, err := kestrelcsv.Parse(data, kestrelcsv.Options{Name: header.Filename, DayFirst: s.kestrelDayFirst()})
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		rel, err := s.Store.ImportFile(dir, device, tmp, filepath.Base(header.Filename))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		name := filepath.Base(rel)
		log.Name = name
		log.Format = weatherDeviceFormat(device)
		logging.Infof("%s log imported: %s -> %s (%d readings)", device, header.Filename, dir, len(log.Readings))
		writeJSON(w, map[string]any{"name": name, "path": rel, "device": device, "log": log})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleKestrelPath serves POST /api/kestrel-path/<dir>: copy a Kestrel CSV from a path chosen in
// the window's file panel into the entry's kestrel/ folder.
func (s *Server) handleKestrelPath(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	dir := strings.TrimPrefix(r.URL.Path, "/api/kestrel-path/")
	var req struct {
		Path   string `json:"path"`
		Device string `json:"device"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	src := strings.TrimSpace(req.Path)
	if src == "" {
		http.Error(w, "no path", http.StatusBadRequest)
		return
	}
	device := weatherDeviceKey(req.Device)
	data, err := os.ReadFile(src)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	log, err := kestrelcsv.Parse(data, kestrelcsv.Options{Name: filepath.Base(src), DayFirst: s.kestrelDayFirst()})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	rel, err := s.Store.ImportFile(dir, device, src, filepath.Base(src))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	name := filepath.Base(rel)
	log.Name = name
	log.Format = weatherDeviceFormat(device)
	logging.Infof("%s log imported: %s -> %s (%d readings)", device, filepath.Base(src), dir, len(log.Readings))
	writeJSON(w, map[string]any{"name": name, "path": rel, "device": device, "log": log})
}

// handleKestrelFile serves DELETE /api/kestrel-file/<dir>?name=<file>.
func (s *Server) handleKestrelFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	dir := strings.TrimPrefix(r.URL.Path, "/api/kestrel-file/")
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		http.Error(w, "a valid weather log file name is required", http.StatusBadRequest)
		return
	}
	device := weatherDeviceKey(r.URL.Query().Get("device"))
	if err := s.Store.DeleteFile(dir, device, name); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	files, _ := s.kestrelFiles(dir, device)
	logging.Infof("%s log removed: %s from %s", device, name, dir)
	writeJSON(w, map[string]any{"files": files, "device": device})
}
