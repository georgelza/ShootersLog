////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.21.0
//   File                  :   report_test.go
//   Created               :   18 Dec 2026
//   Revised               :   18 Dec 2026
//
//   The report page itself: the print buttons moved to the File menu, so the document no longer
//   carries its own "Print / Save as PDF" control.
//
//   Functions/Types:
//       func TestReportHasNoInlinePrintButton()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"net/http/httptest"
	"strings"
	"testing"

	"logbook/internal/config"
	"logbook/internal/store"
)

func TestReportHasNoInlinePrintButton(t *testing.T) {
	root := t.TempDir()
	cfg := config.Default()
	s := store.New(root)
	s.Units = cfg
	if err := s.Ensure(); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	dir, _, err := s.Create("2026-12-12", "Matroosberg", "G Leonard")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	srv := &Server{Store: s, Config: cfg}
	req := httptest.NewRequest("GET", "/report/"+dir, nil)
	w := httptest.NewRecorder()
	srv.handleReport(w, req)
	if w.Code != 200 {
		t.Fatalf("report status = %d: %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	for _, gone := range []string{"Print / Save as PDF", "report-print", "noprint"} {
		if strings.Contains(body, gone) {
			t.Errorf("report still carries the in-page print control %q", gone)
		}
	}
	if !strings.Contains(body, `class="report-head"`) {
		t.Error("report should still render its heading")
	}
}
