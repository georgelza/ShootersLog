////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.22.7.1
//   File                  :   elevation_test.go
//   Created               :   26 Dec 2026
//   Revised               :   26 Dec 2026 @ 10:00
//
//   The elevation lookup: query validation, the service call and its response.
//
//   Functions/Types:
//       func TestElevationLookup()
//       func TestElevationLookupErrors()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestElevationLookup(t *testing.T) {
	var gotLat, gotLon string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotLat = r.URL.Query().Get("latitude")
		gotLon = r.URL.Query().Get("longitude")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"elevation":[1234.5]}`))
	}))
	defer ts.Close()
	srv := &Server{elevationURL: ts.URL}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/elevation?lat=-33.44&lon=19.83", nil)
	srv.handleElevation(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var out struct {
		ElevationM float64 `json:"elevation_m"`
		Source     string  `json:"source"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.ElevationM != 1234.5 || out.Source != "open-meteo" {
		t.Errorf("reply = %+v, want 1234.5 from open-meteo", out)
	}
	if gotLat != "-33.440000" || gotLon != "19.830000" {
		t.Errorf("query = %q,%q", gotLat, gotLon)
	}
}

func TestElevationLookupErrors(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer bad.Close()
	srv := &Server{elevationURL: bad.URL}
	for _, q := range []string{"", "?lat=x&lon=1", "?lat=91&lon=0", "?lat=0&lon=181"} {
		rec := httptest.NewRecorder()
		srv.handleElevation(rec, httptest.NewRequest(http.MethodGet, "/api/elevation"+q, nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%q: status = %d, want 400", q, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	srv.handleElevation(rec, httptest.NewRequest(http.MethodGet, "/api/elevation?lat=1&lon=2", nil))
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "elevation lookup failed") {
		t.Errorf("upstream failure: status = %d body=%q, want 502", rec.Code, rec.Body.String())
	}
}
