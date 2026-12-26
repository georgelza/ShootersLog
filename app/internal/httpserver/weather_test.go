////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.22.7.1
//   File                  :   weather_test.go
//   Created               :   26 Dec 2026
//   Revised               :   26 Dec 2026 @ 11:00
//
//   Public weather lookup: hour selection, query, parsing and forecast fallback.
//
//   Functions/Types:
//       func TestWeatherLookup()
//       func TestWeatherLookupFallbackAndErrors()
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

const weatherSample = `{
  "elevation": 1023.0,
  "hourly_units": {"temperature_2m":"°C","relative_humidity_2m":"%","surface_pressure":"hPa","wind_speed_10m":"m/s","wind_direction_10m":"°"},
  "hourly": {
    "time": ["2026-12-25T00:00","2026-12-25T01:00","2026-12-25T02:00"],
    "temperature_2m": [16.6, 15.7, 13.9],
    "relative_humidity_2m": [85, 89, 96],
    "surface_pressure": [902.7, 902.1, 900.8],
    "wind_speed_10m": [1.2, 2.4, 3.1],
    "wind_direction_10m": [100, 110, 120]
  }
}`

func TestWeatherLookup(t *testing.T) {
	var gotQuery map[string]string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = map[string]string{}
		for k := range r.URL.Query() {
			gotQuery[k] = r.URL.Query().Get(k)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(weatherSample))
	}))
	defer ts.Close()
	srv := &Server{weatherArchiveURL: ts.URL}
	rec := httptest.NewRecorder()
	srv.handleWeather(rec, httptest.NewRequest(http.MethodGet, "/api/weather?lat=-33.44&lon=19.83&date=2026-12-25&time=01:20", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var out weatherReading
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Time != "2026-12-25T01:00" || out.Source != "open-meteo/archive" {
		t.Errorf("selected = %q from %q, want 01:00 archive", out.Time, out.Source)
	}
	if out.TemperatureC == nil || *out.TemperatureC != 15.7 || out.HumidityPct == nil || *out.HumidityPct != 89 {
		t.Errorf("temperature/humidity = %v/%v, want 15.7/89", out.TemperatureC, out.HumidityPct)
	}
	if out.PressureHpa == nil || *out.PressureHpa != 902.1 || out.WindMps == nil || *out.WindMps != 2.4 {
		t.Errorf("pressure/wind = %v/%v, want 902.1/2.4", out.PressureHpa, out.WindMps)
	}
	if out.WindDirDeg == nil || *out.WindDirDeg != 110 || out.ElevationM == nil || *out.ElevationM != 1023 {
		t.Errorf("wind direction/elevation = %v/%v", out.WindDirDeg, out.ElevationM)
	}
	for k, want := range map[string]string{
		"latitude": "-33.440000", "longitude": "19.830000", "start_date": "2026-12-25",
		"end_date": "2026-12-25", "timezone": "auto", "wind_speed_unit": "ms",
	} {
		if gotQuery[k] != want {
			t.Errorf("query %s = %q, want %q", k, gotQuery[k], want)
		}
	}
	if !strings.Contains(gotQuery["hourly"], "relative_humidity_2m") {
		t.Errorf("hourly query = %q", gotQuery["hourly"])
	}
}

func TestWeatherLookupFallbackAndErrors(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer bad.Close()
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(weatherSample))
	}))
	defer good.Close()
	srv := &Server{weatherArchiveURL: bad.URL, weatherForecastURL: good.URL}
	rec := httptest.NewRecorder()
	srv.handleWeather(rec, httptest.NewRequest(http.MethodGet, "/api/weather?lat=1&lon=2&date=2026-12-25", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("fallback status = %d (%s)", rec.Code, rec.Body.String())
	}
	var out weatherReading
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	// sample has only 00:00, 01:00, 02:00; 02:00 is nearest the default 12:00
	if out.Source != "open-meteo/forecast" || out.Time != "2026-12-25T02:00" {
		t.Errorf("fallback = %q at %q, want forecast at 02:00", out.Source, out.Time)
	}
	for _, q := range []string{"", "?lat=x&lon=1&date=2026-12-25", "?lat=91&lon=0&date=2026-12-25", "?lat=1&lon=2", "?lat=1&lon=2&date=2026-12-25&time=bad"} {
		rec := httptest.NewRecorder()
		srv.handleWeather(rec, httptest.NewRequest(http.MethodGet, "/api/weather"+q, nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%q: status = %d, want 400", q, rec.Code)
		}
	}
	srv2 := &Server{weatherArchiveURL: bad.URL, weatherForecastURL: bad.URL}
	rec = httptest.NewRecorder()
	srv2.handleWeather(rec, httptest.NewRequest(http.MethodGet, "/api/weather?lat=1&lon=2&date=2026-12-25", nil))
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "weather lookup failed") {
		t.Errorf("both failing: status = %d body=%q, want 502", rec.Code, rec.Body.String())
	}
}
