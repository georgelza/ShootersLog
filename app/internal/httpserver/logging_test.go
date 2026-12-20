////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.21.0
//   File                  :   logging_test.go
//   Created               :   20 Dec 2026
//   Revised               :   20 Dec 2026 @ 14:00
//
//   The page's /api/log endpoint and changing the log level through /api/config at runtime.
//
//   Functions/Types:
//       func TestLogEndpointAndLevelChange()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"logbook/internal/config"
	"logbook/internal/logging"
	"logbook/internal/store"
)

func TestLogEndpointAndLevelChange(t *testing.T) {
	root := t.TempDir()
	cfg := config.Default()
	srv := &Server{Store: store.New(root), Config: cfg}
	logPath, err := logging.Open(root, "info")
	if err != nil {
		t.Fatal(err)
	}
	defer logging.Close()
	read := func() string {
		b, _ := os.ReadFile(logPath)
		return string(b)
	}
	postLog := func(level, message string) int {
		body, _ := json.Marshal(map[string]string{"level": level, "message": message})
		req := httptest.NewRequest("POST", "/api/log", bytes.NewReader(body))
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, req)
		return w.Code
	}
	if code := postLog("info", "clicked save"); code != 200 {
		t.Fatalf("/api/log info status = %d", code)
	}
	if out := read(); !strings.Contains(out, "INFO  ui: clicked save") {
		t.Errorf("info UI event not logged:\n%s", out)
	}
	if code := postLog("trace", "hidden trace"); code != 200 {
		t.Fatalf("/api/log trace status = %d", code)
	}
	if strings.Contains(read(), "hidden trace") {
		t.Errorf("trace UI event should be filtered at info level")
	}
	if code := postLog("bogus", "x"); code != 400 {
		t.Errorf("invalid log level status = %d, want 400", code)
	}

	// changing the level through Settings (/api/config PUT) applies immediately and logs the level
	cfg.LogLevel = "trace"
	body, _ := json.Marshal(cfg)
	req := httptest.NewRequest("PUT", "/api/config", bytes.NewReader(body))
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("PUT /api/config status = %d: %s", w.Code, w.Body.String())
	}
	var res struct {
		Config  config.Config `json:"config"`
		LogFile string        `json:"logFile"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Config.LogLevel != "trace" || res.LogFile != logPath {
		t.Errorf("config response = logLevel %q logFile %q", res.Config.LogLevel, res.LogFile)
	}
	if out := read(); !strings.Contains(out, "log level changed: info -> trace") ||
		!strings.Contains(out, "INFO  settings saved: log level info -> trace") {
		t.Errorf("level change not logged:\n%s", out)
	}
	if code := postLog("trace", "clicked button now visible"); code != 200 {
		t.Fatalf("/api/log trace status = %d", code)
	}
	if out := read(); !strings.Contains(out, "TRACE ui: clicked button now visible") {
		t.Errorf("trace UI event not logged after level change:\n%s", out)
	}
}
