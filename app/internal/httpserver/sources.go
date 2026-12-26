////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.22.7.1
//   File                  :   sources.go
//   Created               :   20 Dec 2026
//   Revised               :   22 Dec 2026 @ 16:40
//
//   Where the load-data libraries (projectiles, calibers, propellants) come from: the active source
//   chosen in Settings, read from ChamberSim's JSON folders, GRT's projectiles/calibers XML
//   folders or GRT's SQLite database, or GMP's Database/user XML files (including inside a macOS
//   .app bundle). When no source is readable the library is empty and the page keeps the manual
//   entry boxes.
//
//   Functions/Types:
//       type grtVar struct
//       func (Server) projectileLibrary()
//       func (Server) caliberLibrary()
//       func (Server) propellantLibrary()
//       func (Server) activeSource()
//       func (Server) grtIsRunning()
//       func (Server) grtSQLiteCandidates()
//       func loadGRTProjectilesXML()
//       func loadGRTCaliberXML()
//       func loadPropellantsDir()
//       func findNamedDir()
//       func findGRTDBFiles()
//       func loadGRTDBProjectiles()
//       func loadGRTDBPropellants()
//       func loadGRTDBCalibers()
//       func (Server) gmpProgramBase()
//       func gmpBundleMacOSDir()
//       func gmpPathDirs()
//       func (Server) gmpUserRoots()
//       func (Server) gmpSourcesFor()
//       func loadGMPRecords()
//       func (Server) loadGMPProjectiles()
//       func (Server) loadGMPCalibers()
//       func (Server) loadGMPPropellants()
//       func isPlainSQLite()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"

	"logbook/internal/config"
	"logbook/internal/model"
)

// grtVar is one <var name="..." value="..."/> row in a GRT XML export.
type grtVar struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

type grtProjectileFile struct {
	Vars []grtVar `xml:"var"`
}

type grtProjectileXML struct {
	Files []grtProjectileFile `xml:"projectilefile"`
}

type grtCaliberFile struct {
	Vars []grtVar `xml:"var"`
}

type grtCaliberXML struct {
	Files []grtCaliberFile `xml:"caliberfile"`
}

type grtPropellantFile struct {
	Vars []grtVar `xml:"var"`
}

type grtPropellantXML struct {
	Files []grtPropellantFile `xml:"propellantfile"`
}

func (s *Server) activeSource(which string) string {
	if s.Config == nil {
		return "auto"
	}
	var v string
	switch which {
	case "projectiles":
		v = s.Config.DataSources.Projectiles
	case "calibers":
		v = s.Config.DataSources.Calibers
	case "propellants":
		v = s.Config.DataSources.Propellants
	}
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "chambersim":
		return "chambersim"
	case "grt":
		return "grt"
	case "gmp":
		return "gmp"
	case "none", "manual":
		return "none"
	default:
		return "auto"
	}
}

// projectileLibrary returns the active projectile source. "auto" takes ChamberSim when readable,
// otherwise GRT; "none" leaves the fields manual.
func (s *Server) projectileLibrary() BulletLibrary {
	lib := BulletLibrary{Projectiles: []BulletRecord{}}
	if s.Config == nil {
		return lib
	}
	choice := s.activeSource("projectiles")
	if choice == "none" {
		return lib
	}
	if choice == "auto" || choice == "chambersim" {
		dir := s.projectilesDir()
		recs := loadProjectilesDir(dir, false)
		if len(recs) > 0 {
			return BulletLibrary{Source: dir, Projectiles: recs}
		}
		if choice == "chambersim" {
			return lib
		}
	}
	if choice == "auto" || choice == "grt" {
		recs, source := s.loadGRTProjectiles()
		if len(recs) > 0 {
			return BulletLibrary{Source: source, Projectiles: recs}
		}
	}
	if choice == "auto" || choice == "gmp" {
		recs, source := s.loadGMPProjectiles()
		if len(recs) > 0 {
			return BulletLibrary{Source: source, Projectiles: recs}
		}
	}
	return lib
}

// caliberLibrary returns the active caliber source.
func (s *Server) caliberLibrary() CaliberLibrary {
	lib := CaliberLibrary{Calibers: []CaliberRecord{}}
	if s.Config == nil {
		return lib
	}
	choice := s.activeSource("calibers")
	if choice == "none" {
		return lib
	}
	if choice == "auto" || choice == "chambersim" {
		dir := s.calibersDir()
		recs := loadCalibersDir(dir, false)
		if len(recs) > 0 {
			return CaliberLibrary{Source: dir, Calibers: recs}
		}
		if choice == "chambersim" {
			return lib
		}
	}
	if choice == "auto" || choice == "grt" {
		recs, source := s.loadGRTCalibers()
		if len(recs) > 0 {
			return CaliberLibrary{Source: source, Calibers: recs}
		}
	}
	if choice == "auto" || choice == "gmp" {
		recs, source := s.loadGMPCalibers()
		if len(recs) > 0 {
			return CaliberLibrary{Source: source, Calibers: recs}
		}
	}
	return lib
}

// propellantLibrary returns the active propellant source.
func (s *Server) propellantLibrary() PropellantLibrary {
	lib := PropellantLibrary{Propellants: []model.PowderData{}}
	if s.Config == nil {
		return lib
	}
	choice := s.activeSource("propellants")
	if choice == "none" {
		return lib
	}
	if choice == "auto" || choice == "chambersim" {
		dir := s.propellantsDir()
		recs := loadPropellantsDir(dir, false)
		if len(recs) > 0 {
			return PropellantLibrary{Source: dir, Propellants: recs}
		}
		if choice == "chambersim" {
			return lib
		}
	}
	if choice == "auto" || choice == "grt" {
		recs, source := s.loadGRTPropellants()
		if len(recs) > 0 {
			return PropellantLibrary{Source: source, Propellants: recs}
		}
	}
	if choice == "auto" || choice == "gmp" {
		recs, source := s.loadGMPPropellants()
		if len(recs) > 0 {
			return PropellantLibrary{Source: source, Propellants: recs}
		}
	}
	return lib
}

// programDataBase is the base folder for data discovery: the program's Home when set, else the
// folder holding its binary. Home is kept separate from Binary on purpose: the app/script may live
// outside the folder that holds the data files.
func (s *Server) programDataBase(p config.Program) string {
	if s.Config == nil {
		return ""
	}
	root := ""
	if s.Store != nil {
		root = s.Store.Root
	}
	if home := strings.TrimSpace(p.Home); home != "" {
		h := expandPath(home, root)
		if info, err := os.Stat(h); err == nil && !info.IsDir() {
			return filepath.Dir(h)
		}
		return h
	}
	if bin := strings.TrimSpace(p.Binary); bin != "" {
		b := expandPath(bin, root)
		if info, err := os.Stat(b); err == nil && !info.IsDir() {
			return filepath.Dir(b)
		}
		if filepath.IsAbs(b) || strings.ContainsAny(bin, `/\`) {
			return filepath.Dir(b)
		}
	}
	return ""
}

// grtHomeDir is the base folder used for GRT discovery (Home, else the binary's folder).
func (s *Server) grtHomeDir() string {
	if s.Config == nil {
		return ""
	}
	return s.programDataBase(s.Config.Apps.GRT)
}

func dataDirNames(kind string) []string {
	switch kind {
	case "projectiles":
		return []string{"projectiles", "bullets"}
	case "calibers":
		return []string{"calibers", "calibres"}
	case "propellants":
		return []string{"propellants", "powders"}
	}
	return []string{kind}
}

func hasSuffixFiles(dir string, suffixes ...string) bool {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		low := strings.ToLower(e.Name())
		for _, sfx := range suffixes {
			if strings.HasSuffix(low, sfx) {
				return true
			}
		}
	}
	return false
}

func hasProjectileFiles(dir string) bool { return hasJSONFiles(dir) || hasSuffixFiles(dir, ".xml") }
func hasCaliberFiles(dir string) bool {
	return hasJSONFiles(dir) || hasSuffixFiles(dir, ".caliber", ".xml")
}
func hasPropellantFiles(dir string) bool { return hasJSONFiles(dir) || hasSuffixFiles(dir, ".xml") }

func dataAccept(kind string) func(string) bool {
	switch kind {
	case "projectiles":
		return hasProjectileFiles
	case "calibers":
		return hasCaliberFiles
	default:
		return hasPropellantFiles
	}
}

func nameInFold(name string, names []string) bool {
	for _, n := range names {
		if strings.EqualFold(name, n) {
			return true
		}
	}
	return false
}

func skipCrawlDir(name string) bool {
	low := strings.ToLower(name)
	if strings.HasSuffix(low, ".app") {
		return true
	}
	switch low {
	case "node_modules", "vendor", ".git", "__pycache__", "deps":
		return true
	}
	return false
}

// findNamedDir looks for a data folder (projectiles, calibers, propellants and their synonyms)
// starting at base: base itself, base/<name>, descendants up to five levels, then base's ancestors
// (data/<name>, <name>, Contents/Resources/data/<name>) so a repo's build/debug app still finds the
// project's data/ folder. The folder must hold files accepted for that library (JSON or XML).
func findNamedDir(base string, names []string, accept func(string) bool) string {
	base = strings.TrimSpace(base)
	if base == "" {
		return ""
	}
	if info, err := os.Stat(base); err == nil && !info.IsDir() {
		base = filepath.Dir(base)
	}
	if nameInFold(filepath.Base(base), names) && accept(base) {
		return base
	}
	for _, n := range names {
		d := filepath.Join(base, n)
		if accept(d) {
			return d
		}
	}
	type item struct {
		dir   string
		depth int
	}
	queue := []item{{base, 0}}
	visited := 0
	for len(queue) > 0 && visited < 4000 {
		cur := queue[0]
		queue = queue[1:]
		visited++
		ents, err := os.ReadDir(cur.dir)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			if strings.HasPrefix(name, ".") || skipCrawlDir(name) {
				continue
			}
			child := filepath.Join(cur.dir, name)
			if nameInFold(name, names) && accept(child) {
				return child
			}
			if cur.depth < 5 {
				queue = append(queue, item{child, cur.depth + 1})
			}
		}
	}
	dir := base
	for i := 0; i < 7; i++ {
		for _, n := range names {
			for _, rel := range []string{
				filepath.Join("data", n),
				n,
				filepath.Join("Contents", "Resources", "data", n),
				filepath.Join("resources", "data", n),
			} {
				d := filepath.Join(dir, rel)
				if accept(d) {
					return d
				}
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

// dataDir finds one library folder under base (or the configured explicit folder).
func (s *Server) dataDir(base, kind string) string {
	return findNamedDir(base, dataDirNames(kind), dataAccept(kind))
}

// grtProjectilesXMLDir is the configured GRT projectiles folder, or a projectiles/bullets folder
// found by crawling the GRT base.
func (s *Server) grtProjectilesXMLDir() string {
	if s.Config == nil {
		return ""
	}
	if p := strings.TrimSpace(s.Config.DataSources.GRTProjectiles); p != "" {
		dir := expandPath(p, s.Store.Root)
		if found := s.dataDir(dir, "projectiles"); found != "" {
			return found
		}
		return dir
	}
	return s.dataDir(s.grtHomeDir(), "projectiles")
}

// grtCalibersXMLDir is a calibers/calibres folder found under the GRT base.
func (s *Server) grtCalibersXMLDir() string {
	return s.dataDir(s.grtHomeDir(), "calibers")
}

// grtPropellantsDir is a propellants/powders folder found under the GRT base (fallback when no
// GRT SQLite database is readable).
func (s *Server) grtPropellantsDir() string {
	return s.dataDir(s.grtHomeDir(), "propellants")
}

// grtProcessName is the process name to look for when deciding whether GRT is running.
func (s *Server) grtProcessName() string {
	name := "GordonsReloadingTool"
	if s.Config != nil {
		if b := strings.TrimSpace(s.Config.Apps.GRT.Binary); b != "" {
			base := strings.TrimSuffix(filepath.Base(b), filepath.Ext(b))
			low := strings.ToLower(base)
			// a short script name such as "grt.sh" would match too many processes; keep the
			// standard GRT name unless the configured programme is clearly GRT-specific
			if strings.Contains(low, "gordon") || (strings.Contains(low, "grt") && len(low) >= 5) {
				name = base
			}
		}
	}
	return name
}

// grtIsRunning says whether a GRT process is present. A test hook can override the OS probe.
func (s *Server) grtIsRunning() bool {
	if s.grtRunning != nil {
		return s.grtRunning()
	}
	name := s.grtProcessName()
	low := strings.ToLower(name)
	switch runtime.GOOS {
	case "windows":
		out, err := exec.Command("tasklist", "/FI", "IMAGENAME eq "+name+".exe", "/NH").Output()
		if err != nil {
			return false
		}
		return strings.Contains(strings.ToLower(string(out)), low+".exe")
	case "linux":
		ents, err := os.ReadDir("/proc")
		if err != nil {
			return false
		}
		for _, e := range ents {
			if !e.IsDir() {
				continue
			}
			if _, err := strconv.Atoi(e.Name()); err != nil {
				continue
			}
			if b, err := os.ReadFile(filepath.Join("/proc", e.Name(), "comm")); err == nil {
				comm := strings.ToLower(strings.TrimSpace(string(b)))
				if comm == low || strings.HasPrefix(comm, "gordonsreload") {
					return true
				}
			}
			if b, err := os.ReadFile(filepath.Join("/proc", e.Name(), "cmdline")); err == nil {
				args := strings.ToLower(strings.ReplaceAll(string(b), "\x00", " "))
				if strings.Contains(args, low) {
					return true
				}
			}
		}
		return false
	default:
		// macOS and the BSDs: pgrep matches the full command line, which carries the binary name
		// even when the process comm is truncated to 16 characters.
		out, err := exec.Command("pgrep", "-fi", name).Output()
		return err == nil && strings.TrimSpace(string(out)) != ""
	}
}

// findGRTDBFiles crawls base (bounded) for GRT SQLite databases and returns the live databases
// and the decrypted/plain copies separately, each ordered shallowest first.
func findGRTDBFiles(base string) (live, plain []string) {
	base = strings.TrimSpace(base)
	if base == "" {
		return nil, nil
	}
	if info, err := os.Stat(base); err == nil && !info.IsDir() {
		base = filepath.Dir(base)
	}
	type found struct {
		depth int
		path  string
	}
	type item struct {
		dir   string
		depth int
	}
	var liveFound, plainFound []found
	queue := []item{{base, 0}}
	visited := 0
	for len(queue) > 0 && visited < 4000 {
		cur := queue[0]
		queue = queue[1:]
		visited++
		ents, err := os.ReadDir(cur.dir)
		if err != nil {
			continue
		}
		for _, e := range ents {
			name := e.Name()
			if e.IsDir() {
				if strings.HasPrefix(name, ".") || skipCrawlDir(name) || cur.depth >= 5 {
					continue
				}
				queue = append(queue, item{filepath.Join(cur.dir, name), cur.depth + 1})
				continue
			}
			low := strings.ToLower(name)
			if !(strings.HasSuffix(low, ".db") || strings.HasSuffix(low, ".sqlite") || strings.HasSuffix(low, ".sqlite3")) {
				continue
			}
			if !strings.Contains(low, "gordon") && !strings.Contains(low, "grt") {
				continue
			}
			p := filepath.Join(cur.dir, name)
			f := found{cur.depth, p}
			if strings.Contains(low, "plain") {
				plainFound = append(plainFound, f)
			} else {
				liveFound = append(liveFound, f)
			}
		}
	}
	paths := func(fs []found) []string {
		sort.Slice(fs, func(i, j int) bool {
			if fs[i].depth != fs[j].depth {
				return fs[i].depth < fs[j].depth
			}
			return fs[i].path < fs[j].path
		})
		out := make([]string, len(fs))
		for i, f := range fs {
			out[i] = f.path
		}
		return out
	}
	return paths(liveFound), paths(plainFound)
}

// grtSQLiteCandidates lists the database files to try in order: an explicit configured file, then
// (when GRT is running) its live database(s) followed by the decrypted copy(ies), otherwise just
// the decrypted copies. GRT's layout has changed over versions, so databases are crawled under
// the base folder as well as looked for at its root. Files that are not plain SQLite are skipped
// before opening.
func (s *Server) grtSQLiteCandidates() []string {
	if s.Config == nil {
		return nil
	}
	if p := strings.TrimSpace(s.Config.DataSources.GRTSQLite); p != "" {
		abs := expandPath(p, s.Store.Root)
		if info, err := os.Stat(abs); err == nil && info.IsDir() {
			live, plain := findGRTDBFiles(abs)
			out := append(live, plain...)
			if len(out) > 0 {
				return out
			}
		}
		return []string{abs}
	}
	home := s.grtHomeDir()
	if home == "" {
		return nil
	}
	live, plain := findGRTDBFiles(home)
	var out []string
	if s.grtIsRunning() {
		out = append(out, live...)
	}
	out = append(out, plain...)
	return out
}

// ---- GMP (GRT Multi Platform) -------------------------------------------------------------
//
// GMP stores its library as GRT's own XML files: Database/{caliber,projectile,propellant}.xml.
// On macOS the shipped Database is inside GRTMultiPlatform.app/Contents/MacOS/Database; on Windows
// and Linux it sits next to the program. The user's own XML entries live in GMP's per-user folder
// (os.UserConfigDir()/GRTMultiPlatform: %APPDATA% on Windows, ~/.config on Linux,
// ~/Library/Application Support on macOS) or a UserData folder next to a portable GMP. If the user
// has edited the database in GMP (Extras ▸ Edit database), GMP uses <user>/Database instead of the
// shipped one, so that copy is read first.

// gmpProgramBase is GMP's program folder. A macOS .app bundle (Home or Binary pointing at the
// bundle, or anywhere inside it) resolves to its Contents/MacOS folder, where GMP keeps Database.
func (s *Server) gmpProgramBase() string {
	if s.Config == nil {
		return ""
	}
	root := ""
	if s.Store != nil {
		root = s.Store.Root
	}
	fromPath := func(path string) string {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			path = filepath.Dir(path)
		}
		return gmpBundleMacOSDir(path)
	}
	if home := strings.TrimSpace(s.Config.Apps.GMP.Home); home != "" {
		return fromPath(expandPath(home, root))
	}
	if bin := strings.TrimSpace(s.Config.Apps.GMP.Binary); bin != "" {
		b := expandPath(bin, root)
		if info, err := os.Stat(b); err == nil && info.IsDir() {
			return gmpBundleMacOSDir(b)
		}
		if filepath.IsAbs(b) || strings.ContainsAny(bin, `/\`) || strings.HasPrefix(bin, "~") {
			return gmpBundleMacOSDir(filepath.Dir(b))
		}
	}
	return ""
}

// gmpBundleMacOSDir maps a macOS .app bundle (or a folder inside it) to its Contents/MacOS folder;
// any other folder is returned cleaned.
func gmpBundleMacOSDir(dir string) string {
	clean := filepath.Clean(dir)
	slash := filepath.ToSlash(clean)
	low := strings.ToLower(slash)
	if strings.HasSuffix(low, ".app") {
		return filepath.Join(clean, "Contents", "MacOS")
	}
	if idx := strings.Index(low, ".app/"); idx >= 0 {
		appRoot := clean[:idx+4]
		return filepath.Join(appRoot, "Contents", "MacOS")
	}
	return clean
}

// gmpPathDirs turns an explicit GMP data/user path (possibly a .app bundle or inside one) into the
// folders to try: <path>/Database before <path> itself, and for a bundle Contents/MacOS/Database
// before Contents/MacOS.
func gmpPathDirs(path string) []string {
	if path == "" {
		return nil
	}
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		path = filepath.Dir(path)
	}
	clean := filepath.Clean(path)
	slash := filepath.ToSlash(clean)
	low := strings.ToLower(slash)
	var appRoot string
	if strings.HasSuffix(low, ".app") {
		appRoot = clean
	} else if idx := strings.Index(low, ".app/"); idx >= 0 {
		appRoot = clean[:idx+4]
	}
	if appRoot != "" {
		macOS := filepath.Join(appRoot, "Contents", "MacOS")
		return []string{filepath.Join(macOS, "Database"), macOS}
	}
	return []string{filepath.Join(clean, "Database"), clean}
}

// gmpUserRoots are the per-user GMP folders: the standard user config folder plus a portable
// UserData folder next to the program (or next to a macOS .app bundle).
func (s *Server) gmpUserRoots() []string {
	var out []string
	seen := map[string]bool{}
	add := func(dir string) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			return
		}
		dir = filepath.Clean(dir)
		if !seen[dir] {
			seen[dir] = true
			out = append(out, dir)
		}
	}
	if s.gmpConfigDir != nil {
		add(s.gmpConfigDir())
	} else if base, err := os.UserConfigDir(); err == nil && strings.TrimSpace(base) != "" {
		add(filepath.Join(base, "GRTMultiPlatform"))
	}
	if base := s.gmpProgramBase(); base != "" {
		add(filepath.Join(base, "UserData"))
		slash := filepath.ToSlash(base)
		if strings.HasSuffix(strings.ToLower(slash), "contents/macos") {
			appRoot := filepath.Dir(filepath.Dir(base))
			add(filepath.Join(filepath.Dir(appRoot), "UserData"))
			add(filepath.Join(appRoot, "UserData"))
		}
	}
	return out
}

type gmpSources struct {
	explicit    []string
	userDB      []string
	userEntries []string
	shipped     []string
}

// gmpSourcesFor builds GMP's search order. An explicit dataSources.gmpData folder overrides the
// database (and may point straight at GRTMultiPlatform.app/Contents/MacOS/Database); otherwise the
// user's edited <user>/Database is tried before the shipped Database, with the user's own XML
// entries always included.
func (s *Server) gmpSourcesFor() gmpSources {
	var src gmpSources
	root := ""
	if s.Store != nil {
		root = s.Store.Root
	}
	roots := s.gmpUserRoots()
	dedupe := func(list []string) []string {
		out := []string{}
		seen := map[string]bool{}
		for _, d := range list {
			if d == "" {
				continue
			}
			d = filepath.Clean(d)
			key := strings.ToLower(d)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, d)
		}
		return out
	}
	if s.Config != nil {
		if explicit := strings.TrimSpace(s.Config.DataSources.GMPData); explicit != "" {
			src.explicit = dedupe(gmpPathDirs(expandPath(explicit, root)))
		}
	}
	if len(src.explicit) == 0 && s.Config != nil && strings.TrimSpace(s.Config.DataSources.GMPData) == "" {
		for _, r := range roots {
			src.userDB = append(src.userDB, filepath.Join(r, "Database"))
		}
		src.userDB = dedupe(src.userDB)
		base := s.gmpProgramBase()
		if base != "" {
			src.shipped = dedupe([]string{filepath.Join(base, "Database"), base})
		}
	}
	src.userEntries = dedupe(roots)
	return src
}

// loadGMPRecords reads every candidate directory accepted by load, keeping the first occurrence of
// each full-content record and returning the directories that contributed.
func loadGMPRecords[T any](src gmpSources, load func(string) []T, key func(T) string) ([]T, string) {
	out := []T{}
	found := []string{}
	seenDir := map[string]bool{}
	seenRec := map[string]bool{}
	try := func(dir string) bool {
		if dir == "" {
			return false
		}
		clean := filepath.Clean(dir)
		if seenDir[strings.ToLower(clean)] {
			return false
		}
		seenDir[strings.ToLower(clean)] = true
		recs := load(clean)
		if len(recs) == 0 {
			return false
		}
		found = append(found, clean)
		for _, r := range recs {
			k := key(r)
			if seenRec[k] {
				continue
			}
			seenRec[k] = true
			out = append(out, r)
		}
		return true
	}
	if len(src.explicit) > 0 {
		for _, d := range src.explicit {
			try(d)
		}
		for _, d := range src.userEntries {
			try(d)
		}
	} else {
		userDBFound := false
		for _, d := range src.userDB {
			if try(d) {
				userDBFound = true
			}
		}
		for _, d := range src.userEntries {
			try(d)
		}
		if !userDBFound {
			for _, d := range src.shipped {
				try(d)
			}
		}
	}
	return out, strings.Join(found, "; ")
}

func (s *Server) loadGMPProjectiles() ([]BulletRecord, string) {
	recs, source := loadGMPRecords(s.gmpSourcesFor(),
		func(dir string) []BulletRecord { return loadProjectilesDir(dir, true) }, bulletKey)
	for i := range recs {
		recs[i].Source = "GMP projectiles"
	}
	sort.SliceStable(recs, func(i, j int) bool {
		a := strings.ToLower(recs[i].MName + " " + recs[i].PName)
		b := strings.ToLower(recs[j].MName + " " + recs[j].PName)
		return a < b
	})
	return recs, source
}

func (s *Server) loadGMPCalibers() ([]CaliberRecord, string) {
	recs, source := loadGMPRecords(s.gmpSourcesFor(),
		func(dir string) []CaliberRecord { return loadCalibersDir(dir, true) }, caliberKey)
	sort.SliceStable(recs, func(i, j int) bool {
		return strings.ToLower(recs[i].CIPName) < strings.ToLower(recs[j].CIPName)
	})
	return recs, source
}

func (s *Server) loadGMPPropellants() ([]model.PowderData, string) {
	recs, source := loadGMPRecords(s.gmpSourcesFor(),
		func(dir string) []model.PowderData { return loadPropellantsDir(dir, true) }, powderKey)
	for i := range recs {
		recs[i].Source = "GMP propellants"
	}
	sort.SliceStable(recs, func(i, j int) bool {
		a := strings.ToLower(recs[i].MName + " " + recs[i].PName)
		b := strings.ToLower(recs[j].MName + " " + recs[j].PName)
		return a < b
	})
	return recs, source
}

// loadGRTProjectiles follows the GRT order: the live SQLite database (when running) or the
// decrypted database, then the projectiles folder (XML or JSON) found under the GRT base.
func (s *Server) loadGRTProjectiles() ([]BulletRecord, string) {
	for _, path := range s.grtSQLiteCandidates() {
		if !isPlainSQLite(path) {
			continue
		}
		if recs, err := loadGRTDBProjectiles(path); err == nil && len(recs) > 0 {
			return recs, "GRT database: " + path
		}
	}
	if dir := s.grtProjectilesXMLDir(); dir != "" {
		if recs := loadProjectilesDir(dir, true); len(recs) > 0 {
			return recs, dir
		}
	}
	return nil, ""
}

// loadGRTCalibers follows the same SQLite order and then falls back to the XML/JSON calibers folder.
func (s *Server) loadGRTCalibers() ([]CaliberRecord, string) {
	for _, path := range s.grtSQLiteCandidates() {
		if !isPlainSQLite(path) {
			continue
		}
		if recs, err := loadGRTDBCalibers(path); err == nil && len(recs) > 0 {
			return recs, "GRT database: " + path
		}
	}
	if dir := s.grtCalibersXMLDir(); dir != "" {
		if recs := loadCalibersDir(dir, true); len(recs) > 0 {
			return recs, dir
		}
	}
	return nil, ""
}

// loadGRTPropellants reads GRT's propellant table; if no database is readable it falls back to a
// propellants/powders folder (JSON or XML) found under the GRT base.
func (s *Server) loadGRTPropellants() ([]model.PowderData, string) {
	for _, path := range s.grtSQLiteCandidates() {
		if !isPlainSQLite(path) {
			continue
		}
		if recs, err := loadGRTDBPropellants(path); err == nil && len(recs) > 0 {
			return recs, "GRT database: " + path
		}
	}
	if dir := s.grtPropellantsDir(); dir != "" {
		if recs := loadPropellantsDir(dir, false); len(recs) > 0 {
			return recs, dir
		}
	}
	return nil, ""
}

// isPlainSQLite checks the SQLite file header. GRT's GordonsReloadingTool.db is SQLCipher-encrypted
// in stock builds (and becomes readable only when its producer writes/decrypts it), so the magic
// header keeps us from trying to query an encrypted page stream.
func isPlainSQLite(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	hdr := make([]byte, 16)
	if _, err := io.ReadFull(f, hdr); err != nil {
		return false
	}
	return string(hdr) == "SQLite format 3\x00"
}

func openPlainSQLite(path string) (*sql.DB, error) {
	if !isPlainSQLite(path) {
		return nil, fmt.Errorf("%s is not a plain SQLite database", filepath.Base(path))
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // file:///C:/... on Windows
	}
	u := url.URL{Scheme: "file", Path: p}
	dsn := u.String() + "?mode=ro"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// grtMap turns the <var> list into lower-case keys with URL-escaped values decoded.
func grtMap(vars []grtVar) map[string]string {
	out := make(map[string]string, len(vars))
	for _, v := range vars {
		raw := v.Value
		if s, err := url.PathUnescape(raw); err == nil {
			raw = s
		}
		out[strings.ToLower(strings.TrimSpace(v.Name))] = strings.TrimSpace(raw)
	}
	return out
}

func grtFloat(m map[string]string, key string) *float64 {
	raw := strings.TrimSpace(m[strings.ToLower(key)])
	if raw == "" {
		return nil
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return nil
	}
	return &v
}

func normKeyName(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// jsonKey makes a content key for exact duplicate detection: names are normalised to lower case,
// and every associated value (diameter, length, mass, BCs, tail, ...) is part of the identity.
func bulletKey(r BulletRecord) string {
	r.Source = ""
	r.MName = normKeyName(r.MName)
	r.PName = normKeyName(r.PName)
	b, _ := json.Marshal(r)
	return string(b)
}

func powderKey(p model.PowderData) string {
	p.Source = ""
	p.MName = normKeyName(p.MName)
	p.PName = normKeyName(p.PName)
	b, _ := json.Marshal(p)
	return string(b)
}

func caliberKey(c CaliberRecord) string {
	c.CIPName = normKeyName(c.CIPName)
	c.AltName = normKeyName(c.AltName)
	b, _ := json.Marshal(c)
	return string(b)
}

func loadGRTProjectilesXML(dir string) []BulletRecord {
	out := []BulletRecord{}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	seen := map[string]bool{}
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".xml") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
		var root grtProjectileXML
		if err := xml.Unmarshal(b, &root); err != nil {
			continue
		}
		for _, pf := range root.Files {
			m := grtMap(pf.Vars)
			r := BulletRecord{
				MName:        m["mname"],
				PName:        m["pname"],
				Caliber:      m["caliber"],
				DiameterMm:   grtFloat(m, "gdia"),
				LengthMm:     grtFloat(m, "glen"),
				MassGr:       grtFloat(m, "gmass"),
				G1BC:         grtFloat(m, "g1bc"),
				G7BC:         grtFloat(m, "g7bc"),
				TailType:     grtFloat(m, "gtailtype"),
				TailLengthMm: grtFloat(m, "gtailh"),
				TailDiaAMm:   grtFloat(m, "gtaildiaA"),
				TailDiaBMm:   grtFloat(m, "gtaildiaB"),
				Material:     m["gmaterial"],
				PressureBar:  grtFloat(m, "gpressure"),
				Descr:        m["descr"],
				Source:       "GRT projectiles",
			}
			if r.MName == "" && r.PName == "" {
				continue
			}
			key := bulletKey(r)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a := strings.ToLower(out[i].MName + " " + out[i].PName)
		b := strings.ToLower(out[j].MName + " " + out[j].PName)
		return a < b
	})
	return out
}

func loadGRTCaliberXML(dir string) []CaliberRecord {
	out := []CaliberRecord{}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	seen := map[string]bool{}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext != ".caliber" && ext != ".xml" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
		var root grtCaliberXML
		if err := xml.Unmarshal(b, &root); err != nil {
			continue
		}
		for _, cf := range root.Files {
			m := grtMap(cf.Vars)
			r := CaliberRecord{
				CIPName:       m["cipname"],
				AltName:       m["altname"],
				BoreMm:        grtFloat(m, "c_F"),
				GrooveMm:      grtFloat(m, "c_Z"),
				BulletDiaG1Mm: grtFloat(m, "G1"),
			}
			if r.CIPName == "" && r.AltName == "" {
				continue
			}
			key := caliberKey(r)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].CIPName) < strings.ToLower(out[j].CIPName)
	})
	return out
}

// loadProjectilesDir reads whichever format the discovered projectiles folder holds: JSON records
// or GRT XML exports. When both appear, the preferred format wins (ChamberSim JSON first; GRT XML
// first) and no cross-source merge is attempted.
func loadProjectilesDir(dir string, preferXML bool) []BulletRecord {
	if dir == "" {
		return []BulletRecord{}
	}
	jsonLoad := func() []BulletRecord {
		if hasJSONFiles(dir) {
			return loadBulletLibrary(dir)
		}
		return nil
	}
	xmlLoad := func() []BulletRecord {
		if hasSuffixFiles(dir, ".xml") {
			return loadGRTProjectilesXML(dir)
		}
		return nil
	}
	if preferXML {
		if recs := xmlLoad(); len(recs) > 0 {
			return recs
		}
		if recs := jsonLoad(); len(recs) > 0 {
			return recs
		}
		return []BulletRecord{}
	}
	if recs := jsonLoad(); len(recs) > 0 {
		return recs
	}
	if recs := xmlLoad(); len(recs) > 0 {
		return recs
	}
	return []BulletRecord{}
}

// loadCalibersDir reads whichever caliber format the folder holds: JSON records or GRT .caliber
// XML files.
func loadCalibersDir(dir string, preferXML bool) []CaliberRecord {
	if dir == "" {
		return []CaliberRecord{}
	}
	jsonLoad := func() []CaliberRecord {
		if hasJSONFiles(dir) {
			return loadCaliberLibrary(dir)
		}
		return nil
	}
	xmlLoad := func() []CaliberRecord {
		if hasSuffixFiles(dir, ".caliber", ".xml") {
			return loadGRTCaliberXML(dir)
		}
		return nil
	}
	if preferXML {
		if recs := xmlLoad(); len(recs) > 0 {
			return recs
		}
		if recs := jsonLoad(); len(recs) > 0 {
			return recs
		}
		return []CaliberRecord{}
	}
	if recs := jsonLoad(); len(recs) > 0 {
		return recs
	}
	if recs := xmlLoad(); len(recs) > 0 {
		return recs
	}
	return []CaliberRecord{}
}

// loadPropellantsDir reads propellant records from JSON (*.json arrays/objects) or XML
// (*.propellant.xml/var files) in the discovered folder.
func loadPropellantsDir(dir string, preferXML bool) []model.PowderData {
	if dir == "" {
		return []model.PowderData{}
	}
	jsonLoad := func() []model.PowderData {
		if hasJSONFiles(dir) {
			return loadPropellantLibrary(dir)
		}
		return nil
	}
	xmlLoad := func() []model.PowderData {
		if hasSuffixFiles(dir, ".xml") {
			return loadGRTPropellantsXML(dir)
		}
		return nil
	}
	if preferXML {
		if recs := xmlLoad(); len(recs) > 0 {
			return recs
		}
		if recs := jsonLoad(); len(recs) > 0 {
			return recs
		}
		return []model.PowderData{}
	}
	if recs := jsonLoad(); len(recs) > 0 {
		return recs
	}
	if recs := xmlLoad(); len(recs) > 0 {
		return recs
	}
	return []model.PowderData{}
}

// loadGRTPropellantsXML reads propellant records from XML exports shaped like GRT's other library
// files (<propellantfile><var name=... value=.../></propellantfile>); values are URL-decoded and
// exact duplicates are removed by full content.
func loadGRTPropellantsXML(dir string) []model.PowderData {
	out := []model.PowderData{}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	seen := map[string]bool{}
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".xml") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
		var root grtPropellantXML
		if err := xml.Unmarshal(b, &root); err != nil {
			continue
		}
		for _, pf := range root.Files {
			m := grtMap(pf.Vars)
			p := model.PowderData{
				MName:               m["mname"],
				PName:               m["pname"],
				BulkDensityKgM3:     grtFloat(m, "pcd"),
				MaterialDensityKgM3: grtFloat(m, "pc"),
				EnergyKJkg:          grtFloat(m, "qex"),
				Ba:                  grtFloat(m, "ba"),
				K:                   grtFloat(m, "k"),
				A0:                  grtFloat(m, "a0"),
				A1:                  grtFloat(m, "a1"),
				Z1:                  grtFloat(m, "z1"),
				Z2:                  grtFloat(m, "z2"),
				Eta:                 grtFloat(m, "eta"),
				Pt:                  grtFloat(m, "pt"),
				Tcc:                 grtFloat(m, "tcc"),
				Tch:                 grtFloat(m, "tch"),
				Qlty:                grtFloat(m, "qlty"),
				CDate:               m["cdate"],
				Origin:              m["origin"],
				Descr:               m["descr"],
				Source:              "XML propellants",
			}
			if p.MName == "" && p.PName == "" {
				continue
			}
			key := powderKey(p)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a := strings.ToLower(out[i].MName + " " + out[i].PName)
		b := strings.ToLower(out[j].MName + " " + out[j].PName)
		return a < b
	})
	return out
}

func nullFloat(n sql.NullFloat64) *float64 {
	if !n.Valid {
		return nil
	}
	v := n.Float64
	return &v
}

func nullString(n sql.NullString) string {
	if !n.Valid {
		return ""
	}
	return n.String
}

func loadGRTDBProjectiles(path string) ([]BulletRecord, error) {
	db, err := openPlainSQLite(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(`SELECT mname, pname, caliber, gdia, glen, gmass, g1bc, g7bc,
		gtailtype, gtailh, gtaildiaA, gtaildiaB, gpressure, descr
		FROM projectile WHERE geloescht = 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BulletRecord{}
	seen := map[string]bool{}
	for rows.Next() {
		var mname, pname, caliber, descr sql.NullString
		var gdia, glen, gmass, g1bc, g7bc, gtailtype, gtailh, gtaildiaA, gtaildiaB, gpressure sql.NullFloat64
		if err := rows.Scan(&mname, &pname, &caliber, &gdia, &glen, &gmass, &g1bc, &g7bc,
			&gtailtype, &gtailh, &gtaildiaA, &gtaildiaB, &gpressure, &descr); err != nil {
			return nil, err
		}
		r := BulletRecord{
			MName:        strings.TrimSpace(nullString(mname)),
			PName:        strings.TrimSpace(nullString(pname)),
			Caliber:      strings.TrimSpace(nullString(caliber)),
			DiameterMm:   nullFloat(gdia),
			LengthMm:     nullFloat(glen),
			MassGr:       nullFloat(gmass),
			G1BC:         nullFloat(g1bc),
			G7BC:         nullFloat(g7bc),
			TailType:     nullFloat(gtailtype),
			TailLengthMm: nullFloat(gtailh),
			TailDiaAMm:   nullFloat(gtaildiaA),
			TailDiaBMm:   nullFloat(gtaildiaB),
			PressureBar:  nullFloat(gpressure),
			Descr:        strings.TrimSpace(nullString(descr)),
			Source:       "GRT database",
		}
		if r.MName == "" && r.PName == "" {
			continue
		}
		key := bulletKey(r)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		a := strings.ToLower(out[i].MName + " " + out[i].PName)
		b := strings.ToLower(out[j].MName + " " + out[j].PName)
		return a < b
	})
	return out, nil
}

func loadGRTDBPropellants(path string) ([]model.PowderData, error) {
	db, err := openPlainSQLite(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(`SELECT mname, pname, pcd, pc, Qex, Ba, k, a0, a1, z1, z2,
		eta, pt, tcc, tch, Qlty, cdate, origin, descr
		FROM propellant WHERE geloescht = 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.PowderData{}
	seen := map[string]bool{}
	for rows.Next() {
		var mname, pname, cdate, origin, descr sql.NullString
		var pcd, pc, qex, ba, k, a0, a1, z1, z2, eta, pt, tcc, tch, qlty sql.NullFloat64
		if err := rows.Scan(&mname, &pname, &pcd, &pc, &qex, &ba, &k, &a0, &a1, &z1, &z2,
			&eta, &pt, &tcc, &tch, &qlty, &cdate, &origin, &descr); err != nil {
			return nil, err
		}
		p := model.PowderData{
			MName:               strings.TrimSpace(nullString(mname)),
			PName:               strings.TrimSpace(nullString(pname)),
			BulkDensityKgM3:     nullFloat(pcd),
			MaterialDensityKgM3: nullFloat(pc),
			EnergyKJkg:          nullFloat(qex),
			Ba:                  nullFloat(ba),
			K:                   nullFloat(k),
			A0:                  nullFloat(a0),
			A1:                  nullFloat(a1),
			Z1:                  nullFloat(z1),
			Z2:                  nullFloat(z2),
			Eta:                 nullFloat(eta),
			Pt:                  nullFloat(pt),
			Tcc:                 nullFloat(tcc),
			Tch:                 nullFloat(tch),
			Qlty:                nullFloat(qlty),
			CDate:               strings.TrimSpace(nullString(cdate)),
			Origin:              strings.TrimSpace(nullString(origin)),
			Descr:               strings.TrimSpace(nullString(descr)),
			Source:              "GRT database",
		}
		if p.MName == "" && p.PName == "" {
			continue
		}
		key := powderKey(p)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		a := strings.ToLower(out[i].MName + " " + out[i].PName)
		b := strings.ToLower(out[j].MName + " " + out[j].PName)
		return a < b
	})
	return out, nil
}

func loadGRTDBCalibers(path string) ([]CaliberRecord, error) {
	db, err := openPlainSQLite(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(`SELECT cipname, altname, c_F, c_Z, G1 FROM caliber WHERE geloescht = 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CaliberRecord{}
	seen := map[string]bool{}
	for rows.Next() {
		var cipname, altname sql.NullString
		var bore, groove, g1 sql.NullFloat64
		if err := rows.Scan(&cipname, &altname, &bore, &groove, &g1); err != nil {
			return nil, err
		}
		r := CaliberRecord{
			CIPName:       strings.TrimSpace(nullString(cipname)),
			AltName:       strings.TrimSpace(nullString(altname)),
			BoreMm:        nullFloat(bore),
			GrooveMm:      nullFloat(groove),
			BulletDiaG1Mm: nullFloat(g1),
		}
		if r.CIPName == "" && r.AltName == "" {
			continue
		}
		key := caliberKey(r)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].CIPName) < strings.ToLower(out[j].CIPName)
	})
	return out, nil
}
