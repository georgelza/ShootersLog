////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.21.0
//   File                  :   gettingstarted.go
//   Created               :   20 Dec 2026
//   Revised               :   20 Dec 2026 @ 21:00
//
//   Serving the bootstrap Getting Started guide: the logbook root's Getting_started.md when present
//   (the project root in development and in the deployment packages), otherwise the embedded copy.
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
	_ "embed"
	"net/http"
	"os"
	"path/filepath"
)

//go:embed web/Getting_started.md
var embeddedGettingStarted []byte

// gettingStartedText returns Getting_started.md: the logbook root's copy when it exists and is not
// empty, else the embedded copy (so the guide always renders, even in an older logbook folder).
func (s *Server) gettingStartedText() []byte {
	if s != nil && s.Store != nil && s.Store.Root != "" {
		if b, err := os.ReadFile(filepath.Join(s.Store.Root, "Getting_started.md")); err == nil && len(bytes.TrimSpace(b)) > 0 {
			return b
		}
	}
	return embeddedGettingStarted
}

func (s *Server) handleGettingStarted(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(s.gettingStartedText())
}
