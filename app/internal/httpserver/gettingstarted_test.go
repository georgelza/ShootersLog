////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.22.7.1
//   File                  :   gettingstarted_test.go
//   Created               :   20 Dec 2026
//   Revised               :   20 Dec 2026 @ 21:30
//
//   The Getting Started guide is served from Getting_started.md on disk in the logbook root, never
//   embedded in the binary; a missing file reports clearly.
//
//   Functions/Types:
//       func TestGettingStartedServedFromRoot()
//       func TestGettingStartedMissingFromRoot()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"logbook/internal/config"
	"logbook/internal/store"
)

// GET /api/getting-started returns the logbook root's Getting_started.md, read at request time.
func TestGettingStartedServedFromRoot(t *testing.T) {
	root := t.TempDir()
	srv := &Server{Store: store.New(root), Config: config.Default()}
	const guide = "# Custom guide\n\nEdit Getting_started.md in the logbook root.\n"
	if err := os.WriteFile(filepath.Join(root, "Getting_started.md"), []byte(guide), 0o644); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/api/getting-started", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 200 || w.Body.String() != guide {
		t.Errorf("status = %d body = %q, want root guide", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "text/markdown") {
		t.Errorf("Content-Type = %q, want text/markdown", ct)
	}
	// editing the file on disk changes what the next request serves: nothing is compiled in.
	if err := os.WriteFile(filepath.Join(root, "Getting_started.md"), []byte("# Edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest("GET", "/api/getting-started", nil)
	w = httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 200 || w.Body.String() != "# Edited\n" {
		t.Errorf("edited guide status = %d body = %q", w.Code, w.Body.String())
	}
}

// Without Getting_started.md in the logbook root the endpoint reports it is missing rather than
// falling back to text compiled into the binary.
func TestGettingStartedMissingFromRoot(t *testing.T) {
	root := t.TempDir()
	srv := &Server{Store: store.New(root), Config: config.Default()}
	req := httptest.NewRequest("GET", "/api/getting-started", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 404 || !strings.Contains(w.Body.String(), "Getting_started.md") {
		t.Errorf("missing guide status = %d body = %q, want 404 naming Getting_started.md", w.Code, w.Body.String())
	}
}
