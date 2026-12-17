////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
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

// hasPropellantJSON says whether dir holds at least one *.json propellant file.
func hasPropellantJSON(dir string) bool {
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

// propellantsDir locates ChamberSim's data/propellants folder. The configured ChamberSim command
// (apps.chambersim) points at the app or binary; walking up its ancestors finds data/propellants
// in the project layout. A folder beside the logbook (../data/propellants) is the fallback.
func (s *Server) propellantsDir() string {
	var starts []string
	if s.Config != nil {
		for _, tok := range splitCommand(s.Config.Apps.ChamberSim) {
			if tok == "" || strings.HasPrefix(tok, "-") {
				continue
			}
			switch tok {
			case "open", "start", "rundll32", "explorer", "xdg-open":
				continue
			}
			if strings.Contains(tok, "{load}") {
				continue
			}
			p := expandPath(tok, s.Store.Root)
			if _, err := os.Stat(p); err == nil {
				starts = append(starts, p)
			}
		}
	}
	starts = append(starts, filepath.Join(s.Store.Root, "..", "data", "propellants"))
	for _, start := range starts {
		dir := start
		if info, err := os.Stat(dir); err == nil && !info.IsDir() {
			dir = filepath.Dir(dir)
		}
		if hasPropellantJSON(dir) {
			return dir
		}
		for i := 0; i < 8; i++ {
			for _, sub := range []string{
				filepath.Join(dir, "data", "propellants"),
				filepath.Join(dir, "propellants"),
				filepath.Join(dir, "Contents", "Resources", "data", "propellants"),
				filepath.Join(dir, "resources", "data", "propellants"),
			} {
				if hasPropellantJSON(sub) {
					return sub
				}
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return ""
}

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

// LoadEntry is one load file the picker offers.
type LoadEntry struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Source string `json:"source"` // chambersim | grt
}

// listLoads walks the configured roots for load files, up to loads.maxDepth.
func (s *Server) listLoads() []LoadEntry {
	out := []LoadEntry{}
	cfg := s.Config
	exts := cfg.Loads.Extensions
	if len(exts) == 0 {
		exts = []string{".csrload", ".grtload"}
	}
	maxDepth := cfg.Loads.MaxDepth
	if maxDepth <= 0 {
		maxDepth = 4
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
					if strings.HasSuffix(low, ".grtload") {
						src = "grt"
					}
					out = append(out, LoadEntry{Path: full, Name: name, Source: src})
					break
				}
			}
		}
	}
	for _, root := range cfg.Loads.Roots {
		dir := expandPath(root, s.Store.Root)
		walk(dir, 0)
	}
	return out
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
	roots := []string{}
	for _, r := range s.Config.Loads.Roots {
		roots = append(roots, expandPath(r, s.Store.Root))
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
	exts := s.Config.Loads.Extensions
	if len(exts) == 0 {
		exts = []string{".csrload", ".grtload"}
	}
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
				if strings.HasSuffix(low, ".grtload") {
					src = "grt"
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
