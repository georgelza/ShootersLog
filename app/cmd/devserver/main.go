////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   main
//   Version               :   0.21.0
//   File                  :   main.go
//   Created               :   18 Dec 2026
//   Revised               :   18 Dec 2026
//
//   Development-only browser server: the same page and backend as the Wails window, served on
//   127.0.0.1 for browser development. Not part of the production app or shooterslog CLI.
//
//   Functions/Types:
//       func main()
//       func serve()
//       func openBrowser()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

// Command devserver is the development-only browser server for the ShootersLog page. Production
// binaries (the Wails app and cmd/shooterslog) do not contain a browser opener or an HTTP listener.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"logbook/internal/config"
	"logbook/internal/httpserver"
	"logbook/internal/logging"
	"logbook/internal/store"
)

func main() {
	serve(os.Args[1:])
}

func serve(args []string) {
	fs := flag.NewFlagSet("devserver", flag.ExitOnError)
	root := fs.String("root", ".", "the logbook root (the folder holding the entry directories)")
	addr := fs.String("addr", "127.0.0.1:0", "listen address")
	open := fs.Bool("open", true, "open the page in the default browser")
	fs.Parse(args)

	*root, _ = filepath.Abs(*root)
	store.AppName = "shooterslog-logbook dev"
	httpserver.Build = "dev"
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
	if logPath, err := logging.Open(*root, cfg.LogLevel); err != nil {
		log.Printf("could not open interaction log: %v", err)
	} else {
		defer logging.Close()
		logging.Infof("development server started: root=%s url=%s log=%s", *root, url, logPath)
	}
	srv := &httpserver.Server{Store: s, Config: cfg}
	fmt.Println("ShootersLog Logbook — development server —", url, "— root", *root)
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
}
