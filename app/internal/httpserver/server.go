////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.22.7.1
//   File                  :   server.go
//   Created               :   14 Dec 2026
//   Revised               :   24 Dec 2026 @ 10:45
//
//   The HTTP API and the page it serves: the document as JSON, photos, chronograph files, export and report.
//
//   Functions/Types:
//       type TargetView struct
//       type ShotView struct
//       type EntryResponse struct
//       func (Server) entryResponse()
//       type PhotoFile struct
//       type FileUse struct
//       type ChronoFile struct
//       type Server struct
//       func (Server) Handler()
//       func (Server) export()
//       func stats()
//       func writeJSON()
//       func energyAndPower()
//       func derive()
//       func datasetByID()
//       func tempFile()
//       func datasetFiles()
//       func containsString()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

// Package httpserver is the v0.1 interface: the document as JSON, the photo as a file, one page.
package httpserver

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"logbook/internal/config"
	"logbook/internal/groupmath"
	"logbook/internal/loadfile"
	"logbook/internal/logging"
	"logbook/internal/model"
	"logbook/internal/render"
	"logbook/internal/store"
)

const (
	Author    = "George Leonard"
	Email     = "georgelza@gmail.com"
	Version   = "0.22.7.1"
	Copyright = "Copyright 2026, - G Leonard"
)

//go:embed web
var webFS embed.FS

// TargetView is one target's derived numbers.
type TargetView struct {
	Group   groupmath.Stats   `json:"group"`
	Session groupmath.Session `json:"session"`
	Speeds  []ShotView        `json:"speeds"`
}

// ShotView is what an impact's partner in the dataset says.
type ShotView struct {
	N           int      `json:"n"`
	Velocity    *float64 `json:"velocity_mps,omitempty"`
	Time        *string  `json:"time,omitempty"`
	Shot        int      `json:"shot,omitempty"` // 1-based in the dataset, 0 = not mapped
	EnergyJ     *float64 `json:"energy_J,omitempty"`
	PowerFactor *float64 `json:"powerFactor,omitempty"`
	// TargetVelocity is the retained speed at the page's distance (m/s), and BCModel is the drag
	// model it used ("G7" or "G1"); both absent without a ballistic coefficient.
	TargetVelocity *float64 `json:"targetVelocity_mps,omitempty"`
	BCModel        string   `json:"bcModel,omitempty"`
	// SpinRpm is the bullet's rotation at the muzzle from speed and the barrel twist length;
	// SupersonicDistanceM / SupersonicTimeS are where and when its speed falls to Mach 1 (the
	// supersonic → transonic boundary); TimeToTargetS is flight time over the target page distance.
	SpinRpm             *float64 `json:"spinRpm,omitempty"`
	SupersonicDistanceM *float64 `json:"supersonicDistance_m,omitempty"`
	SupersonicTimeS     *float64 `json:"supersonicTime_s,omitempty"`
	TimeToTargetS       *float64 `json:"timeToTarget_s,omitempty"`
}

// EntryResponse is the document plus what the app derives from it, and the units this entry uses
// (config.json overlaid by the entry's own choices).
type EntryResponse struct {
	Entry      model.Document                   `json:"document"`
	Derived    map[string]map[string]TargetView `json:"derived"`
	Units      map[string]string                `json:"units"`
	Quantities []config.Quantity                `json:"quantities"`
}

// entryResponse builds the reply, resolving the units for this entry.
func (s *Server) entryResponse(doc *model.Document) EntryResponse {
	merged := config.Default()
	merged.Units = map[string]string{}
	for k, v := range s.Config.Units {
		merged.Units[k] = v
	}
	for k, v := range doc.Units {
		if v != "" {
			merged.Units[k] = v
		}
	}
	return EntryResponse{Entry: *doc, Derived: derive(doc), Units: merged.Units, Quantities: merged.Quantities()}
}

// Build is set by main, so the page can say which binary it is talking to (the const Version is the
// project's own, written into the document).
var Build = "dev"

// PhotoFile is one picture in the entry's library: its name, size, the folder it lives in and the
// path that opens it.
type PhotoFile struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Folder string `json:"folder"` // photos | output_artefacts
	Path   string `json:"path"`   // relative to the entry
}

// FileUse is one target page whose targets read a chronograph file: the targets are their 1-based
// ordinals on the page (Target 1, Target 2, ...), the same numbers the badges use.
type FileUse struct {
	Page    string `json:"page"`
	Targets []int  `json:"targets"`
}

// ChronoFile is one file in chrono/ as the files list sees it: its size, how many sessions it
// belongs to, and which target pages and targets read those sessions.
type ChronoFile struct {
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	Used    int       `json:"used"`
	Targets []FileUse `json:"targets"`
}

// Server serves the logbook.
type Server struct {
	Store  *store.Store
	Config *config.Config
	// grtRunning is a test hook for GRT's running-process check; nil uses the OS probe.
	grtRunning func() bool
	// gmpConfigDir is a test hook for GMP's per-user folder (GRTMultiPlatform); nil uses
	// os.UserConfigDir()/GRTMultiPlatform. Returning "" disables the standard user folder.
	gmpConfigDir func() string
	// OnConfigChange is called after /api/config has saved new settings (the window uses it to
	// refresh menu items such as Tools ▸ Open).
	OnConfigChange func(*config.Config)
	// elevationURL is a test hook for the elevation lookup endpoint; "" uses Open-Meteo.
	elevationURL string
	// weatherArchiveURL and weatherForecastURL are test hooks for the public weather lookup;
	// "" uses Open-Meteo's archive (historical) and forecast endpoints.
	weatherArchiveURL  string
	weatherForecastURL string
}

// Handler returns the mux.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	sub, _ := fs.Sub(webFS, "web")
	static := http.FileServer(http.FS(sub))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		static.ServeHTTP(w, r)
	}))

	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			logging.Debugf("settings read")
			writeJSON(w, map[string]any{"config": s.Config, "quantities": s.Config.Quantities(), "version": Build, "logFile": logging.Path()})
		case http.MethodPut:
			var c config.Config
			if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if err := c.Save(s.Store.Root); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			s.Config = &c
			oldLevel, newLevel := logging.SetLevel(c.LogLevel)
			if oldLevel != newLevel {
				logging.Infof("settings saved: log level %s -> %s", oldLevel, newLevel)
			} else {
				logging.Infof("settings saved (log level %s)", c.LogLevel)
			}
			if s.OnConfigChange != nil {
				s.OnConfigChange(&c)
			}
			writeJSON(w, map[string]any{"config": s.Config, "quantities": s.Config.Quantities(), "logFile": logging.Path()})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	// elevation above sea level and public weather for a latitude/longitude + date
	mux.HandleFunc("/api/elevation", s.handleElevation)
	mux.HandleFunc("/api/weather", s.handleWeather)

	// Kestrel CSV logs kept in the entry's kestrel/ folder
	mux.HandleFunc("/api/kestrel-files/", s.handleKestrelFiles)
	mux.HandleFunc("/api/kestrel-file/", s.handleKestrelFile)
	mux.HandleFunc("/api/kestrel-path/", s.handleKestrelPath)
	mux.HandleFunc("/api/kestrel/", s.handleKestrel)

	// interaction events from the page: user actions/clicks and client-side status messages
	mux.HandleFunc("/api/getting-started", s.handleGettingStarted)

	mux.HandleFunc("/api/log", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		var req struct {
			Level   string `json:"level"`
			Message string `json:"message"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if !logging.ValidLevel(req.Level) {
			http.Error(w, "invalid log level", http.StatusBadRequest)
			return
		}
		msg := strings.TrimSpace(req.Message)
		if len(msg) > 4000 {
			msg = msg[:4000]
		}
		if msg != "" {
			logging.Log(req.Level, "ui: %s", msg)
		}
		writeJSON(w, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/entry", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Date     string `json:"date"`
			Location string `json:"location"`
			Shooter  string `json:"shooter"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if req.Location == "" || req.Shooter == "" {
			http.Error(w, "location and shooter are required", http.StatusBadRequest)
			return
		}
		if req.Date == "" {
			req.Date = time.Now().Format("2006-01-02")
		}
		dir, doc, err := s.Store.Create(req.Date, req.Location, req.Shooter)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		logging.Infof("entry created: %s (%s · %s · %s)", dir, req.Date, req.Location, req.Shooter)
		writeJSON(w, map[string]any{"dir": dir, "document": doc})
	})

	// the active propellant library (ChamberSim data/propellants or GRT database)
	mux.HandleFunc("/api/propellants", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		writeJSON(w, s.propellantLibrary())
	})

	// the active projectile library (ChamberSim data/projectiles, GRT projectiles XML or database)
	mux.HandleFunc("/api/projectiles", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		writeJSON(w, s.projectileLibrary())
	})

	// the active caliber library (ChamberSim data/calibers, GRT calibers XML or database), used to
	// map cartridge names to their bullet bore/groove diameters when filtering the bullet list
	mux.HandleFunc("/api/calibers", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		writeJSON(w, s.caliberLibrary())
	})

	mux.HandleFunc("/api/entries", func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Store.Entries()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		mode := ""
		if s.Config != nil {
			mode = s.Config.EntrySort
		}
		sortEntrySummaries(list, mode)
		writeJSON(w, list)
	})

	// rename an entry: date, location, shooter, and the directory follows
	mux.HandleFunc("/api/entry-rename/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		dir := strings.TrimPrefix(r.URL.Path, "/api/entry-rename/")
		var req struct {
			Date     string `json:"date"`
			Location string `json:"location"`
			Shooter  string `json:"shooter"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if r.URL.Query().Get("preview") == "1" {
			// the directory the rename would produce, for the question the page asks
			writeJSON(w, map[string]string{"dir": s.Store.FolderFor(dir, req.Date, req.Location, req.Shooter)})
			return
		}
		newDir, err := s.Store.RenameEntry(dir, req.Date, req.Location, req.Shooter)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		logging.Infof("entry renamed: %s -> %s", dir, newDir)
		writeJSON(w, map[string]string{"dir": newDir})
	})

	// the chronograph files on disk, and the ability to remove one
	mux.HandleFunc("/api/chrono-files/", func(w http.ResponseWriter, r *http.Request) {
		dir := strings.TrimPrefix(r.URL.Path, "/api/chrono-files/")
		files, err := s.Store.Files(dir, "chrono")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		out := make([]ChronoFile, 0, len(files))
		for _, f := range files {
			out = append(out, ChronoFile{Name: f.Name, Size: f.Size, Targets: []FileUse{}})
		}
		doc, _ := s.Store.Load(dir)
		if doc != nil {
			for i := range out {
				// the datasets (sessions) this file is one encoding of
				ids := map[string]bool{}
				for _, d := range doc.Entry.Datasets {
					for _, f := range datasetFiles(d) {
						if filepath.Base(f) == out[i].Name {
							out[i].Used++
							ids[d.ID] = true
							break
						}
					}
				}
				if len(ids) == 0 {
					continue
				}
				// every target that reads one of those sessions, grouped by its target page
				for _, place := range doc.Entry.Places {
					nums := []int{}
					for ti, t := range place.Targets {
						reads := t.Dataset != "" && ids[t.Dataset]
						if !reads {
							for _, im := range t.Impacts {
								if id := impactDatasetID(t, im); id != "" && ids[id] {
									reads = true
									break
								}
							}
						}
						if reads {
							nums = append(nums, ti+1)
						}
					}
					if len(nums) > 0 {
						out[i].Targets = append(out[i].Targets, FileUse{Page: place.Label, Targets: nums})
					}
				}
			}
		}
		writeJSON(w, out)
	})

	mux.HandleFunc("/api/chrono-file/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		dir := strings.TrimPrefix(r.URL.Path, "/api/chrono-file/")
		name := r.URL.Query().Get("name")
		doc, err := s.Store.Load(dir)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if err := s.Store.DeleteFile(dir, "chrono", name); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// the session loses that file, and goes only when no file is left
		kept := doc.Entry.Datasets[:0]
		for _, d := range doc.Entry.Datasets {
			files := make([]string, 0, len(datasetFiles(d)))
			for _, f := range datasetFiles(d) {
				if filepath.Base(f) != name {
					files = append(files, f)
				}
			}
			if len(files) == 0 {
				continue
			}
			d.Files = files
			d.File = files[0]
			kept = append(kept, d)
		}
		doc.Entry.Datasets = kept
		if err := s.Store.Save(dir, doc); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"document": doc, "derived": derive(doc)})
	})

	// which file of one session the entry reads: the same Garmin session comes as CSV, XLSX and
	// FIT, and picking one re-reads it, so the figures belong to the file that is named
	mux.HandleFunc("/api/chrono-primary/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		dir := strings.TrimPrefix(r.URL.Path, "/api/chrono-primary/")
		var req struct {
			Dataset string `json:"dataset"`
			File    string `json:"file"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		name := filepath.Base(req.File)
		doc, err := s.Store.Load(dir)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		idx := -1
		for i := range doc.Entry.Datasets {
			if doc.Entry.Datasets[i].ID == req.Dataset {
				idx = i
			}
		}
		if idx < 0 {
			http.Error(w, "no such dataset", http.StatusBadRequest)
			return
		}
		parsed, err := s.Store.ReadChrono(dir, name)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if len(parsed) == 0 {
			http.Error(w, "nothing read from "+name, http.StatusBadRequest)
			return
		}
		// the reading that belongs to this session (a workbook can hold several)
		pick := parsed[0]
		key := store.SessionKey(doc.Entry.Datasets[idx])
		for _, d := range parsed {
			if key != "" && store.SessionKey(d) == key {
				pick = d
				break
			}
		}
		ds := &doc.Entry.Datasets[idx]
		ds.File = pick.File
		ds.Format = pick.Format
		ds.Name = pick.Name
		ds.Series = pick.Series
		ds.Shots = pick.Shots
		ds.Summary = pick.Summary
		ds.Files = append([]string{}, datasetFiles(*ds)...)
		if !containsString(ds.Files, pick.File) {
			ds.Files = append(ds.Files, pick.File)
		}
		if err := s.Store.Save(dir, doc); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"document": doc, "derived": derive(doc)})
	})

	// The same three imports, from a path instead of an upload: the window's panels hand back a
	// path, and a page cannot read a file the user chose. They are never reachable from a browser
	// that cannot name a path, and they never write outside the entry's own folders.
	mux.HandleFunc("/api/photo-path/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		dir := strings.TrimPrefix(r.URL.Path, "/api/photo-path/")
		placeID := r.URL.Query().Get("place")
		var req struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		photo, source, original, err := s.Store.ImportPhoto(dir, placeID, req.Path)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]string{"photo": photo, "source": source, "originalName": original})
	})

	mux.HandleFunc("/api/photos-path/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		dir := strings.TrimPrefix(r.URL.Path, "/api/photos-path/")
		var req struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		rel, err := s.Store.ImportFile(dir, "photos", req.Path, filepath.Base(req.Path))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		logging.Infof("photo imported: %s -> %s/%s", filepath.Base(req.Path), dir, rel)
		writeJSON(w, map[string]string{"path": rel})
	})

	mux.HandleFunc("/api/chrono-path/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		dir := strings.TrimPrefix(r.URL.Path, "/api/chrono-path/")
		var req struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		doc, err := s.Store.Load(dir)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		datasets, err := s.Store.ImportChrono(dir, req.Path, filepath.Base(req.Path))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		doc.Entry.Datasets = append(doc.Entry.Datasets, datasets...)
		merged, renamed := store.FoldSessions(doc.Entry.Datasets)
		doc.Entry.Datasets = merged
		store.RepointTargets(doc, renamed)
		if err := s.Store.Save(dir, doc); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		logging.Infof("chronograph imported: %s -> %s (%d sessions)", filepath.Base(req.Path), dir, len(datasets))
		writeJSON(w, s.entryResponse(doc))
	})

	// a plain photo library for the entry: not a target page, just pictures
	mux.HandleFunc("/api/photos/", func(w http.ResponseWriter, r *http.Request) {
		dir := strings.TrimPrefix(r.URL.Path, "/api/photos/")
		switch r.Method {
		case http.MethodGet:
			// the library: the entry's own pictures in photos/ and the overlays Export writes to
			// output_artefacts/, as one list of pictures
			out := []PhotoFile{}
			for _, folder := range []string{"photos", "output_artefacts"} {
				files, err := s.Store.Files(dir, folder)
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				for _, f := range files {
					if folder == "photos" && strings.HasPrefix(f.Name, "steel_") {
						continue // plate visualization pictures live in photos/ but are not in this library
					}
					if folder == "output_artefacts" && !isPicture(f.Name) {
						continue // a csv or a log export is not a picture
					}
					out = append(out, PhotoFile{Name: f.Name, Size: f.Size, Folder: folder, Path: folder + "/" + f.Name})
				}
			}
			writeJSON(w, out)
		case http.MethodDelete:
			// ?path=photos/x.jpg or output_artefacts/y.png; ?name= stays for photos/ alone
			folder, name := "photos", r.URL.Query().Get("name")
			if rel := r.URL.Query().Get("path"); rel != "" {
				parts := strings.SplitN(rel, "/", 2)
				if len(parts) != 2 {
					http.Error(w, "bad photo path", http.StatusBadRequest)
					return
				}
				folder, name = parts[0], parts[1]
			}
			if (folder != "photos" && folder != "output_artefacts") || name == "" || filepath.Base(name) != name {
				http.Error(w, "bad photo path", http.StatusBadRequest)
				return
			}
			if err := s.Store.DeleteFile(dir, folder, name); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			writeJSON(w, map[string]string{"deleted": folder + "/" + name})
		case http.MethodPost:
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
			rel, err := s.Store.ImportFile(dir, "photos", tmp, header.Filename)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			writeJSON(w, map[string]string{"path": rel})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/entry/", func(w http.ResponseWriter, r *http.Request) {
		dir := strings.TrimPrefix(r.URL.Path, "/api/entry/")
		switch r.Method {
		case http.MethodGet:
			doc, err := s.Store.Load(dir)
			if err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			logging.Infof("entry opened: %s (%s · %s · %s)", dir, doc.Entry.Date, doc.Entry.Location.Name, doc.Entry.Shooter)
			writeJSON(w, s.entryResponse(doc))
		case http.MethodDelete:
			if err := s.Store.DeleteEntry(dir); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			logging.Infof("entry deleted: %s", dir)
			writeJSON(w, map[string]string{"deleted": dir})
		case http.MethodPut:
			var doc model.Document
			if err := json.NewDecoder(r.Body).Decode(&doc); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if err := s.Store.Save(dir, &doc); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			logging.Debugf("entry saved: %s (pages=%d)", dir, len(doc.Entry.Places))
			writeJSON(w, s.entryResponse(&doc))
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/chrono/", func(w http.ResponseWriter, r *http.Request) {
		dir := strings.TrimPrefix(r.URL.Path, "/api/chrono/")
		doc, err := s.Store.Load(dir)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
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
		datasets, err := s.Store.ImportChrono(dir, tmp, header.Filename)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		doc.Entry.Datasets = append(doc.Entry.Datasets, datasets...)
		merged, renamed := store.FoldSessions(doc.Entry.Datasets)
		doc.Entry.Datasets = merged
		store.RepointTargets(doc, renamed)
		if err := s.Store.Save(dir, doc); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		logging.Infof("chronograph uploaded: %s -> %s (%d sessions)", header.Filename, dir, len(datasets))
		writeJSON(w, s.entryResponse(doc))
	})

	mux.HandleFunc("/api/photo/", func(w http.ResponseWriter, r *http.Request) {
		dir := strings.TrimPrefix(r.URL.Path, "/api/photo/")
		placeID := r.URL.Query().Get("place")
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
		photo, source, original, err := s.Store.ImportPhoto(dir, placeID, tmp)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]string{"photo": photo, "source": source, "originalName": original})
	})

	// a steel plate's optional visualization picture, stored in the entry's photos/ folder
	mux.HandleFunc("/api/steel-visual-path/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		dir := strings.TrimPrefix(r.URL.Path, "/api/steel-visual-path/")
		targetID := r.URL.Query().Get("target")
		if targetID == "" {
			targetID = r.URL.Query().Get("place") // older page-level call
		}
		var req struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		visual, err := s.Store.SaveSteelVisual(dir, targetID, req.Path)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]string{"visual": visual})
	})
	mux.HandleFunc("/api/steel-visual/", func(w http.ResponseWriter, r *http.Request) {
		dir := strings.TrimPrefix(r.URL.Path, "/api/steel-visual/")
		targetID := r.URL.Query().Get("target")
		if targetID == "" {
			targetID = r.URL.Query().Get("place")
		}
		switch r.Method {
		case http.MethodPost:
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
			visual, err := s.Store.SaveSteelVisual(dir, targetID, tmp)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			writeJSON(w, map[string]string{"visual": visual})
		case http.MethodDelete:
			rel := r.URL.Query().Get("path")
			if err := s.Store.DeleteSteelVisual(dir, rel); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			writeJSON(w, map[string]string{"deleted": rel})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	// the loads the user pointed us at, for the picker
	mux.HandleFunc("/api/browse", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, s.browse(r.URL.Query().Get("path")))
	})

	mux.HandleFunc("/api/loads", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, s.listLoads())
	})

	// read one load file's title and numbers
	// The rifle library: rifles.json next to config.json and index.json, plus its photos in the
	// root photos/ folder. These are the program's own internal file handlers for the window page.
	mux.HandleFunc("/api/rifles", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		list, err := s.Store.LoadRifles()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, list)
	})
	mux.HandleFunc("/api/rifles/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/rifles/")
		switch r.Method {
		case http.MethodPut, http.MethodPost:
			var rifle model.Rifle
			if err := json.NewDecoder(r.Body).Decode(&rifle); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if rifle.ID == "" {
				rifle.ID = id
			}
			if rifle.ID != id {
				http.Error(w, "rifle id does not match the path", http.StatusBadRequest)
				return
			}
			list, err := s.Store.SaveRifle(rifle)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			writeJSON(w, list)
		case http.MethodDelete:
			list, err := s.Store.DeleteRifle(id)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			writeJSON(w, list)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})
	mux.HandleFunc("/api/rifle-count/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/api/rifle-count/")
		var req struct {
			Reset bool `json:"reset"`
		}
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&req)
		}
		list, rifle, err := s.Store.UpdateRifleUsage(id, req.Reset)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"rifles": list, "rifle": rifle})
	})
	mux.HandleFunc("/api/rifle-photo", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		defer file.Close()
		q := r.URL.Query()
		photo, dir, err := s.Store.SaveRiflePhoto(q.Get("id"), q.Get("name"), q.Get("caliber"), q.Get("dir"), file, header.Filename)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]string{"photo": photo, "dir": dir})
	})
	mux.HandleFunc("/api/rifle-photo-path", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Path    string `json:"path"`
			ID      string `json:"id"`
			Name    string `json:"name"`
			Caliber string `json:"caliber"`
			Dir     string `json:"dir"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f, err := os.Open(req.Path)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		defer f.Close()
		photo, dir, err := s.Store.SaveRiflePhoto(req.ID, req.Name, req.Caliber, req.Dir, f, filepath.Base(req.Path))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]string{"photo": photo, "dir": dir})
	})
	mux.HandleFunc("/rifle-photo/", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/rifle-photo/")
		parts := strings.SplitN(rest, "/", 2)
		if len(parts) != 2 {
			http.NotFound(w, r)
			return
		}
		path, err := s.Store.RiflePhotoPath(parts[0], parts[1])
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if _, err := os.Stat(path); err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFile(w, r, path)
	})

	// import one or more entry data packs (the Tools menu asks the page for the folders first)
	mux.HandleFunc("/api/entry-import", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Path     string `json:"path"`
			Date     string `json:"date"`
			Location string `json:"location"`
			Shooter  string `json:"shooter"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		dir, err := s.Store.ImportEntryPack(req.Path, store.EntryPackEdit{
			Date: req.Date, Location: req.Location, Shooter: req.Shooter,
		})
		if err != nil {
			var pe *store.EntryPackError
			if errors.As(err, &pe) {
				writeJSON(w, map[string]any{"ok": false, "error": pe.Message, "kind": pe.Kind, "field": pe.Field,
					"dir": pe.Dir, "date": pe.Date, "location": pe.Location, "shooter": pe.Shooter})
				return
			}
			writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "dir": dir})
	})

	// import one rifle data pack (rifles/<name>_<caliber>/rifle.json + photos/)
	mux.HandleFunc("/api/rifle-import", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		dir, err := s.Store.ImportRiflePack(req.Path)
		if err != nil {
			var pe *store.EntryPackError
			if errors.As(err, &pe) {
				writeJSON(w, map[string]any{"ok": false, "error": pe.Message, "kind": pe.Kind, "field": pe.Field, "dir": pe.Dir})
				return
			}
			writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "dir": dir})
	})

	// choosing a load file copies it into the entry's own folder (loads/<page>/<target>/) first, so
	// the version used is kept locally even if the source file changes afterwards
	mux.HandleFunc("/api/load/import/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		dir := strings.TrimPrefix(r.URL.Path, "/api/load/import/")
		var req struct {
			Path   string `json:"path"`
			Place  string `json:"place"`
			Target string `json:"target"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		doc, err := s.Store.Load(dir)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		pageLabel, targetLabel := req.Place, req.Target
		for _, p := range doc.Entry.Places {
			if p.ID == req.Place {
				if p.Label != "" {
					pageLabel = p.Label
				}
				for _, t := range p.Targets {
					if t.ID == req.Target {
						if t.Label != "" {
							targetLabel = t.Label
						}
						break
					}
				}
				break
			}
		}
		rel, err := s.Store.ImportLoadFile(dir, pageLabel, targetLabel, req.Path)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		abs := s.Store.Abs(dir, rel)
		info, err := loadfile.Read(abs)
		if err != nil {
			ext := strings.ToLower(filepath.Ext(req.Path))
			if ext == ".csrload" || ext == ".grtload" || ext == ".dat" || ext == ".slload" {
				_ = os.Remove(abs)
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			title := strings.TrimSuffix(filepath.Base(req.Path), filepath.Ext(req.Path))
			info = &loadfile.Info{Source: "other", Title: title}
		}
		info.Path = rel
		if info.Load != nil {
			info.Load.Path = rel
			info.Load.Source = "slload"
		}
		logging.Infof("load imported: %s -> %s/%s", filepath.Base(req.Path), dir, rel)
		writeJSON(w, info)
	})

	// save the selected target's Load card as a reusable .slload definition. The window's Save
	// panel calls the native method on App instead; this endpoint is the browser/devserver fallback
	// and writes a unique file into the logbook's own loads/ library.
	mux.HandleFunc("/api/load/export/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		dir := strings.TrimPrefix(r.URL.Path, "/api/load/export/")
		var req struct {
			Place  string `json:"place"`
			Target string `json:"target"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		doc, err := s.SLLoadForTarget(dir, req.Place, req.Target)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		loadDir := filepath.Join(s.Store.Root, "loads")
		if err := os.MkdirAll(loadDir, 0o755); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		path := uniqueSLLoadPath(loadDir, loadfile.SuggestName(*doc))
		if err := loadfile.WriteSLLoad(path, *doc); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		logging.Infof("load exported: %s -> %s (%s)", dir, path, doc.Title)
		writeJSON(w, map[string]any{"path": path, "name": filepath.Base(path), "document": doc})
	})

	mux.HandleFunc("/api/load/read", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		info, err := loadfile.Read(req.Path)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, info)
	})

	// resolve a target's stored load path (relative to the entry, or absolute) so the page can open
	// its file browser at the file
	mux.HandleFunc("/api/load/path/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		dir := strings.TrimPrefix(r.URL.Path, "/api/load/path/")
		rel := r.URL.Query().Get("path")
		if rel == "" {
			http.Error(w, "no load path", http.StatusBadRequest)
			return
		}
		abs := rel
		if !filepath.IsAbs(abs) {
			abs = s.Store.Abs(dir, rel)
			if _, err := os.Stat(abs); err != nil {
				// an older record may have stored the path relative to the logbook root
				alt := filepath.Join(s.Store.Root, filepath.FromSlash(rel))
				if _, err2 := os.Stat(alt); err2 == nil {
					abs = alt
				}
			}
		}
		if _, err := os.Stat(abs); err != nil {
			http.Error(w, "load file not found: "+abs, http.StatusNotFound)
			return
		}
		writeJSON(w, map[string]string{"path": abs})
	})

	// hand a load to ChamberSim, GRT or QuickLoad using the program set in Settings
	mux.HandleFunc("/api/open", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Path   string `json:"path"`
			Dir    string `json:"dir"`
			Source string `json:"source"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		target := req.Path
		if target != "" && !filepath.IsAbs(target) && req.Dir != "" {
			target = s.Store.Abs(req.Dir, target) // the load's local copy inside the entry
		}
		role := programRoleForLoad(req.Path, req.Source)
		note, err := s.openInProgram(role, target)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		logging.Infof("open in %s: %s", role, target)
		writeJSON(w, map[string]string{"opened": target, "note": note})
	})

	// the printable report of one entry
	mux.HandleFunc("/report/", s.handleReport)

	mux.HandleFunc("/api/export/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		dir := strings.TrimPrefix(r.URL.Path, "/api/export/")
		doc, err := s.Store.Load(dir)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		var req struct {
			Place  string `json:"place"`
			Target string `json:"target"`
			Card   bool   `json:"card"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		written, err := s.export(dir, doc, req.Place, req.Target, req.Card)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := s.Store.Save(dir, doc); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		logging.Infof("overlay exported: %s (%d files)", dir, len(written))
		writeJSON(w, map[string]any{"files": written, "document": doc, "derived": derive(doc)})
	})

	// rotate a target page's photograph 90° left and turn its stored points with it
	mux.HandleFunc("/api/place-rotate/", s.handlePlaceRotate)

	mux.HandleFunc("/media/", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/media/")
		parts := strings.SplitN(rest, "/", 2)
		if len(parts) != 2 {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, s.Store.Abs(parts[0], parts[1]))
	})

	return withLogging(mux)
}

// chronoExtraFor averages the per-shot flight values the chronograph overlay can show.
func chronoExtraFor(derived map[string]map[string]TargetView, placeID, targetID string) render.ChronoExtra {
	var out render.ChronoExtra
	view, ok := derived[placeID][targetID]
	if !ok {
		return out
	}
	avg := func(pick func(ShotView) *float64) *float64 {
		sum, n := 0.0, 0
		for _, s := range view.Speeds {
			if v := pick(s); v != nil {
				sum += *v
				n++
			}
		}
		if n == 0 {
			return nil
		}
		v := sum / float64(n)
		return &v
	}
	out.TimeToTargetS = avg(func(s ShotView) *float64 { return s.TimeToTargetS })
	out.SupersonicDistanceM = avg(func(s ShotView) *float64 { return s.SupersonicDistanceM })
	out.SupersonicTimeS = avg(func(s ShotView) *float64 { return s.SupersonicTimeS })
	out.SpinRpm = avg(func(s ShotView) *float64 { return s.SpinRpm })
	return out
}

// export renders one target (or every target of a page when target is empty) into
// output_artefacts/ and records the paths on the target.
func (s *Server) export(dir string, doc *model.Document, placeID, targetID string, card bool) ([]string, error) {
	var written []string
	derived := derive(doc)
	for pi := range doc.Entry.Places {
		place := &doc.Entry.Places[pi]
		if place.ID != placeID {
			continue
		}
		if place.IsSteel() {
			return nil, fmt.Errorf("steel target %q has no overlay to export", place.Label)
		}
		if place.PxPerMm <= 0 {
			return nil, fmt.Errorf("page %q has no scale yet", place.Label)
		}
		photoPath := s.Store.Abs(dir, place.Photo)
		fh, err := os.Open(photoPath)
		if err != nil {
			return nil, fmt.Errorf("photo %q: %w", place.Photo, err)
		}
		img, _, err := image.Decode(fh)
		fh.Close()
		if err != nil {
			return nil, fmt.Errorf("photo %q: %w", place.Photo, err)
		}
		for ti := range place.Targets {
			t := &place.Targets[ti]
			if targetID != "" && t.ID != targetID {
				continue
			}
			group, session := stats(doc, *place, *t)
			out := render.Target(img, *place, *t, doc.Entry, group, session, s.Config,
				render.Options{Card: card, Numbers: true, Footer: false,
					Chrono: chronoExtraFor(derived, place.ID, t.ID)})
			name := render.FileName(*place, *t, ti)
			rel := filepath.ToSlash(filepath.Join("output_artefacts", name))
			abs := s.Store.Abs(dir, rel)
			if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
				return written, err
			}
			f, err := os.Create(abs)
			if err != nil {
				return written, err
			}
			if err := png.Encode(f, out); err != nil {
				f.Close()
				return written, err
			}
			if err := f.Close(); err != nil {
				return written, err
			}
			// record it once
			found := false
			for _, o := range t.Outputs {
				if o == rel {
					found = true
				}
			}
			if !found {
				t.Outputs = append(t.Outputs, rel)
			}
			written = append(written, rel)
		}
	}
	if len(written) == 0 {
		return nil, fmt.Errorf("nothing to export")
	}
	return written, nil
}

// stats computes one target's geometry and session, as the page shows them.
func stats(doc *model.Document, place model.ShotPlace, t model.Target) (groupmath.Stats, groupmath.Session) {
	var pts []groupmath.Point
	var speeds []float64
	if !place.IsSteel() {
		for _, im := range t.Impacts {
			if im.Ignored {
				continue
			}
			pts = append(pts, groupmath.Point{X: im.Xmm, Y: im.Ymm})
		}
	}
	for _, im := range t.Impacts {
		if im.Ignored {
			continue
		}
		if im.Velocity != nil {
			speeds = append(speeds, *im.Velocity)
			continue
		}
		ds := datasetByID(doc, impactDatasetID(t, im))
		if ds == nil {
			continue
		}
		idx := 0
		if im.DatasetShot > 0 {
			idx = im.DatasetShot - 1
		} else if t.First > 0 {
			idx = t.First + im.N - 2
		} else {
			continue
		}
		if idx >= 0 && idx < len(ds.Shots) {
			speeds = append(speeds, ds.Shots[idx].Velocity)
		}
	}
	return groupmath.Compute(pts, place.DistanceM), groupmath.Velocities(speeds)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

// energyAndPower gives a shot's energy (joules) and power factor. A value the chronograph file
// itself carries wins; otherwise they are computed from the velocity and the bullet's mass in
// grains: E = ½·m·v² (mass gr -> kg, 1 gr = 6.479891e-5 kg) and PF = mass (gr) × velocity (fps) / 1000.
func energyAndPower(shot *model.ChronoShot, v *float64, massGr float64) (*float64, *float64) {
	const (
		grToKg = 6.479891e-5
		mpsFps = 1 / 0.3048
	)
	var energy, pf *float64
	if shot != nil {
		if shot.EnergyJ != nil {
			e := *shot.EnergyJ
			energy = &e
		}
		if shot.PowerFact != nil {
			p := *shot.PowerFact
			pf = &p
		}
	}
	if v != nil && massGr > 0 {
		if energy == nil {
			e := 0.5 * (massGr * grToKg) * (*v) * (*v)
			energy = &e
		}
		if pf == nil {
			p := massGr * (*v * mpsFps) / 1000
			pf = &p
		}
	}
	return energy, pf
}

func derive(doc *model.Document) map[string]map[string]TargetView {
	out := map[string]map[string]TargetView{}
	cond := conditionsFor(doc.Entry.Conditions)
	for _, place := range doc.Entry.Places {
		per := map[string]TargetView{}
		for _, t := range place.Targets {
			pts := make([]groupmath.Point, 0, len(t.Impacts))
			var speeds []float64
			shots := make([]ShotView, 0, len(t.Impacts))
			var massGr float64
			if t.Load != nil && t.Load.MassGr != nil {
				massGr = *t.Load.MassGr
			}
			if !place.IsSteel() {
				for _, im := range t.Impacts {
					if im.Ignored {
						continue
					}
					pts = append(pts, groupmath.Point{X: im.Xmm, Y: im.Ymm})
				}
			}
			for _, im := range t.Impacts {
				sv := ShotView{N: im.N}
				var linked *model.ChronoShot
				if im.Velocity != nil {
					v := *im.Velocity
					sv.Velocity = &v
					if !im.Ignored {
						speeds = append(speeds, v)
					}
				}
				if im.Time != nil {
					tstr := string(*im.Time)
					sv.Time = &tstr
				}
				if im.DatasetShot != -1 && (t.First > 0 || im.DatasetShot > 0) {
					if ds := datasetByID(doc, impactDatasetID(t, im)); ds != nil {
						idx := 0
						if im.DatasetShot > 0 {
							idx = im.DatasetShot - 1 // this hole's own shot, chosen in the mapping list
						} else {
							idx = t.First + im.N - 2
						}
						if idx >= 0 && idx < len(ds.Shots) {
							sh := ds.Shots[idx]
							linked = &sh
							v := sh.Velocity
							sv.Shot = sh.N
							sv.Velocity = &v
							if sh.Time != nil {
								tstr := string(*sh.Time)
								sv.Time = &tstr
							}
							if !im.Ignored {
								speeds = append(speeds, v)
							}
						}
					}
				}
				sv.EnergyJ, sv.PowerFactor = energyAndPower(linked, sv.Velocity, massGr)
				sv.TargetVelocity, sv.BCModel = targetVelocity(t, place.DistanceM, sv.Velocity, cond)
				if sv.Velocity != nil && t.Load != nil {
					if t.Load.TwistLengthMm != nil && *t.Load.TwistLengthMm > 0 {
						rpm := spinRPM(*sv.Velocity, *t.Load.TwistLengthMm)
						sv.SpinRpm = &rpm
					}
					bc, modelName := chosenBC(t.Load)
					if bc > 0 && modelName != "" {
						if dist, secs, ok := flightToMachOne(*sv.Velocity, bc, modelName, cond); ok {
							sv.SupersonicDistanceM = &dist
							sv.SupersonicTimeS = &secs
						}
						if place.DistanceM > 0 {
							_, secs := flightToDistance(*sv.Velocity, place.DistanceM, bc, modelName, cond)
							sv.TimeToTargetS = &secs
						}
					} else if place.DistanceM > 0 && *sv.Velocity > 0 {
						secs := place.DistanceM / *sv.Velocity
						sv.TimeToTargetS = &secs
					}
				}
				shots = append(shots, sv)
			}
			view := TargetView{Group: groupmath.Compute(pts, place.DistanceM), Session: groupmath.Velocities(speeds), Speeds: shots}
			per[t.ID] = view
		}
		out[place.ID] = per
	}
	return out
}

// impactDatasetID is the chronograph session a hole or steel reading belongs to: the impact's
// own dataset when it was mapped from a file, else the target's default session (paper range).
func impactDatasetID(t model.Target, im model.Impact) string {
	if im.Dataset != "" {
		return im.Dataset
	}
	return t.Dataset
}

func datasetByID(doc *model.Document, id string) *model.Dataset {
	if id == "" {
		return nil
	}
	for i := range doc.Entry.Datasets {
		if doc.Entry.Datasets[i].ID == id {
			return &doc.Entry.Datasets[i]
		}
	}
	return nil
}

// tempFile writes an uploaded file to a temporary path with its original extension, so the sniffer
// sees the real suffix.
func tempFile(r io.Reader, name string) (string, error) {
	f, err := osCreateTemp(filepath.Ext(name))
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := io.Copy(f, r); err != nil {
		return "", err
	}
	return f.Name(), nil
}

// datasetFiles is every file the session was read from, in a stable order.
func datasetFiles(d model.Dataset) []string {
	if len(d.Files) > 0 {
		return d.Files
	}
	if d.File != "" {
		return []string{d.File}
	}
	return nil
}

// containsString says whether the list already holds the value.
func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
