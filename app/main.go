////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   main
//   Version               :   0.21.0
//   File                  :   main.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   The window: startup, the local page, and the platform's file panels and menu.
//
//   Functions/Types:
//       func main()
//       func abs()
//       func defaultRoot()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

// Command logbook is ShootersLog Logbook in its own window: the same page and the same Go backend that
// `logbook serve` hands to a browser, inside a Wails shell. The window brings what a browser cannot:
// the platform's Open and Save panels, a real menu bar, printing, and the program as one icon.
//
// One codebase, one window: macOS (WKWebView), Windows (WebView2) and Linux (WebKitGTK).
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"

	"logbook/internal/config"
	"logbook/internal/httpserver"
	"logbook/internal/logging"
	"logbook/internal/store"
)

const (
	Author    = "George Leonard"
	Email     = "georgelza@gmail.com"
	Version   = "0.21.0"
	Copyright = "Copyright 2026, - G Leonard"
)

// version is the program's, set at build time (-X main.version=…): the status bar in the page and
// the About box both read it, so the running program can always say which build it is.
var version = "dev"

func main() {
	root := flag.String("root", "", "the logbook root (the folder holding the entry directories); default: found beside the program")
	flag.Parse()
	if *root == "" {
		*root = defaultRoot()
	}

	s := store.New(*root)
	server := &httpserver.Server{Store: s}
	store.AppName = "shooterslog-logbook " + version
	httpserver.Build = version
	var cfg *config.Config
	if !bindingsOnly {
		var err error
		cfg, err = config.Ensure(*root)
		if err != nil {
			log.Fatal(err)
		}
		if err := s.Ensure(); err != nil {
			log.Fatal(err)
		}
		s.Units = cfg
		server.Config = cfg
		rootDir := abs(*root)
		if logPath, err := logging.Open(rootDir, cfg.LogLevel); err != nil {
			log.Printf("could not open interaction log: %v", err)
		} else {
			logging.Infof("application started: version=%s root=%s log=%s", version, rootDir, logPath)
			logging.Debugf("settings loaded: log level=%s", cfg.LogLevel)
		}
	}
	app := &App{root: abs(*root), store: s, config: cfg, server: server, version: version}
	server.OnConfigChange = app.configChanged

	// the page is served by the program itself; LOGBOOK_LOG_REQUESTS=1 says what the window asked
	// for, which is how the window is checked without a screenshot
	handler := server.Handler()
	if os.Getenv("LOGBOOK_LOG_REQUESTS") != "" {
		inner := handler
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			log.Printf("%s %s", r.Method, r.URL.Path)
			inner.ServeHTTP(w, r)
		})
	}

	// The window loads the page from the mux that already exists: no second copy of the interface,
	// and every /api route the browser version uses works unchanged. Wails serves its own runtime
	// (/wails/runtime.js) around it.
	err := wails.Run(&options.App{
		Title:       "ShootersLog",
		Width:       1500,
		Height:      950,
		MinWidth:    900,
		MinHeight:   600,
		AssetServer: &assetserver.Options{Handler: handler},
		Menu:        app.menu(),
		OnStartup:   app.startup,
		OnShutdown:  app.shutdown,
		Bind:        []interface{}{app},
		Mac: &mac.Options{
			TitleBar:   mac.TitleBarDefault(),
			OnFileOpen: app.documentOpened,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}

// abs is the folder as an absolute path, so a dialog's default folder and the entry paths agree.
func abs(path string) string {
	if a, err := filepath.Abs(path); err == nil {
		return a
	}
	return path
}

// defaultRoot is the logbook a double-clicked window opens: the first folder above the program that
// already is a logbook (has config.json or index.json — in this repository that is logbook/), else
// the folder it was started in when that is somewhere sensible, else ~/Logbook.
func defaultRoot() string {
	hasLogbook := func(dir string) bool {
		for _, name := range []string{"index.json", "config.json"} {
			if info, err := os.Stat(filepath.Join(dir, name)); err == nil && !info.IsDir() {
				return true
			}
		}
		return false
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		for i := 0; i < 7; i++ {
			if hasLogbook(dir) {
				return dir
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if wd, err := os.Getwd(); err == nil && wd != string(os.PathSeparator) {
		return wd
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, "Logbook")
	}
	return "."
}
