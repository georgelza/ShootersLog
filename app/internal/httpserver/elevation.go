////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.22.7.1
//   File                  :   elevation.go
//   Created               :   26 Dec 2026
//   Revised               :   26 Dec 2026 @ 10:00
//
//   Elevation above sea level from a latitude/longitude: the Entry altitude lookup.
//
//   Functions/Types:
//       func elevationAt()
//       func (Server) handleElevation()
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
	"time"
)

// elevationEndpoint is Open-Meteo's free elevation API (no key; returns metres above sea level).
const elevationEndpoint = "https://api.open-meteo.com/v1/elevation"

// elevationAt asks the elevation endpoint for one coordinate pair and returns metres above sea
// level. It validates the coordinate ranges and the service's JSON response.
func elevationAt(ctx context.Context, client *http.Client, endpoint string, lat, lon float64) (float64, error) {
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return 0, fmt.Errorf("latitude/longitude out of range")
	}
	if endpoint == "" {
		endpoint = elevationEndpoint
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return 0, err
	}
	q := u.Query()
	q.Set("latitude", strconv.FormatFloat(lat, 'f', 6, 64))
	q.Set("longitude", strconv.FormatFloat(lon, 'f', 6, 64))
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return 0, err
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, err
	}
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("elevation service returned %s", resp.Status)
	}
	var out struct {
		Elevation []float64 `json:"elevation"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return 0, fmt.Errorf("elevation service reply: %v", err)
	}
	if len(out.Elevation) == 0 {
		return 0, fmt.Errorf("elevation service returned no result")
	}
	return out.Elevation[0], nil
}

// handleElevation serves GET /api/elevation?lat=<deg>&lon=<deg> with the elevation in metres.
func (s *Server) handleElevation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	lat, errLat := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
	lon, errLon := strconv.ParseFloat(r.URL.Query().Get("lon"), 64)
	if errLat != nil || errLon != nil || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		http.Error(w, "latitude and longitude are required and must be valid", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 10 * time.Second}
	elev, err := elevationAt(ctx, client, s.elevationURL, lat, lon)
	if err != nil {
		http.Error(w, "elevation lookup failed: "+err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, map[string]any{"elevation_m": elev, "source": "open-meteo"})
}
