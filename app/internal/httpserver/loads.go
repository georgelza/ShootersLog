////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.21.0
//   File                  :   loads.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   The load picker, the command that opens a load in ChamberSim, and the paths the platform's panels return.
//
//   Functions/Types:
//       type LoadEntry struct
//       func (Server) listLoads()
//       func expandPath()
//       func runCommand()
//       func startCommand()
//       func splitCommand()
//       type Browse struct
//       func (Server) browse()
//       func argvFor()
//       func argvForAgain()
//       func absolutePath()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"logbook/internal/model"
)

// PropellantLibrary is the ChamberSim propellant records found on disk (data/propellants/*.json),
// read directly — the ChamberSim app does not need to be running. Source is the directory found.
type PropellantLibrary struct {
	Source      string             `json:"source"`
	Propellants []model.PowderData `json:"propellants"`
}

// BulletRecord is one bullet record from ChamberSim's data/projectiles library. The JSON keys are
// the library's own: gdia/glen in millimetres, gmass in grains, g1bc/g7bc ballistic coefficients.
type BulletRecord struct {
	MName        string   `json:"mname"`
	PName        string   `json:"pname"`
	Caliber      string   `json:"caliber,omitempty"`
	DiameterMm   *float64 `json:"gdia,omitempty"`
	LengthMm     *float64 `json:"glen,omitempty"`
	MassGr       *float64 `json:"gmass,omitempty"`
	G1BC         *float64 `json:"g1bc,omitempty"`
	G7BC         *float64 `json:"g7bc,omitempty"`
	TailType     *float64 `json:"gtailtype,omitempty"`
	TailLengthMm *float64 `json:"gtailh,omitempty"`
	TailDiaAMm   *float64 `json:"gtaildiaA,omitempty"`
	TailDiaBMm   *float64 `json:"gtaildiaB,omitempty"`
	Material     string   `json:"gmaterial,omitempty"`
	PressureBar  *float64 `json:"gpressure,omitempty"`
	Descr        string   `json:"descr,omitempty"`
	Source       string   `json:"source,omitempty"`
}

// BulletLibrary is the ChamberSim projectile records found on disk (data/projectiles/*.json),
// read directly — the ChamberSim app does not need to be running. Source is the directory found.
type BulletLibrary struct {
	Source      string         `json:"source"`
	Projectiles []BulletRecord `json:"projectiles"`
}

// CaliberRecord is the part of a ChamberSim caliber record (data/calibers/*.json) the page needs
// to relate a cartridge to its bullet diameter: bore c_F and groove c_Z in millimetres, plus the
// CIP bullet diameter G1 for records (mostly Wikipedia-sourced wildcats like 6 mm Creedmoor) that
// carry no c_Z.
type CaliberRecord struct {
	CIPName       string   `json:"cipname"`
	AltName       string   `json:"altname,omitempty"`
	BoreMm        *float64 `json:"c_F,omitempty"`
	GrooveMm      *float64 `json:"c_Z,omitempty"`
	BulletDiaG1Mm *float64 `json:"G1,omitempty"`
}

// CaliberLibrary is the ChamberSim caliber records found on disk (data/calibers/*.json).
type CaliberLibrary struct {
	Source   string          `json:"source"`
	Calibers []CaliberRecord `json:"calibers"`
}

// hasJSONFiles says whether dir holds at least one *.json record file.
func hasJSONFiles(dir string) bool {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range ents {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".json") {
			return true
		}
	}
	return false
}

// chamberSimDataDir locates one of ChamberSim's data folders (propellants, projectiles, calibers).
// An explicit dataSources.chambersim folder is searched first (it may be the data/ root or one
// library folder); otherwise the ChamberSim base (Home, else the binary's folder) is crawled for a
// folder named after the library holding JSON or XML files. Ancestors are searched too so a build
// folder finds the repository's data/. A folder beside the logbook (../data/<name>) is the fallback.
func (s *Server) chamberSimDataDir(name string) string {
	if s.Config == nil {
		return ""
	}
	root := s.Store.Root
	if explicit := strings.TrimSpace(s.Config.DataSources.ChamberSim); explicit != "" {
		p := expandPath(explicit, root)
		if d := s.dataDir(p, name); d != "" {
			return d
		}
		return ""
	}
	if base := s.programDataBase(s.Config.Apps.ChamberSim); base != "" {
		if d := s.dataDir(base, name); d != "" {
			return d
		}
	}
	for _, n := range dataDirNames(name) {
		d := filepath.Join(root, "..", "data", n)
		if dataAccept(name)(d) {
			return d
		}
	}
	return ""
}

// propellantsDir locates ChamberSim's data/propellants folder.
func (s *Server) propellantsDir() string { return s.chamberSimDataDir("propellants") }

// projectilesDir locates ChamberSim's data/projectiles folder.
func (s *Server) projectilesDir() string { return s.chamberSimDataDir("projectiles") }

// calibersDir locates ChamberSim's data/calibers folder.
func (s *Server) calibersDir() string { return s.chamberSimDataDir("calibers") }

// loadPropellantLibrary reads every propellant record from the library folder.
func loadPropellantLibrary(dir string) []model.PowderData {
	out := []model.PowderData{}
	if dir == "" {
		return out
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range ents {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var arr []model.PowderData
		if err := json.Unmarshal(b, &arr); err != nil {
			var wrapped struct {
				Propellants []model.PowderData `json:"propellants"`
			}
			if json.Unmarshal(b, &wrapped) == nil {
				arr = wrapped.Propellants
			}
		}
		for i := range arr {
			if arr[i].Source == "" {
				arr[i].Source = "ChamberSim library"
			}
			out = append(out, arr[i])
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a := strings.ToLower(out[i].MName + " " + out[i].PName)
		b := strings.ToLower(out[j].MName + " " + out[j].PName)
		return a < b
	})
	return out
}

// loadBulletLibrary reads every projectile record from the library folder.
func loadBulletLibrary(dir string) []BulletRecord {
	out := []BulletRecord{}
	if dir == "" {
		return out
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range ents {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var arr []BulletRecord
		if err := json.Unmarshal(b, &arr); err != nil {
			var wrapped struct {
				Projectiles []BulletRecord `json:"projectiles"`
			}
			if json.Unmarshal(b, &wrapped) == nil {
				arr = wrapped.Projectiles
			}
		}
		for i := range arr {
			if arr[i].Source == "" {
				arr[i].Source = "ChamberSim library"
			}
			out = append(out, arr[i])
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a := strings.ToLower(out[i].MName + " " + out[i].PName)
		b := strings.ToLower(out[j].MName + " " + out[j].PName)
		return a < b
	})
	return out
}

// loadCaliberLibrary reads every caliber record from the library folder.
func loadCaliberLibrary(dir string) []CaliberRecord {
	out := []CaliberRecord{}
	if dir == "" {
		return out
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range ents {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var one CaliberRecord
		if err := json.Unmarshal(b, &one); err == nil && (one.CIPName != "" || one.AltName != "") {
			out = append(out, one)
			continue
		}
		var arr []CaliberRecord
		if json.Unmarshal(b, &arr) == nil {
			out = append(out, arr...)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].CIPName) < strings.ToLower(out[j].CIPName)
	})
	return out
}

// LoadEntry is one load file the picker offers.
type LoadEntry struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Source string `json:"source"` // chambersim | grt | quickload | slload
}

func (s *Server) loadExtensions() []string {
	exts := []string{}
	seen := map[string]bool{}
	add := func(e string) {
		e = strings.TrimSpace(e)
		if e == "" {
			return
		}
		if !strings.HasPrefix(e, ".") {
			e = "." + e
		}
		if !seen[strings.ToLower(e)] {
			seen[strings.ToLower(e)] = true
			exts = append(exts, e)
		}
	}
	if s.Config != nil {
		for _, e := range s.Config.Loads.Extensions {
			add(e)
		}
	}
	if len(exts) == 0 {
		add(".csrload")
		add(".grtload")
	}
	// QuickLOAD's .dat load files and ShootersLog's own .slload definitions are always loadable
	add(".dat")
	add(".slload")
	return exts
}

// listLoads walks the configured roots (plus the logbook's own loads/ library when present) for
// load files, up to loads.maxDepth.
func (s *Server) listLoads() []LoadEntry {
	out := []LoadEntry{}
	cfg := s.Config
	exts := s.loadExtensions()
	maxDepth := 4
	if cfg != nil && cfg.Loads.MaxDepth > 0 {
		maxDepth = cfg.Loads.MaxDepth
	}
	seen := map[string]bool{}
	abs := func(p string) string {
		if a, err := filepath.Abs(p); err == nil {
			return a
		}
		return p
	}
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		if depth > maxDepth || len(out) >= 500 {
			return
		}
		ents, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range ents {
			name := e.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			full := filepath.Join(dir, name)
			key := abs(full)
			if e.IsDir() {
				walk(full, depth+1)
				continue
			}
			low := strings.ToLower(name)
			for _, ext := range exts {
				if strings.HasSuffix(low, strings.ToLower(ext)) {
					if seen[key] {
						break
					}
					seen[key] = true
					src := "chambersim"
					switch {
					case strings.HasSuffix(low, ".grtload"):
						src = "grt"
					case strings.HasSuffix(low, ".dat"):
						src = "quickload"
					case strings.HasSuffix(low, ".slload"):
						src = "slload"
					}
					out = append(out, LoadEntry{Path: full, Name: name, Source: src})
					break
				}
			}
		}
	}
	for _, root := range s.loadRoots() {
		walk(root, 0)
	}
	return out
}

// loadRoots returns the configured load folders plus the logbook's own loads/ library when it
// exists, so .slload definitions saved into it are immediately visible to the picker.
func (s *Server) loadRoots() []string {
	if s.Config == nil {
		return nil
	}
	roots := []string{}
	seen := map[string]bool{}
	add := func(dir string) {
		dir = filepath.Clean(dir)
		if dir == "" || seen[dir] {
			return
		}
		seen[dir] = true
		roots = append(roots, dir)
	}
	if s.Store != nil {
		local := filepath.Join(s.Store.Root, "loads")
		if info, err := os.Stat(local); err == nil && info.IsDir() {
			add(local)
		}
	}
	for _, r := range s.Config.Loads.Roots {
		if strings.TrimSpace(r) == "" {
			continue
		}
		root := s.Store.Root
		add(expandPath(r, root))
	}
	return roots
}

// expandPath turns ~ and a relative path (relative to the logbook root) into an absolute one.
func expandPath(p, root string) string {
	if strings.HasPrefix(p, "~") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(p, "~"), string(os.PathSeparator)))
		}
	}
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(root, p)
}

// runCommand launches the configured program with the load's path.
//
// `open -a App file` asks the program to open the document — ChamberSim Reloaded handles the
// document-open event as well as a path on its command line — so a copy that is already running
// comes to the front with the load instead of a second copy starting. If macOS refuses the request,
// the command-line form (`open -n -a App --args file`) is tried. A command with `{load}` in it is
// used as written.
func runCommand(command, loadPath, base string) (string, error) {
	parts, note := argvFor(command, loadPath, base)
	if len(parts) == 0 {
		return "", os.ErrInvalid
	}
	note, err := startCommand(parts, note)
	if err == nil {
		return note, nil
	}
	if again := argvForAgain(parts, loadPath, base); again != nil {
		if note2, err2 := startCommand(again, "ChamberSim launched with "+filepath.Base(loadPath)); err2 == nil {
			return note2, nil
		}
	}
	return "", err
}

// startCommand starts a command, waits up to 600 ms for it, and returns the note on success.
func startCommand(parts []string, note string) (string, error) {
	cmd := exec.Command(parts[0], parts[1:]...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return "", err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			return "", fmt.Errorf("%v: %s", err, strings.TrimSpace(stderr.String()))
		}
		return note, nil
	case <-time.After(600 * time.Millisecond):
		return note, nil // still running: it launched
	}
}

// splitCommand splits on spaces, honouring single and double quotes.
func splitCommand(s string) []string {
	var out []string
	var cur strings.Builder
	quote := rune(0)
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
		case r == ' ' || r == '\t':
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// Browse is one directory in the load picker.
type Browse struct {
	Path   string      `json:"path"`
	Parent string      `json:"parent,omitempty"`
	Dirs   []string    `json:"dirs"`
	Files  []LoadEntry `json:"files"`
	Roots  []string    `json:"roots"`
}

// browse lists a directory, starting at the first configured root when none is given. Only the
// configured extensions are offered, and the user can walk up and down from there.
func (s *Server) browse(path string) Browse {
	roots := s.loadRoots()
	if roots == nil {
		roots = []string{}
	}
	if path == "" {
		for _, r := range roots {
			if st, err := os.Stat(r); err == nil && st.IsDir() {
				path = r
				break
			}
		}
	}
	out := Browse{Path: path, Roots: roots, Dirs: []string{}, Files: []LoadEntry{}}
	if path == "" {
		return out
	}
	if parent := filepath.Dir(path); parent != path {
		out.Parent = parent
	}
	ents, err := os.ReadDir(path)
	if err != nil {
		return out
	}
	exts := s.loadExtensions()
	for _, e := range ents {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if e.IsDir() {
			out.Dirs = append(out.Dirs, name)
			continue
		}
		low := strings.ToLower(name)
		for _, ext := range exts {
			if strings.HasSuffix(low, strings.ToLower(ext)) {
				src := "chambersim"
				switch {
				case strings.HasSuffix(low, ".grtload"):
					src = "grt"
				case strings.HasSuffix(low, ".dat"):
					src = "quickload"
				case strings.HasSuffix(low, ".slload"):
					src = "slload"
				}
				out.Files = append(out.Files, LoadEntry{Path: filepath.Join(path, name), Name: name, Source: src})
				break
			}
		}
	}
	return out
}

// argvFor builds the command line, and the note that goes with it.
func argvFor(command, loadPath, base string) ([]string, string) {
	parts := splitCommand(command)
	if len(parts) == 0 {
		return nil, ""
	}
	hasPlaceholder := false
	for i := range parts {
		if strings.Contains(parts[i], "{load}") {
			parts[i] = strings.ReplaceAll(parts[i], "{load}", loadPath)
			hasPlaceholder = true
		}
	}
	if hasPlaceholder {
		return parts, ""
	}
	if parts[0] == "open" {
		// `open -a App file` asks the program to open the document: if it is already running it comes
		// to the front with the load, and a second copy is not started. ChamberSim Reloaded handles
		// that event (QFileOpenEvent) as well as a load on its command line. If the call is refused,
		// runCommand tries the command-line form.
		if loadPath == "" {
			return parts, "ChamberSim launched"
		}
		app := ""
		for _, p := range parts[1:] {
			if strings.HasSuffix(p, ".app") {
				app = p
			}
		}
		if app == "" {
			app = parts[len(parts)-1]
		}
		// `open -a` takes an application name or an absolute path; `../build/...app` is neither
		return []string{"open", "-a", absolutePath(app, base), loadPath}, "ChamberSim opened " + filepath.Base(loadPath)
	}
	return append(parts, loadPath), ""
}

// argvForAgain is the second attempt after an `open` was refused: a new instance with the load on
// its command line, which any program that reads argv understands.
func argvForAgain(parts []string, loadPath, base string) []string {
	if len(parts) == 0 || parts[0] != "open" || loadPath == "" {
		return nil
	}
	for _, p := range parts {
		if p == "--args" {
			return nil // already the command-line form
		}
	}
	app := ""
	for _, p := range parts[1:] {
		if strings.HasSuffix(p, ".app") {
			app = p
		}
	}
	if app == "" {
		if len(parts) < 2 {
			return nil
		}
		app = parts[1]
	}
	return []string{"open", "-n", "-a", absolutePath(app, base), "--args", loadPath}
}

// absolutePath resolves a relative path against the logbook root — not the working directory, which
// for a window opened by the Finder is "/". A bare application name is left alone: `open -a` looks
// that up itself.
func absolutePath(p, base string) string {
	if p == "" || filepath.IsAbs(p) || !strings.ContainsRune(p, os.PathSeparator) {
		return p
	}
	if base == "" {
		if abs, err := filepath.Abs(p); err == nil {
			return abs
		}
		return p
	}
	return filepath.Join(base, p)
}
