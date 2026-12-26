////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.22.7.1
//   File                  :   gettingstarted.go
//   Created               :   20 Dec 2026
//   Revised               :   20 Dec 2026 @ 21:30
//
//   Serving the bootstrap Getting Started guide from Getting_started.md in the logbook root. The
//   file is read from disk at request time and is shipped alongside the binary by package.sh; it
//   is not compiled into the program.
//
//   Functions/Types:
//       func (Server) gettingStartedText()
//       func (Server) handleGettingStarted()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"bytes"
	"errors"
	"net/http"
	"os"
	"path/filepath"
)

// gettingStartedText reads Getting_started.md from the logbook root at request time. It is never
// embedded in the binary: the document is delivered as a file beside the app in deployment packages.
func (s *Server) gettingStartedText() ([]byte, error) {
	if s == nil || s.Store == nil || s.Store.Root == "" {
		return nil, os.ErrNotExist
	}
	path := filepath.Join(s.Store.Root, "Getting_started.md")
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return nil, errors.New("Getting_started.md is empty")
	}
	return b, nil
}

func (s *Server) handleGettingStarted(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	b, err := s.gettingStartedText()
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, os.ErrNotExist) {
			status = http.StatusNotFound
		}
		http.Error(w, "could not read Getting_started.md: "+err.Error(), status)
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}
