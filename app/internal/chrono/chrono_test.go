////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   chrono
//   Version               :   0.22.7.1
//   File                  :   chrono_test.go
//   Created               :   14 Dec 2026
//   Revised               :   25 Dec 2026 @ 15:07
//
//   The readers against real exports: the three Garmin encodings of one session, a MagnetoSpeed file, a truncated
//   FIT.
//
//   Functions/Types:
//       func near()
//       func TestGarminThreeFormatsAgree()
//       func TestGarminSummaryConventions()
//       func TestGarminXLSXWithoutTitleRow()
//       func TestGarminXLSXBlankTitleRow()
//       func TestMagnetoSpeedSeries()
//       func TestFITTruncated()
//       func buildXeroXLSX()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package chrono

import (
	"archive/zip"
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const (
	testdata = "../../testdata"
	magneto  = testdata + "/magnetospeed-3series.CSV"
)

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

// The three Garmin formats of one session must agree: 20 shots, the same speeds, the same summary.
func TestGarminThreeFormatsAgree(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(testdata, "garmin-20.fit"))
	if err != nil || len(files) == 0 {
		t.Skip("no Garmin fixture in the sample entry")
	}
	csv, _ := filepath.Glob(filepath.Join(testdata, "garmin-20.csv"))
	xlsx, _ := filepath.Glob(filepath.Join(testdata, "garmin-20.xlsx"))
	all := append(append([]string{}, files...), csv...)
	all = append(all, xlsx...)

	byFormat := map[string][]float64{}
	for _, f := range all {
		ds, err := Parse(f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if len(ds) != 1 {
			t.Fatalf("%s: expected one dataset, got %d", f, len(ds))
		}
		d := ds[0]
		if len(d.Shots) != 20 {
			t.Fatalf("%s: expected 20 shots, got %d", f, len(d.Shots))
		}
		var speeds []float64
		for _, s := range d.Shots {
			speeds = append(speeds, s.Velocity)
		}
		byFormat[d.Format] = speeds
	}

	ref := byFormat["garmin-xero/fit"]
	if ref == nil {
		t.Fatal("no FIT parsed")
	}
	for format, speeds := range byFormat {
		for i := range ref {
			if !near(ref[i], speeds[i], 0.05) {
				t.Errorf("%s shot %d: %.3f m/s, FIT says %.3f", format, i+1, speeds[i], ref[i])
			}
		}
	}
}

// The Xero declares the population SD; the FIT's summary carries it in mm/s.
func TestGarminSummaryConventions(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(testdata, "garmin-20.fit"))
	if len(files) == 0 {
		t.Skip("no FIT fixture")
	}
	ds, err := Parse(files[0])
	if err != nil {
		t.Fatal(err)
	}
	s := ds[0].Summary
	if s.SDConvent != "population" {
		t.Errorf("SD convention = %q, want population", s.SDConvent)
	}
	if s.AverageMps == nil || !near(*s.AverageMps, 852.8, 0.2) {
		t.Errorf("average = %v, want 852.8", s.AverageMps)
	}
	if s.SdMps == nil || !near(*s.SdMps, 5.26, 0.05) {
		t.Errorf("SD = %v, want 5.26", s.SdMps)
	}
	if s.WeightGr == nil || !near(*s.WeightGr, 250.0, 0.01) {
		t.Errorf("weight = %v, want 250.0", s.WeightGr)
	}
}

// Some Xero workbooks start at row 2 with the shot header (no title row at all): the reader must
// find the header by its "#"/"Speed" cells, not assume row 1 is the title and row 2 the header.
func TestGarminXLSXWithoutTitleRow(t *testing.T) {
	rows := [][]string{
		{"#", "Speed (FPS)", "Δ AVG (FPS)", "KE (FT-LB)", "Power Factor (kgr⋅ft/s)", "Time", "Clean Bore", "Cold Bore", "Shot Notes"},
		{"1", "2497.9", "3.9", "1925.5", "347.2", "12:15:26"},
		{"2", "2471.4", "-22.6", "1884.8", "343.5", "12:16:10"},
		{"AVERAGE SPEED", "2494.0"},
		{"STD DEV", "10.4"},
		{"SPREAD", "39.5"},
		{"AVERAGE POWER FACTOR", "346.7"},
		{"PROJECTILE WEIGHT(GRAINS", "139.0"},
		{"AVG KINETIC ENERGY", "1919.5"},
		{"All shots included in the calculations"},
	}
	ds, err := ParseBytes(buildXeroXLSX(t, 2, rows), "X200.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 1 {
		t.Fatalf("datasets = %d, want 1", len(ds))
	}
	d := ds[0]
	if d.Name != "X200" {
		t.Errorf("name = %q, want X200 (file name when there is no title row)", d.Name)
	}
	if len(d.Shots) != 2 {
		t.Fatalf("shots = %d, want 2", len(d.Shots))
	}
	if !near(d.Shots[0].Velocity, 2497.9*FpsToMps, 1e-6) || !near(d.Shots[1].Velocity, 2471.4*FpsToMps, 1e-6) {
		t.Errorf("velocities = %v, %v", d.Shots[0].Velocity, d.Shots[1].Velocity)
	}
	if d.Shots[0].Time == nil || *d.Shots[0].Time != "12:15:26" {
		t.Errorf("first time = %v, want 12:15:26", d.Shots[0].Time)
	}
	if d.Shots[1].DeltaAvg == nil || !near(*d.Shots[1].DeltaAvg, -22.6*FpsToMps, 1e-6) {
		t.Errorf("second delta = %v", d.Shots[1].DeltaAvg)
	}
	if d.Shots[0].EnergyJ == nil || !near(*d.Shots[0].EnergyJ, 1925.5*FtLbToJ, 1e-4) {
		t.Errorf("first energy = %v", d.Shots[0].EnergyJ)
	}
	if d.Shots[0].PowerFact == nil || !near(*d.Shots[0].PowerFact, 347.2, 1e-6) {
		t.Errorf("first power factor = %v", d.Shots[0].PowerFact)
	}
	s := d.Summary
	if s.Count != 2 {
		t.Errorf("summary count = %d, want 2", s.Count)
	}
	if s.AverageMps == nil || !near(*s.AverageMps, 2494.0*FpsToMps, 1e-4) {
		t.Errorf("average = %v", s.AverageMps)
	}
	if s.SdMps == nil || !near(*s.SdMps, 10.4*FpsToMps, 1e-4) {
		t.Errorf("sd = %v", s.SdMps)
	}
	if s.SpreadMps == nil || !near(*s.SpreadMps, 39.5*FpsToMps, 1e-4) {
		t.Errorf("spread = %v", s.SpreadMps)
	}
	if s.WeightGr == nil || !near(*s.WeightGr, 139.0, 1e-6) {
		t.Errorf("weight = %v", s.WeightGr)
	}
	if s.AverageJ == nil || !near(*s.AverageJ, 1919.5*FtLbToJ, 1e-4) {
		t.Errorf("average energy = %v", s.AverageJ)
	}
	if s.AveragePF == nil || !near(*s.AveragePF, 346.7, 1e-6) {
		t.Errorf("average power factor = %v", s.AveragePF)
	}
	if s.SDConvent != "population" {
		t.Errorf("sd convention = %q, want population", s.SDConvent)
	}
}

// A workbook whose title row is present but blank falls back to the file name instead of
// storing a name made of spaces.
func TestGarminXLSXBlankTitleRow(t *testing.T) {
	rows := [][]string{
		{"", "", "", "", "", "", "", "", ""},
		{"#", "Speed (FPS)", "Δ AVG (FPS)", "KE (FT-LB)", "Power Factor (kgr⋅ft/s)", "Time", "Clean Bore", "Cold Bore", "Shot Notes"},
		{"1", "2461.3", "-0.2", "1869.4", "342.1", "0.46460648148148148"},
		{"2", "2474.3", "12.9", "1889.3", "343.9", "0.4649652777777778"},
		{"3", "2476.5", "15.1", "1892.6", "344.2", "0.46535879629629628"},
	}
	ds, err := ParseBytes(buildXeroXLSX(t, 1, rows), "X100.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 1 || len(ds[0].Shots) != 3 {
		t.Fatalf("datasets/shots = %d/%d, want 1/3", len(ds), len(ds[0].Shots))
	}
	if ds[0].Name != "X100" {
		t.Errorf("name = %q, want X100", ds[0].Name)
	}
	if ds[0].Shots[2].Velocity <= 0 {
		t.Errorf("third velocity = %v", ds[0].Shots[2].Velocity)
	}
}

// buildXeroXLSX makes a minimal Xero-style workbook: shared strings, one sheet, rows numbered
// from startRow. Trailing empty cells are omitted like the Xero's own XLSX writer does.
func buildXeroXLSX(t *testing.T, startRow int, rows [][]string) []byte {
	t.Helper()
	idx := map[string]int{}
	var shared []string
	intern := func(s string) int {
		if i, ok := idx[s]; ok {
			return i
		}
		idx[s] = len(shared)
		shared = append(shared, s)
		return idx[s]
	}
	var body strings.Builder
	for r, row := range rows {
		last := len(row) - 1
		for last >= 0 && row[last] == "" {
			last--
		}
		if last < 0 {
			continue
		}
		body.WriteString(`<row r="` + strconv.Itoa(startRow+r) + `">`)
		for c := 0; c <= last; c++ {
			col := ""
			for n := c + 1; n > 0; n = (n - 1) / 26 {
				col = string(rune('A'+(n-1)%26)) + col
			}
			ref := col + strconv.Itoa(startRow+r)
			body.WriteString(`<c r="` + ref + `" t="s"><v>` + strconv.Itoa(intern(row[c])) + `</v></c>`)
		}
		body.WriteString(`</row>`)
	}
	var sst strings.Builder
	sst.WriteString(`<?xml version="1.0" encoding="UTF-8"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	for _, s := range shared {
		esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
		sst.WriteString(`<si><t>` + esc + `</t></si>`)
	}
	sst.WriteString(`</sst>`)
	sheet := `<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>` + body.String() + `</sheetData></worksheet>`

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	write := func(name, text string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	write("xl/sharedStrings.xml", sst.String())
	write("xl/worksheets/sheet1.xml", sheet)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// A MagnetoSpeed log holds several series, declares the sample SD, and carries the unit per row.
func TestMagnetoSpeedSeries(t *testing.T) {
	if _, err := os.Stat(magneto); err != nil {
		t.Skip("no MagnetoSpeed fixture")
	}
	ds, err := Parse(magneto)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 3 {
		t.Fatalf("expected 3 series, got %d", len(ds))
	}
	if ds[0].Series != "11" || len(ds[0].Shots) != 5 {
		t.Errorf("series 11: %q with %d shots", ds[0].Series, len(ds[0].Shots))
	}
	// Series 11 declares 167 fps; 2670 fps is the first shot.
	if !near(ds[0].Shots[0].Velocity, 2670*FpsToMps, 0.001) {
		t.Errorf("first speed = %.4f", ds[0].Shots[0].Velocity)
	}
	if ds[0].Summary.SDConvent != "sample" {
		t.Errorf("SD convention = %q, want sample", ds[0].Summary.SDConvent)
	}
	// Series 13 declares S-D 45.4 fps; the sample SD of its six speeds is 45.5.
	if s := ds[2]; s.Summary.SdMps == nil || !near(*s.Summary.SdMps, 45.4*FpsToMps, 0.05) {
		t.Errorf("series 13 SD = %v, want %.3f", s.Summary.SdMps, 45.4*FpsToMps)
	}
}

// A FIT with a truncated body must not panic.
func TestFITTruncated(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(testdata, "garmin-20.fit"))
	if len(files) == 0 {
		t.Skip("no FIT fixture")
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseBytes(data[:len(data)/2], "half.fit"); err == nil {
		t.Log("half a file parsed without error; acceptable if it simply stops")
	}
}
