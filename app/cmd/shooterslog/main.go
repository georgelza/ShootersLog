////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   main
//   Version               :   0.21.0
//   File                  :   main.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   The command line: serve (deprecated), ls, new, init, import and check.
//
//   Functions/Types:
//       func main()
//       func defaultConfig()
//       func usage()
//       func rootFlag()
//       func list()
//       func create()
//       func initEntry()
//       func parseFolderName()
//       func importChrono()
//       func avgOf()
//       func sdOf()
//       func check()
//       func serve()
//       func openBrowser()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

// Command logbook is the standalone logbook: it reads chronograph files, stores a day's record, and
// serves the page that marks it.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"logbook/internal/config"
	"logbook/internal/httpserver"
	"logbook/internal/model"
	"logbook/internal/store"
)

const (
	Author    = "George Leonard"
	Email     = "georgelza@gmail.com"
	Version   = "0.21.0"
	Copyright = "Copyright 2026, - G Leonard"
)

var version = "0.1.0" // set with -X main.version at build time

func main() {
	store.AppName = "shooterslog-logbook " + version
	httpserver.Build = version
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "serve":
		serve(os.Args[2:])
	case "ls":
		list(os.Args[2:])
	case "new":
		create(os.Args[2:])
	case "init":
		initEntry(os.Args[2:])
	case "import":
		importChrono(os.Args[2:])
	case "check":
		check(os.Args[2:])
	case "defaults":
		defaultConfig()
	case "version", "-v", "--version":
		fmt.Println("logbook", version)
	default:
		usage()
		os.Exit(2)
	}
}

// defaultConfig prints a clean config.json (default settings) to stdout, for packaging a
// deployment's default configuration file.
func defaultConfig() {
	c := config.Default()
	c.Root = "."
	if c.Loads.Roots == nil {
		c.Loads.Roots = []string{}
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(b))
}

func usage() {
	fmt.Fprintf(os.Stderr, `logbook %s — a shooting logbook

  logbook serve  [-root DIR] [-addr 127.0.0.1:0] [-open]
  logbook ls     [-root DIR]
  logbook new    [-root DIR] -date 2026-12-12 -location "Matroosberg" -shooter "GLeonard"
  logbook init   [-root DIR] -entry DIR [-date ...] [-location ...] [-shooter ...]
  logbook import [-root DIR] -entry DIR FILE...
  logbook check  [-root DIR]
`, version)
}

func rootFlag(fs *flag.FlagSet) *string {
	return fs.String("root", ".", "the logbook root (the folder holding logbook.json entries)")
}

func list(args []string) {
	fs := flag.NewFlagSet("ls", flag.ExitOnError)
	root := rootFlag(fs)
	fs.Parse(args)
	cfg, _ := config.Ensure(*root)
	s := store.New(*root)
	s.Units = cfg
	entries, err := s.Entries()
	if err != nil {
		log.Fatal(err)
	}
	for _, e := range entries {
		fmt.Printf("%-40s %s  %-24s %-12s %d page(s), %d target(s), %d hole(s)\n",
			e.Dir, e.Date, e.Location, e.Shooter, len(e.Pages), e.Targets, e.Holes)
	}
	if len(entries) == 0 {
		fmt.Println("no entries under", *root)
	}
}

func create(args []string) {
	fs := flag.NewFlagSet("new", flag.ExitOnError)
	root := rootFlag(fs)
	date := fs.String("date", time.Now().Format("2006-01-02"), "date, yyyy-mm-dd")
	location := fs.String("location", "", "range or place")
	shooter := fs.String("shooter", "", "shooter")
	fs.Parse(args)
	if *location == "" || *shooter == "" {
		log.Fatal("new: -location and -shooter are required")
	}
	cfg, _ := config.Ensure(*root)
	s := store.New(*root)
	s.Units = cfg
	dir, doc, err := s.Create(*date, *location, *shooter)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(dir, "created;", doc.Entry.ID)
}

// initEntry writes a document into a directory that already holds artefacts, deriving the date,
// location and shooter from the folder name (12122026_Matroosberg_GLeonard).
func initEntry(args []string) {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	root := rootFlag(fs)
	entry := fs.String("entry", "", "entry directory")
	date := fs.String("date", "", "date, yyyy-mm-dd (default: from the folder name)")
	location := fs.String("location", "", "range or place (default: from the folder name)")
	shooter := fs.String("shooter", "", "shooter (default: from the folder name)")
	fs.Parse(args)
	if *entry == "" {
		log.Fatal("init: -entry DIR is required")
	}
	d, loc, sh := parseFolderName(*entry)
	if *date != "" {
		d = *date
	}
	if *location != "" {
		loc = *location
	}
	if *shooter != "" {
		sh = *shooter
	}
	cfg, _ := config.Ensure(*root)
	s := store.New(*root)
	s.Units = cfg
	for _, sub := range []string{"source_artefacts", "output_artefacts", "chrono"} {
		_ = os.MkdirAll(filepath.Join(*root, *entry, sub), 0o755)
	}
	doc := &model.Document{Format: 1, App: "logbook " + version}
	doc.Entry = model.Entry{ID: *entry, Folder: *entry, Date: d, Shooter: sh,
		Location: model.Location{Name: loc},
		Datasets: []model.Dataset{}, Places: []model.ShotPlace{}}
	if err := s.Save(*entry, doc); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s initialised: %s · %s · %s\n", *entry, d, loc, sh)
}

// parseFolderName splits ddmmyyyy_<location>_<shooter> back into its three parts.
func parseFolderName(dir string) (date, location, shooter string) {
	parts := strings.Split(dir, "_")
	if len(parts) >= 3 {
		if d := parts[0]; len(d) == 8 {
			date = d[4:8] + "-" + d[2:4] + "-" + d[0:2]
		}
		shooter = parts[len(parts)-1]
		location = strings.Join(parts[1:len(parts)-1], " ")
		return
	}
	return "", "Range", "Unknown"
}

func importChrono(args []string) {
	fs := flag.NewFlagSet("import", flag.ExitOnError)
	root := rootFlag(fs)
	entry := fs.String("entry", "", "entry directory")
	fs.Parse(args)
	files := fs.Args()
	if *entry == "" || len(files) == 0 {
		log.Fatal("import: -entry DIR and at least one FILE are required")
	}
	cfg, _ := config.Ensure(*root)
	s := store.New(*root)
	s.Units = cfg
	doc, err := s.Load(*entry)
	if err != nil {
		log.Fatal(err)
	}
	for _, f := range files {
		datasets, err := s.ImportChrono(*entry, f, "")
		if err != nil {
			log.Fatalf("%s: %v", f, err)
		}
		doc.Entry.Datasets = append(doc.Entry.Datasets, datasets...)
		for _, d := range datasets {
			fmt.Printf("  %-10s %-34s %3d shots  avg %.1f m/s  SD %s\n", d.Format, d.Name, len(d.Shots),
				avgOf(d), sdOf(d))
		}
	}
	if err := s.Save(*entry, doc); err != nil {
		log.Fatal(err)
	}
}

func avgOf(d model.Dataset) float64 {
	if d.Summary.AverageMps != nil {
		return *d.Summary.AverageMps
	}
	if len(d.Shots) == 0 {
		return 0
	}
	var sum float64
	for _, s := range d.Shots {
		sum += s.Velocity
	}
	return sum / float64(len(d.Shots))
}

func sdOf(d model.Dataset) string {
	if d.Summary.SdMps != nil {
		return fmt.Sprintf("%.2f (%s)", *d.Summary.SdMps, d.Summary.SDConvent)
	}
	return "—"
}

func check(args []string) {
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	root := rootFlag(fs)
	fs.Parse(args)
	cfg, _ := config.Ensure(*root)
	s := store.New(*root)
	s.Units = cfg
	entries, err := s.Entries()
	if err != nil {
		log.Fatal(err)
	}
	bad := 0
	for _, e := range entries {
		doc, err := s.Load(e.Dir)
		if err != nil {
			fmt.Println("FAIL", e.Dir, err)
			bad++
			continue
		}
		for _, p := range doc.Entry.Places {
			if _, err := os.Stat(s.Abs(e.Dir, p.Photo)); err != nil {
				fmt.Printf("FAIL %s: page %q photo %q missing\n", e.Dir, p.Label, p.Photo)
				bad++
			}
			if p.PxPerMm == 0 && len(p.Targets) > 0 {
				fmt.Printf("WARN %s: page %q has targets but no scale\n", e.Dir, p.Label)
			}
		}
	}
	fmt.Printf("%d entries, %d problems\n", len(entries), bad)
	if bad > 0 {
		os.Exit(1)
	}
}

func serve(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	root := rootFlag(fs)
	addr := fs.String("addr", "127.0.0.1:0", "listen address")
	open := fs.Bool("open", true, "open the page in the default browser")
	fs.Parse(args)

	cfg, err := config.Ensure(*root)
	if err != nil {
		log.Fatal(err)
	}
	s := store.New(*root)
	if err := s.Ensure(); err != nil {
		log.Fatal(err)
	}
	s.Units = cfg

	if *addr == "127.0.0.1:0" && cfg.Listen != "" {
		*addr = cfg.Listen
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	url := "http://" + ln.Addr().String() + "/"
	srv := &httpserver.Server{Store: s, Config: cfg}
	fmt.Println("Shooterslog Logbook", version, "—", url, "— root", *root)
	if *open {
		go openBrowser(url)
	}
	log.Fatal(http.Serve(ln, srv.Handler()))
}

func openBrowser(url string) {
	time.Sleep(150 * time.Millisecond)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "open the page manually:", url, "(", err, ")")
	}
	_ = strings.TrimSpace("")
}
