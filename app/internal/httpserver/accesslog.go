////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.21.0
//   File                  :   accesslog.go
//   Created               :   20 Dec 2026
//   Revised               :   20 Dec 2026 @ 13:45
//
//   HTTP access logging for the interaction log: every request at debug/trace, mutations at info,
//   failed responses at error; /api/log is written by its handler so its own request is not logged
//   twice.
//
//   Functions/Types:
//       type logResponseWriter struct
//       func withLogging()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"logbook/internal/logging"
)

type logResponseWriter struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (w *logResponseWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *logResponseWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(p)
	w.bytes += int64(n)
	return n, err
}

// Unwrap lets http.ResponseController reach the wrapped writer (flushing, streaming).
func (w *logResponseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// withLogging wraps the mux with the interaction log. Reads are debug details; mutations are user
// actions at info (the autosave PUT of one entry is detail, not an action); failed responses are
// errors. The trace level records the full request URI and body length before the handler runs.
func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/log" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		if r.URL.RawQuery != "" {
			logging.Tracef("http request: %s %s?%s content-length=%d", r.Method, r.URL.Path, r.URL.RawQuery, r.ContentLength)
		} else {
			logging.Tracef("http request: %s %s content-length=%d", r.Method, r.URL.Path, r.ContentLength)
		}
		rec := &logResponseWriter{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		if rec.status == 0 {
			rec.status = http.StatusOK
		}
		dur := time.Since(start).Round(time.Microsecond)
		msg := fmt.Sprintf("%s %s -> %d (%s, %d bytes)", r.Method, r.URL.Path, rec.status, dur, rec.bytes)
		switch {
		case rec.status >= 400:
			logging.Errorf("http %s", msg)
		case r.Method != http.MethodGet && r.Method != http.MethodHead:
			if r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/api/entry/") {
				logging.Debugf("http %s", msg) // autosave
			} else {
				logging.Infof("http %s", msg)
			}
		default:
			logging.Debugf("http %s", msg)
		}
	})
}
