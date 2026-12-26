////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.22.7.1
//   File                  :   kestrel_test.go
//   Created               :   26 Dec 2026
//   Revised               :   26 Dec 2026 @ 12:00
//
//   Kestrel CSV files in the entry's kestrel/ folder: import, list, read, upload and remove.
//
//   Functions/Types:
//       func TestKestrelUploadReadDelete()
//       func TestKestrelRejectsBadCSV()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"logbook/internal/config"
	"logbook/internal/model"
	"logbook/internal/store"
)

const kestrelCSV = "Date & Time,Temperature (°F),Relative Humidity (%),Station Pressure (inHg),Wind Speed (mph),Wind Direction (deg)\n" +
	"25/12/2026 09:15:00,68.0,45.5,29.92,4.5,270\n" +
	"25/12/2026 09:20:00,69.8,44.0,29.90,5.0,275\n"

func kestrelTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	root := t.TempDir()
	s := store.New(root)
	cfg := config.Default()
	s.Units = cfg
	dir := "2026_entry"
	doc := &model.Document{Format: 1, App: "shooterslog test"}
	doc.Entry = model.Entry{ID: dir, Folder: dir, Date: "2026-12-25", Shooter: "Tester",
		Location: model.Location{Name: "Test Range"}, Datasets: []model.Dataset{}, Places: []model.ShotPlace{}}
	if err := s.Save(dir, doc); err != nil {
		t.Fatal(err)
	}
	return &Server{Store: s, Config: cfg}, dir
}

func TestKestrelUploadReadDelete(t *testing.T) {
	srv, dir := kestrelTestServer(t)
	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "KestrelLog.csv")
	if err := os.WriteFile(src, []byte(kestrelCSV), 0o644); err != nil {
		t.Fatal(err)
	}

	// import from a path chosen in the window's file panel
	body, _ := json.Marshal(map[string]string{"path": src})
	rec := httptest.NewRecorder()
	srv.handleKestrelPath(rec, httptest.NewRequest(http.MethodPost, "/api/kestrel-path/"+dir, bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("import status = %d (%s)", rec.Code, rec.Body.String())
	}
	var imported struct {
		Name string `json:"name"`
		Path string `json:"path"`
		Log  struct {
			Readings []struct {
				Date         string   `json:"date"`
				Time         string   `json:"time"`
				TemperatureC *float64 `json:"temperature_C"`
				HumidityPct  *float64 `json:"humidity_percent"`
				PressureHpa  *float64 `json:"airPressure_hpa"`
				WindMps      *float64 `json:"wind_mps"`
				WindDirDeg   *float64 `json:"wind_direction_deg"`
			} `json:"readings"`
		} `json:"log"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &imported); err != nil {
		t.Fatal(err)
	}
	if imported.Name != "KestrelLog.csv" || imported.Path != "kestrel/KestrelLog.csv" {
		t.Errorf("imported = %q %q", imported.Name, imported.Path)
	}
	if len(imported.Log.Readings) != 2 {
		t.Fatalf("readings = %d, want 2", len(imported.Log.Readings))
	}
	r := imported.Log.Readings[0]
	if r.Date != "2026-12-25" || r.Time != "09:15:00" || r.TemperatureC == nil || r.HumidityPct == nil ||
		r.PressureHpa == nil || r.WindMps == nil || r.WindDirDeg == nil {
		t.Errorf("first reading = %+v", r)
	}
	if _, err := os.Stat(filepath.Join(srv.Store.Root, "data", dir, "kestrel", "KestrelLog.csv")); err != nil {
		t.Errorf("file not stored in entry kestrel folder: %v", err)
	}

	// list
	rec = httptest.NewRecorder()
	srv.handleKestrelFiles(rec, httptest.NewRequest(http.MethodGet, "/api/kestrel-files/"+dir, nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "KestrelLog.csv") {
		t.Errorf("list = %d %s", rec.Code, rec.Body.String())
	}

	// read
	rec = httptest.NewRecorder()
	srv.handleKestrel(rec, httptest.NewRequest(http.MethodGet, "/api/kestrel/"+dir+"?name=KestrelLog.csv", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "temperature_C") {
		t.Errorf("read = %d %s", rec.Code, rec.Body.String())
	}

	// upload (multipart) a second file; a name clash gets a suffix
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "KestrelLog.csv")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write([]byte(kestrelCSV))
	_ = mw.Close()
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/kestrel/"+dir, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	srv.handleKestrel(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "KestrelLog_2.csv") {
		t.Errorf("upload = %d %s", rec.Code, rec.Body.String())
	}

	// delete both
	for _, name := range []string{"KestrelLog.csv", "KestrelLog_2.csv"} {
		rec = httptest.NewRecorder()
		srv.handleKestrelFile(rec, httptest.NewRequest(http.MethodDelete, "/api/kestrel-file/"+dir+"?name="+name, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("delete %s = %d %s", name, rec.Code, rec.Body.String())
		}
	}
	rec = httptest.NewRecorder()
	srv.handleKestrelFiles(rec, httptest.NewRequest(http.MethodGet, "/api/kestrel-files/"+dir, nil))
	var list struct {
		Files []store.FileInfo `json:"files"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Files) != 0 {
		t.Errorf("files after delete = %+v, want none", list.Files)
	}
}

func TestKestrelRejectsBadCSV(t *testing.T) {
	srv, dir := kestrelTestServer(t)
	body, _ := json.Marshal(map[string]string{"path": "/no/such/file.csv"})
	rec := httptest.NewRecorder()
	srv.handleKestrelPath(rec, httptest.NewRequest(http.MethodPost, "/api/kestrel-path/"+dir, bytes.NewReader(body)))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("missing path status = %d, want 400", rec.Code)
	}
	src := filepath.Join(t.TempDir(), "notes.csv")
	_ = os.WriteFile(src, []byte("not a kestrel log\n"), 0o644)
	body, _ = json.Marshal(map[string]string{"path": src})
	rec = httptest.NewRecorder()
	srv.handleKestrelPath(rec, httptest.NewRequest(http.MethodPost, "/api/kestrel-path/"+dir, bytes.NewReader(body)))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("bad csv status = %d, want 400", rec.Code)
	}
	files, _ := srv.kestrelFiles(dir, "kestrel")
	if len(files) != 0 {
		t.Errorf("bad csv should not be stored: %v", files)
	}
	rec = httptest.NewRecorder()
	srv.handleKestrel(rec, httptest.NewRequest(http.MethodGet, "/api/kestrel/"+dir+"?name=../logbook.json", nil))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("traversal status = %d, want 400", rec.Code)
	}
}

// Calypso and VORTEX logs live in their own entry folders and formats; the device parameter
// selects the folder and stored format.
func TestKestrelDeviceFolders(t *testing.T) {
	srv, dir := kestrelTestServer(t)
	srcDir := t.TempDir()
	calypsoCSV := "Date;Time;Wind Speed (m/s);Wind Direction (deg);Temperature (°C);Humidity (%);Pressure (hPa)\n25/12/2026;09:10:00;3.2;120;22.4;48;905.2\n"
	src := filepath.Join(srcDir, "Anemotracker.csv")
	if err := os.WriteFile(src, []byte(calypsoCSV), 0o644); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"path": src, "device": "calypso"})
	rec := httptest.NewRecorder()
	srv.handleKestrelPath(rec, httptest.NewRequest(http.MethodPost, "/api/kestrel-path/"+dir, bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("calypso import = %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Name   string `json:"name"`
		Path   string `json:"path"`
		Device string `json:"device"`
		Log    struct {
			Format   string `json:"format"`
			Readings []struct {
				PressureHpa *float64 `json:"airPressure_hpa"`
			} `json:"readings"`
		} `json:"log"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Device != "calypso" || out.Path != "calypso/Anemotracker.csv" || out.Log.Format != "calypso-anemotracker/csv" {
		t.Errorf("calypso import = %+v", out)
	}
	if _, err := os.Stat(filepath.Join(srv.Store.Root, "data", dir, "calypso", "Anemotracker.csv")); err != nil {
		t.Errorf("calypso file not in calypso/: %v", err)
	}
	rec = httptest.NewRecorder()
	srv.handleKestrelFiles(rec, httptest.NewRequest(http.MethodGet, "/api/kestrel-files/"+dir+"?device=calypso", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Anemotracker.csv") {
		t.Errorf("calypso list = %d %s", rec.Code, rec.Body.String())
	}
	// kestrel list stays separate
	rec = httptest.NewRecorder()
	srv.handleKestrelFiles(rec, httptest.NewRequest(http.MethodGet, "/api/kestrel-files/"+dir, nil))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "Anemotracker.csv") {
		t.Errorf("kestrel list leaked calypso file: %s", rec.Body.String())
	}
}
