////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.22.7.1
//   File                  :   weather.go
//   Created               :   26 Dec 2026
//   Revised               :   26 Dec 2026 @ 11:00
//
//   Public historical weather for entry Conditions: Open-Meteo archive with forecast fallback.
//
//   Functions/Types:
//       type weatherEndpoint struct
//       type weatherReading struct
//       func fetchWeather()
//       func fetchWeatherFrom()
//       func selectWeatherHour()
//       func convertWeatherUnits()
//       func parseClockMinutes()
//       func (Server) handleWeather()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	weatherArchiveEndpoint  = "https://archive-api.open-meteo.com/v1/archive"
	weatherForecastEndpoint = "https://api.open-meteo.com/v1/forecast"
)

type weatherEndpoint struct {
	url  string
	name string
}

// weatherReading is one hour of weather at a coordinate, in SI units for the Conditions card.
type weatherReading struct {
	Date          string   `json:"date"`
	Time          string   `json:"time"`
	Source        string   `json:"source"`
	TemperatureC  *float64 `json:"temperature_C,omitempty"`
	PressureHpa   *float64 `json:"airPressure_hpa,omitempty"`
	HumidityPct   *float64 `json:"humidity_percent,omitempty"`
	WindMps       *float64 `json:"wind_mps,omitempty"`
	WindDirDeg    *float64 `json:"wind_direction_deg,omitempty"`
	ElevationM    *float64 `json:"elevation_m,omitempty"`
	SelectedIndex int      `json:"-"`
}

// fetchWeather tries the historical archive first and falls back to the forecast endpoint (which
// also carries recent days), returning the hour nearest targetMin (minutes after midnight).
func fetchWeather(ctx context.Context, client *http.Client, endpoints []weatherEndpoint, lat, lon float64, date string, targetMin int) (weatherReading, error) {
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return weatherReading{}, fmt.Errorf("latitude/longitude out of range")
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return weatherReading{}, fmt.Errorf("date must be yyyy-mm-dd")
	}
	if targetMin < 0 || targetMin >= 24*60 {
		targetMin = 12 * 60
	}
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	var lastErr error
	for _, ep := range endpoints {
		if ep.url == "" {
			continue
		}
		r, err := fetchWeatherFrom(ctx, client, ep, lat, lon, date, targetMin)
		if err == nil {
			return r, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no weather service configured")
	}
	return weatherReading{}, lastErr
}

func fetchWeatherFrom(ctx context.Context, client *http.Client, ep weatherEndpoint, lat, lon float64, date string, targetMin int) (weatherReading, error) {
	u, err := url.Parse(ep.url)
	if err != nil {
		return weatherReading{}, err
	}
	q := u.Query()
	q.Set("latitude", strconv.FormatFloat(lat, 'f', 6, 64))
	q.Set("longitude", strconv.FormatFloat(lon, 'f', 6, 64))
	q.Set("start_date", date)
	q.Set("end_date", date)
	q.Set("hourly", "temperature_2m,relative_humidity_2m,surface_pressure,pressure_msl,wind_speed_10m,wind_direction_10m")
	q.Set("timezone", "auto")
	q.Set("wind_speed_unit", "ms")
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return weatherReading{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return weatherReading{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return weatherReading{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return weatherReading{}, fmt.Errorf("weather service returned %s", resp.Status)
	}
	var out struct {
		Elevation   *float64          `json:"elevation"`
		HourlyUnits map[string]string `json:"hourly_units"`
		Hourly      struct {
			Time            []string   `json:"time"`
			Temperature     []*float64 `json:"temperature_2m"`
			Humidity        []*float64 `json:"relative_humidity_2m"`
			SurfacePressure []*float64 `json:"surface_pressure"`
			PressureMSL     []*float64 `json:"pressure_msl"`
			WindSpeed       []*float64 `json:"wind_speed_10m"`
			WindDirection   []*float64 `json:"wind_direction_10m"`
		} `json:"hourly"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return weatherReading{}, fmt.Errorf("weather service reply: %v", err)
	}
	if len(out.Hourly.Time) == 0 {
		return weatherReading{}, fmt.Errorf("weather service returned no hourly data for %s", date)
	}
	idx := selectWeatherHour(out.Hourly.Time, targetMin)
	fp := func(v float64) *float64 { return &v }
	r := weatherReading{
		Date:          date,
		Time:          out.Hourly.Time[idx],
		Source:        ep.name,
		SelectedIndex: idx,
	}
	tU, pU, wU := out.HourlyUnits["temperature_2m"], out.HourlyUnits["surface_pressure"], out.HourlyUnits["wind_speed_10m"]
	if v := valueAt(out.Hourly.Temperature, idx); v != nil {
		r.TemperatureC = fp(convertWeatherTemp(*v, tU))
	}
	if v := valueAt(out.Hourly.SurfacePressure, idx); v != nil {
		r.PressureHpa = fp(convertWeatherPressure(*v, pU))
	} else if v := valueAt(out.Hourly.PressureMSL, idx); v != nil {
		r.PressureHpa = fp(convertWeatherPressure(*v, out.HourlyUnits["pressure_msl"]))
	}
	if v := valueAt(out.Hourly.Humidity, idx); v != nil {
		r.HumidityPct = fp(*v)
	}
	if v := valueAt(out.Hourly.WindSpeed, idx); v != nil {
		r.WindMps = fp(convertWeatherWind(*v, wU))
	}
	if v := valueAt(out.Hourly.WindDirection, idx); v != nil {
		r.WindDirDeg = fp(*v)
	}
	if out.Elevation != nil {
		r.ElevationM = fp(*out.Elevation)
	}
	return r, nil
}

func valueAt(vals []*float64, i int) *float64 {
	if i < 0 || i >= len(vals) {
		return nil
	}
	return vals[i]
}

// selectWeatherHour returns the index of the hourly reading closest to targetMin.
func selectWeatherHour(times []string, targetMin int) int {
	best, bestDiff := -1, 24*60+1
	for i, ts := range times {
		hm := ts
		if k := strings.IndexByte(ts, 'T'); k >= 0 {
			hm = ts[k+1:]
		}
		mins, ok := parseClockMinutes(hm)
		if !ok {
			continue
		}
		diff := mins - targetMin
		if diff < 0 {
			diff = -diff
		}
		if diff < bestDiff {
			best, bestDiff = i, diff
		}
	}
	if best < 0 {
		return 0
	}
	return best
}

func convertWeatherTemp(v float64, unit string) float64 {
	if strings.Contains(unit, "F") {
		return (v - 32) * 5 / 9
	}
	return v
}

func convertWeatherWind(v float64, unit string) float64 {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "km/h":
		return v / 3.6
	case "mp/h", "mph":
		return v * 0.44704
	case "kn":
		return v * 0.514444
	default:
		return v
	}
}

func convertWeatherPressure(v float64, unit string) float64 {
	if strings.EqualFold(strings.TrimSpace(unit), "pa") {
		return v / 100
	}
	return v
}

// parseClockMinutes reads HH:MM or HH:MM:SS into minutes after midnight.
func parseClockMinutes(s string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) < 2 {
		return 0, false
	}
	h, e1 := strconv.Atoi(parts[0])
	m, e2 := strconv.Atoi(parts[1])
	if e1 != nil || e2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

// handleWeather serves GET /api/weather?lat=&lon=&date=yyyy-mm-dd[&time=HH:MM] with the hour
// nearest time (default 12:00 local) from Open-Meteo's historical archive, falling back to the
// forecast endpoint for dates the archive does not cover yet.
func (s *Server) handleWeather(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	lat, errLat := strconv.ParseFloat(q.Get("lat"), 64)
	lon, errLon := strconv.ParseFloat(q.Get("lon"), 64)
	date := strings.TrimSpace(q.Get("date"))
	if errLat != nil || errLon != nil || lat < -90 || lat > 90 || lon < -180 || lon > 180 || date == "" {
		http.Error(w, "latitude, longitude and date are required and must be valid", http.StatusBadRequest)
		return
	}
	targetMin := 12 * 60
	if t := strings.TrimSpace(q.Get("time")); t != "" {
		m, ok := parseClockMinutes(t)
		if !ok {
			http.Error(w, "time must look like HH:MM", http.StatusBadRequest)
			return
		}
		targetMin = m
	}
	archive := s.weatherArchiveURL
	if archive == "" {
		archive = weatherArchiveEndpoint
	}
	forecast := s.weatherForecastURL
	if forecast == "" {
		forecast = weatherForecastEndpoint
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	res, err := fetchWeather(ctx, &http.Client{Timeout: 15 * time.Second}, []weatherEndpoint{
		{archive, "open-meteo/archive"},
		{forecast, "open-meteo/forecast"},
	}, lat, lon, date, targetMin)
	if err != nil {
		http.Error(w, "weather lookup failed: "+err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, res)
}
