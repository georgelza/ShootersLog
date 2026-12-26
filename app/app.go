////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   main
//   Version               :   0.22.7.1
//   File                  :   app.go
//   Created               :   14 Dec 2026
//   Revised               :   22 Dec 2026 @ 16:40
//
//   What the window can be asked for: open a logbook or one entry, save a copy, place a target's number.
//
//   Functions/Types:
//       type App struct
//       func (App) startup()
//       func (App) shutdown()
//       func (App) documentOpened()
//       func (App) Version()
//       func (App) Root()
//       func (App) Open()
//       type KindOpen type
//       func classifyFolder()
//       func hasEntryChild()
//       func logbookRootForEntry()
//       func (App) openFolder()
//       func (App) openPath()
//       func (App) SaveEntryAs()
//       func (App) ReloadConfiguration()
//       func (App) applyConfig()
//       func (App) configChanged()
//       func (App) refreshMenu()
//       func isFile()
//       func (App) Print()
//       func (App) SaveReport()
//       func (App) SaveRifleReport()
//       func (App) About()
//       func (App) RevealRoot()
//       func (App) RevealLoad()
//       func pickFilter()
//       func (App) PickFile()
//       func (App) PickFiles()
//       func (App) loadDialogStart()
//       func (App) SaveLoad()
//       func (App) dialogStart()
//       func (App) folderDialogStart()
//       func (App) PickPath()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"logbook/internal/config"
	"logbook/internal/httpserver"
	"logbook/internal/loadfile"
	"logbook/internal/logging"
	"logbook/internal/store"
)

// App is what the window and the page can ask for: the few things a web page cannot do for itself —
// the platform's file panels, the menu's actions, and where the record lives.
type App struct {
	ctx     context.Context
	pending string // a file the Finder opened before the window was ready
	root    string
	store   *store.Store
	config  *config.Config
	server  *httpserver.Server
	version string
}

// shutdown logs the end of the run and closes the interaction log.
func (a *App) shutdown(ctx context.Context) {
	logging.Infof("application closing")
	logging.Close()
}

// startup is called when the window exists; the dialogs need a context.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	log.Printf("logbook %s — window — root %s", a.version, a.root)
	logging.Infof("window ready: version=%s root=%s", a.version, a.root)
	if pending := a.pending; pending != "" {
		a.pending = ""
		go func() { _, _ = a.openPath(pending) }()
	}
}

// documentOpened is a logbook.json opened from the Finder (double-click, drag onto the icon). It can
// arrive before the window: the path waits in `pending` and startup opens it.
func (a *App) documentOpened(path string) {
	if a.ctx == nil {
		a.pending = path
		return
	}
	_, _ = a.openPath(path)
}

// Version is the running build, for the About box and the page's status bar.
func (a *App) Version() string { return a.version }

// Root is the folder the entries live in.
func (a *App) Root() string { return a.root }

// Open asks for a folder with the platform's own panel: either the logbook (a folder whose children
// are entries) or one entry's folder, and opens it.
//
// It is a folder panel on purpose. Wails hands a filter pattern to macOS's UTType, and a file name
// there ("logbook.json") is not a type: the panel raised NSInvalidArgumentException and took the
// program with it. A folder needs no filter, and an entry is a folder.
func (a *App) Open() (string, error) {
	dir, err := wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:            "Open a logbook folder, or one entry",
		DefaultDirectory: a.root,
	})
	if err != nil || dir == "" {
		return "", err
	}
	return a.openFolder(dir)
}

// KindOpen says what a chosen folder is.
type KindOpen string

const (
	// KindEntry is a folder with logbook.json in it: one entry.
	KindEntry KindOpen = "entry"
	// KindLogbook is a folder whose children are entries: the logbook itself.
	KindLogbook KindOpen = "logbook"
)

// classifyFolder says what a chosen folder is, or why it is neither. A logbook keeps its entries in
// a data folder (so <logbook> itself holds config.json, index.json and data/); a folder whose own
// children are entries is accepted too, since a logbook copied from elsewhere may not have the data
// folder.
func classifyFolder(dir string) (KindOpen, error) {
	if isFile(filepath.Join(dir, "logbook.json")) {
		return KindEntry, nil
	}
	if hasEntryChild(filepath.Join(dir, "data")) || hasEntryChild(dir) {
		return KindLogbook, nil
	}
	return "", fmt.Errorf("%s is neither an entry (it has no logbook.json) nor a logbook "+
		"(no data folder with an entry in it)", dir)
}

// hasEntryChild reports whether dir holds at least one entry folder.
func hasEntryChild(dir string) bool {
	children, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, child := range children {
		if !child.IsDir() || strings.HasPrefix(child.Name(), ".") {
			continue
		}
		if isFile(filepath.Join(dir, child.Name(), "logbook.json")) {
			return true
		}
	}
	return false
}

// logbookRootForEntry is the logbook an entry folder belongs to: the parent of its data folder. An
// entry sitting directly under a folder (no data folder) takes that folder as its logbook only when
// the logbook's data folder would hold it.
func logbookRootForEntry(entryDir string) (string, error) {
	parent := filepath.Dir(entryDir)
	if filepath.Base(parent) == "data" {
		return filepath.Dir(parent), nil
	}
	if isFile(filepath.Join(parent, "data", filepath.Base(entryDir), "logbook.json")) {
		return parent, nil
	}
	return "", fmt.Errorf("%s is not inside a logbook — an entry sits in <logbook>/data/<entry>", entryDir)
}

// openFolder opens what the user chose: one entry, or a logbook and its newest entry.
func (a *App) openFolder(dir string) (string, error) {
	kind, err := classifyFolder(dir)
	if err != nil {
		return "", err
	}
	if kind == KindEntry {
		return a.openPath(filepath.Join(dir, "logbook.json"))
	}
	root := abs(dir)
	if root != a.root {
		cfg, err := config.Ensure(root) // a logbook's settings live with it
		if err != nil {
			return "", err
		}
		a.root = root
		a.applyConfig(cfg)
		a.store.Root = root
		a.openInteractionLog(root, cfg)
		if _, err := os.Stat(filepath.Join(root, "index.json")); err != nil {
			_ = a.store.RebuildIndex()
		}
	}
	entries, err := a.store.Entries()
	if err != nil {
		return "", err
	}
	newest := ""
	if len(entries) > 0 {
		newest = entries[0].Dir
	}
	// the page reloads the entry list and shows the newest entry of the folder just opened
	wailsruntime.EventsEmit(a.ctx, "open-entry", newest)
	return newest, nil
}

// openPath switches to the entry a logbook.json belongs to: the entry's logbook becomes the open one
// when it lies elsewhere, and the page is told to show it.
func (a *App) openPath(path string) (string, error) {
	if !isFile(path) {
		return "", fmt.Errorf("%s is not a logbook.json", path)
	}
	dir := filepath.Dir(path)
	if !isFile(filepath.Join(dir, "logbook.json")) {
		return "", fmt.Errorf("%s is not an entry (no logbook.json beside it)", path)
	}
	root, err := logbookRootForEntry(abs(dir))
	if err != nil {
		return "", err
	}
	if root != a.root {
		cfg, err := config.Ensure(root)
		if err != nil {
			return "", err
		}
		a.root = root
		a.applyConfig(cfg)
		a.store.Root = root
		a.openInteractionLog(root, cfg)
	}
	name := filepath.Base(dir)
	wailsruntime.EventsEmit(a.ctx, "open-entry", name)
	return name, nil
}

// expandEntryDirs turns the chosen folders into entry data packs: a selected folder that itself
// holds logbook.json is one pack; a selected folder that holds entry folders (such as a copied
// data/ directory) contributes each of them. Hidden and non-entry folders are ignored.
func expandEntryDirs(paths []string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	for _, p := range paths {
		if _, err := os.Stat(filepath.Join(p, "logbook.json")); err == nil {
			add(p)
			continue
		}
		ents, err := os.ReadDir(p)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			child := filepath.Join(p, e.Name())
			if _, err := os.Stat(filepath.Join(child, "logbook.json")); err == nil {
				add(child)
			}
		}
	}
	return out
}

// PickEntryDirs asks for one or more folders (multi-select on macOS) and returns the entry data
// packs found in the selection: a selected entry folder itself, or the entry folders inside a
// selected parent folder.
func (a *App) PickEntryDirs() ([]string, error) {
	if a.ctx == nil {
		return nil, fmt.Errorf("no window")
	}
	paths, err := a.pickEntryDirs()
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	return expandEntryDirs(paths), nil
}

// PickFolders asks for one or more folders without interpreting them (for rifle data packs).
func (a *App) PickFolders() ([]string, error) {
	if a.ctx == nil {
		return nil, fmt.Errorf("no window")
	}
	return a.pickEntryDirs()
}

// SaveEntryAs writes a copy of the entry's document where the user chooses: the record can leave
// the logbook without being moved out of it.
func (a *App) SaveEntryAs(dir string) (string, error) {
	if dir == "" {
		return "", fmt.Errorf("no entry is open")
	}
	source := filepath.Join(a.root, "data", dir, "logbook.json")
	if _, err := os.Stat(source); err != nil {
		return "", err
	}
	target, err := wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:            "Save a copy of the entry",
		DefaultFilename:  dir + ".json",
		DefaultDirectory: a.root,
		Filters:          []wailsruntime.FileFilter{{DisplayName: "Logbook entry", Pattern: "*.json"}},
	})
	if err != nil || target == "" {
		return "", err
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		return "", err
	}
	return target, nil
}

// ReloadConfiguration reads config.json again — after Settings has been edited — and tells the
// page, so the units and the folders it shows are the ones on disk.
func (a *App) ReloadConfiguration() {
	cfg, err := config.Load(a.root)
	if err != nil {
		a.warn("Could not read config.json", err.Error())
		return
	}
	a.applyConfig(cfg)
	if a.ctx != nil {
		wailsruntime.EventsEmit(a.ctx, "config")
	}
}

// applyConfig keeps the three readers of the settings on the same file and applies a changed log
// level immediately.
func (a *App) applyConfig(cfg *config.Config) {
	a.config = cfg
	a.store.Units = cfg
	a.server.Config = cfg
	if old, now := logging.SetLevel(cfg.LogLevel); old != now {
		log.Printf("log level changed: %s -> %s", old, now)
	}
	a.refreshMenu()
}

// configChanged is the HTTP config-save callback: keep the app's copy and the Tools menu (whose
// Open items depend on the configured programs) in step.
func (a *App) configChanged(cfg *config.Config) {
	a.config = cfg
	if a.store != nil {
		a.store.Units = cfg
	}
	a.refreshMenu()
}

// refreshMenu rebuilds the application menu so Tools ▸ Open reflects the configured programs.
func (a *App) refreshMenu() {
	if a.ctx == nil {
		return
	}
	wailsruntime.MenuSetApplicationMenu(a.ctx, a.menu())
}

// openInteractionLog starts a new log file under a newly opened logbook root.
func (a *App) openInteractionLog(root string, cfg *config.Config) {
	if logPath, err := logging.Open(root, cfg.LogLevel); err != nil {
		log.Printf("could not open interaction log: %v", err)
	} else {
		logging.Infof("logbook root opened: %s (log %s)", root, logPath)
	}
}

// isFile says whether the path is a file that exists.
func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// Print hands the report to the platform's print dialog. The report is shown in a tab, and the
// print stylesheet leaves only that tab on the paper.
func (a *App) Print() error {
	if a.ctx == nil {
		return fmt.Errorf("no window")
	}
	return a.printReport()
}

// reportFileFormat is one of the editable/printable report exports: PDF, RTF or Word.
type reportFileFormat struct {
	id    string
	ext   string
	label string
}

func parseReportFormat(format string) (reportFileFormat, error) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "", "pdf":
		return reportFileFormat{"pdf", ".pdf", "PDF document"}, nil
	case "rtf":
		return reportFileFormat{"rtf", ".rtf", "Rich Text Format"}, nil
	case "docx", "doc", "word":
		return reportFileFormat{"docx", ".docx", "Word document"}, nil
	default:
		return reportFileFormat{}, fmt.Errorf("unknown report format %q", format)
	}
}

// reportSavePath is where an export goes: data/report/<defaultBase>.<ext> for Save, or the native
// save panel starting in data/report for Save As / Export.
func (a *App) reportSavePath(defaultBase string, f reportFileFormat, choosePath bool) (string, error) {
	reportDir := filepath.Join(a.root, "data", "report")
	if err := os.MkdirAll(reportDir, 0o755); err != nil {
		return "", err
	}
	name := safeReportFileName(defaultBase) + f.ext
	target := filepath.Join(reportDir, name)
	if !choosePath {
		return target, nil
	}
	chosen, err := wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:            "Save the report",
		DefaultFilename:  name,
		DefaultDirectory: reportDir,
		Filters:          []wailsruntime.FileFilter{{DisplayName: f.label, Pattern: "*" + f.ext}},
	})
	if err != nil || chosen == "" {
		return "", err
	}
	// the chosen format decides the extension; a typed name without it (or with another one) gets it
	if !strings.EqualFold(filepath.Ext(chosen), f.ext) {
		chosen = strings.TrimSuffix(chosen, filepath.Ext(chosen)) + f.ext
	}
	return chosen, nil
}

func safeReportFileName(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		switch {
		case r < 32 || r == ' ' || strings.ContainsRune(`\/:*?"<>|`, r):
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Trim(b.String(), "._")
	if out == "" {
		return "report"
	}
	return out
}

func writeReportBytes(target string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	return os.WriteFile(target, data, 0o644)
}

// SaveReport writes the report of the open entry in the chosen format: PDF, RTF or Word (.docx).
// With choosePath false — File ▸ Save — it goes straight into data/report as
// Logbook_<entry>.<ext>, replacing the previous one; with choosePath true — File ▸ Save As… or
// Tools ▸ Export… — the native save panel names the file, starting in data/report.
func (a *App) SaveReport(dir, format string, choosePath bool) (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("no window")
	}
	if dir == "" {
		return "", fmt.Errorf("no entry is open")
	}
	f, err := parseReportFormat(format)
	if err != nil {
		return "", err
	}
	target, err := a.reportSavePath("Logbook_"+dir, f, choosePath)
	if err != nil {
		return "", err
	}
	if f.id == "pdf" {
		if err := a.saveReportPDF(target); err != nil {
			return "", err
		}
		return target, nil
	}
	var data []byte
	switch f.id {
	case "rtf":
		data, err = a.server.ReportRTF(dir)
	default:
		data, err = a.server.ReportDOCX(dir)
	}
	if err != nil {
		return "", err
	}
	if err := writeReportBytes(target, data); err != nil {
		return "", err
	}
	return target, nil
}

// SaveRifleReport saves the rifle report the page rendered (as HTML, with its photo embedded) in
// the chosen format: PDF, RTF or Word (.docx). It always asks where to save, starting in
// data/report, like Save As / Export for the entry report.
func (a *App) SaveRifleReport(html, name, format string, choosePath bool) (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("no window")
	}
	if strings.TrimSpace(html) == "" {
		return "", fmt.Errorf("no rifle report to save")
	}
	f, err := parseReportFormat(format)
	if err != nil {
		return "", err
	}
	base := strings.TrimSpace(name)
	if base == "" {
		base = "Rifle_report"
	}
	target, err := a.reportSavePath(base, f, choosePath)
	if err != nil {
		return "", err
	}
	if f.id == "pdf" {
		if err := a.saveReportPDF(target); err != nil {
			return "", err
		}
		return target, nil
	}
	var data []byte
	switch f.id {
	case "rtf":
		data, err = httpserver.ReportHTMLToRTF(html)
	default:
		data, err = httpserver.ReportHTMLToDOCX(html)
	}
	if err != nil {
		return "", err
	}
	if err := writeReportBytes(target, data); err != nil {
		return "", err
	}
	return target, nil
}

// About returns the About text (the window's Help ▸ About dialog is rendered by the page so its
// contact and repository links are clickable; this stays for callers of the binding).
func (a *App) About() string {
	return fmt.Sprintf("ShootersLog %s\n\n"+
		"A Desktop Application to manage all shooting activity (a Logbook on steroids if you want), "+
		"recording the shooter, rifle build, exact load specifications and the downrange results by "+
		"incorporating Chronograph records & impact on paper analysis.\n\n"+
		"By: George Leonard (georgelza@gmail.com)\n"+
		"Git Repo: https://github.com/georgelza/ShotLog_Logbook.git", a.version)
}

// OpenURL opens a web link (the Entry's Lat / long Google Maps link, About links) in the browser
// chosen in Settings ▸ Behaviour ▸ Browser app; a blank setting uses the platform's default
// browser. An error is returned to the page when the configured browser cannot be launched.
func (a *App) OpenURL(url string) error {
	url = strings.TrimSpace(url)
	if url == "" {
		return fmt.Errorf("no URL to open")
	}
	browser := ""
	if a.config != nil {
		browser = strings.TrimSpace(a.config.Browser)
	}
	if browser == "" && a.server != nil && a.server.Config != nil {
		browser = strings.TrimSpace(a.server.Config.Browser)
	}
	browser = strings.TrimSpace(strings.Trim(browser, `"'`))
	if browser != "" {
		name, args := browserInvocation(runtime.GOOS, browser, url)
		if err := startBrowserCommand(name, args); err != nil {
			return fmt.Errorf("could not open %s in %s: %w", url, browser, err)
		}
		return nil
	}
	if a.ctx != nil {
		wailsruntime.BrowserOpenURL(a.ctx, url)
		return nil
	}
	name, args := browserInvocation(runtime.GOOS, "", url)
	if err := startBrowserCommand(name, args); err != nil {
		return fmt.Errorf("could not open %s: %w", url, err)
	}
	return nil
}

// startBrowserCommand starts an external browser command. The platform launchers (open, rundll32,
// cmd start) exit quickly, so their non-zero status is reported here (e.g. a mistyped macOS app
// name); a browser executable itself is started without waiting for it to close.
func startBrowserCommand(name string, args []string) error {
	cmd := exec.Command(name, args...)
	switch name {
	case "open", "rundll32", "cmd":
		return cmd.Run()
	default:
		return cmd.Start()
	}
}

// browserInvocation builds the platform command that opens url in browser. A blank browser uses
// the platform's default handler. On macOS -a takes an application name or .app path (a path to
// an executable inside a bundle runs directly); on Windows an executable path or .exe name runs
// directly while a bare name goes through the shell's start; on Linux the browser is an
// executable name or path.
func browserInvocation(goos, browser, url string) (string, []string) {
	switch goos {
	case "darwin":
		if browser == "" {
			return "open", []string{url}
		}
		if strings.Contains(browser, ".app/") {
			return browser, []string{url}
		}
		return "open", []string{"-a", browser, url}
	case "windows":
		if browser == "" {
			return "rundll32", []string{"url.dll,FileProtocolHandler", url}
		}
		low := strings.ToLower(browser)
		if strings.ContainsAny(browser, `/\`) || strings.HasSuffix(low, ".exe") {
			return browser, []string{url}
		}
		return "cmd", []string{"/c", "start", "", browser, url}
	default:
		if browser == "" {
			return "xdg-open", []string{url}
		}
		return browser, []string{url}
	}
}

// RevealRoot opens the logbook folder in the platform's file manager.
func (a *App) RevealRoot() error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", a.root)
	case "windows":
		cmd = exec.Command("explorer", a.root)
	default:
		cmd = exec.Command("xdg-open", a.root)
	}
	return cmd.Start()
}

// RevealLoad shows a target's stored load file in the platform's file manager: Finder on macOS
// (selecting the file with `open -R`), File Explorer on Windows (`explorer /select,`) or the
// containing folder with xdg-open on Linux. The user can then use the file manager's Open With.
func (a *App) RevealLoad(dir, rel string) error {
	rel = strings.TrimSpace(rel)
	if rel == "" {
		return fmt.Errorf("this load has no file")
	}
	path := rel
	if !filepath.IsAbs(path) && a.store != nil {
		path = a.store.Abs(dir, rel)
		if _, err := os.Stat(path); err != nil {
			// older records may have stored the path relative to the logbook root
			alt := filepath.Join(a.root, filepath.FromSlash(rel))
			if _, err2 := os.Stat(alt); err2 == nil {
				path = alt
			}
		}
	}
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("load file not found: %s", path)
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", "-R", path)
	case "windows":
		// explorer returns a non-zero exit code even when it succeeds; do not treat that as failure
		cmd = exec.Command("explorer", "/select,"+path)
		if err := cmd.Start(); err != nil {
			return err
		}
		logging.Infof("revealed load file: %s", path)
		return nil
	default:
		cmd = exec.Command("xdg-open", filepath.Dir(path))
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	logging.Infof("revealed load file: %s", path)
	return nil
}

// PickFile is the platform's Open panel for a photograph or a chronograph file: the path is what
// the Go side can read, and it is what a web page could never have.
func pickFilter(kind string) wailsruntime.FileFilter {
	// the pattern is a list of bare extensions: Wails hands each to macOS's UTType, and anything else
	// (a file name, a "*") makes the panel throw and takes the program with it
	filter := wailsruntime.FileFilter{DisplayName: "Photographs", Pattern: "*.jpg;*.jpeg;*.png;*.heic"}
	switch kind {
	case "chrono":
		filter = wailsruntime.FileFilter{DisplayName: "Chronograph files", Pattern: "*.csv;*.xlsx;*.fit"}
	case "load":
		filter = wailsruntime.FileFilter{DisplayName: "Loads", Pattern: "*.csrload;*.grtload;*.dat;*.slload"}
	case "kestrel", "weather":
		filter = wailsruntime.FileFilter{DisplayName: "Environmental logs (CSV)", Pattern: "*.csv;*.txt"}
	}
	return filter
}

// loadDialogStart is the folder the Load… panel opens in: the logbook's own loads/ library when it
// exists, otherwise the first existing configured loads root, otherwise the logbook root.
func (a *App) loadDialogStart() string {
	local := filepath.Join(a.root, "loads")
	if info, err := os.Stat(local); err == nil && info.IsDir() {
		return local
	}
	if a.config != nil {
		for _, r := range a.config.Loads.Roots {
			p := strings.TrimSpace(r)
			if p == "" {
				continue
			}
			if strings.HasPrefix(p, "~") {
				if home, err := os.UserHomeDir(); err == nil {
					p = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(p, "~"), string(os.PathSeparator)))
				}
			}
			if !filepath.IsAbs(p) {
				p = filepath.Join(a.root, p)
			}
			if info, err := os.Stat(p); err == nil && info.IsDir() {
				return p
			}
		}
	}
	return a.root
}

func (a *App) PickFile(kind string) (string, error) {
	dir := a.root
	if kind == "load" {
		dir = a.loadDialogStart()
	}
	return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:            "Choose a file",
		DefaultDirectory: dir,
		Filters:          []wailsruntime.FileFilter{pickFilter(kind)},
	})
}

// PickFiles is PickFile for several files at once (the Photos tab's multiple upload).
func (a *App) PickFiles(kind string) ([]string, error) {
	dir := a.root
	if kind == "load" {
		dir = a.loadDialogStart()
	}
	return wailsruntime.OpenMultipleFilesDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:            "Choose files",
		DefaultDirectory: dir,
		Filters:          []wailsruntime.FileFilter{pickFilter(kind)},
	})
}

// SaveLoad saves the selected target's Load card as a reusable .slload definition. The native save
// panel starts in the logbook's loads/ library; a name without .slload gets the extension.
func (a *App) SaveLoad(dir, place, target string) (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("no window")
	}
	doc, err := a.server.SLLoadForTarget(dir, place, target)
	if err != nil {
		return "", err
	}
	loadDir := filepath.Join(a.root, "loads")
	if err := os.MkdirAll(loadDir, 0o755); err != nil {
		return "", err
	}
	name := loadfile.SuggestName(*doc)
	chosen, err := wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:            "Save load",
		DefaultFilename:  name,
		DefaultDirectory: loadDir,
		Filters:          []wailsruntime.FileFilter{{DisplayName: "ShootersLog load", Pattern: "*.slload"}},
	})
	if err != nil || chosen == "" {
		return "", err
	}
	if !strings.EqualFold(filepath.Ext(chosen), ".slload") {
		chosen = strings.TrimSuffix(chosen, filepath.Ext(chosen)) + ".slload"
	}
	if err := loadfile.WriteSLLoad(chosen, *doc); err != nil {
		return "", err
	}
	logging.Infof("load exported: %s -> %s (%s)", dir, chosen, doc.Title)
	return chosen, nil
}

// dialogStart resolves a Settings path (absolute, ~, or relative to the logbook root) to an
// existing folder for a panel to open in; a file path opens in its containing folder.
func (a *App) dialogStart(start string) string {
	start = strings.TrimSpace(start)
	if start == "" {
		return a.root
	}
	if strings.HasPrefix(start, "~") {
		if home, err := os.UserHomeDir(); err == nil {
			start = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(start, "~"), string(os.PathSeparator)))
		}
	}
	if !filepath.IsAbs(start) {
		start = filepath.Join(a.root, start)
	}
	if info, err := os.Stat(start); err == nil {
		if info.IsDir() {
			return start
		}
		return filepath.Dir(start)
	}
	return a.root
}

// folderDialogStart is dialogStart for folder panels: a macOS .app bundle (or its executable) is
// opened in Contents/MacOS, where bundled data folders such as GRTMultiPlatform.app/Contents/
// MacOS/Database live.
func (a *App) folderDialogStart(start string) string {
	dir := a.dialogStart(start)
	if info, err := os.Stat(dir); err == nil && info.IsDir() &&
		strings.HasSuffix(strings.ToLower(filepath.Clean(dir)), ".app") {
		macOS := filepath.Join(dir, "Contents", "MacOS")
		if st, err := os.Stat(macOS); err == nil && st.IsDir() {
			return macOS
		}
	}
	return dir
}

// PickPath opens the platform's panel for a Settings path: "folder" chooses a folder,
// "program" chooses any file (an executable, shell script or macOS .app bundle), and "sqlite"
// chooses a database file. The chosen absolute path is returned and stored unchanged. Folder
// panels treat macOS .app packages as directories so bundled data folders can be reached.
func (a *App) PickPath(kind, start string) (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("no window")
	}
	dir := a.dialogStart(start)
	switch kind {
	case "folder":
		return wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{
			Title:                      "Choose a folder",
			DefaultDirectory:           a.folderDialogStart(start),
			TreatPackagesAsDirectories: true,
		})
	case "program":
		return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
			Title:                      "Choose a program or script",
			DefaultDirectory:           dir,
			TreatPackagesAsDirectories: false,
		})
	case "sqlite":
		return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
			Title:            "Choose GRT SQLite database",
			DefaultDirectory: dir,
			Filters: []wailsruntime.FileFilter{{
				DisplayName: "SQLite databases",
				Pattern:     "*.db;*.sqlite;*.sqlite3",
			}},
		})
	default:
		return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
			Title:            "Choose a file",
			DefaultDirectory: dir,
		})
	}
}
