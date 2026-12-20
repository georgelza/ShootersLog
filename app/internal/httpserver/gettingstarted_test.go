////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.21.0
//   File                  :   gettingstarted_test.go
//   Created               :   20 Dec 2026
//   Revised               :   20 Dec 2026 @ 21:00
//
//   The Getting Started guide: the embedded copy stays in step with the root Getting_started.md,
//   and the endpoint serves the logbook root's copy when present.
//
//   Functions/Types:
//       func TestGettingStartedEmbeddedMatchesRoot()
//       func TestGettingStartedServedFromRootOrFallback()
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

// The root Getting_started.md and the embedded fallback must carry the same text.
func TestGettingStartedEmbeddedMatchesRoot(t *testing.T) {
	rootDoc, err := os.ReadFile(filepath.Join("..", "..", "..", "Getting_started.md"))
	if err != nil {
		t.Fatalf("read root Getting_started.md: %v", err)
	}
	if string(rootDoc) != string(embeddedGettingStarted) {
		t.Error("Getting_started.md in the project root differs from app/internal/httpserver/web/Getting_started.md — update both")
	}
}

// GET /api/getting-started returns the logbook root's Getting_started.md when it exists, else the
// embedded copy.
func TestGettingStartedServedFromRootOrFallback(t *testing.T) {
	root := t.TempDir()
	srv := &Server{Store: store.New(root), Config: config.Default()}

	req := httptest.NewRequest("GET", "/api/getting-started", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "# Welcome to ShootersLog") {
		t.Fatalf("fallback status = %d body = %q", w.Code, w.Body.String())
	}

	const custom = "# Custom guide\n\nEdit Getting_started.md in the logbook root.\n"
	if err := os.WriteFile(filepath.Join(root, "Getting_started.md"), []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest("GET", "/api/getting-started", nil)
	w = httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 200 || w.Body.String() != custom {
		t.Errorf("root guide status = %d body = %q, want custom root text", w.Code, w.Body.String())
	}
}
