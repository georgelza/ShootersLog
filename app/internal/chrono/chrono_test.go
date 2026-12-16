////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   chrono
//   Version               :   0.21.0
//   File                  :   chrono_test.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   The readers against real exports: the three Garmin encodings of one session, a MagnetoSpeed file, a truncated
//   FIT.
//
//   Functions/Types:
//       func near()
//       func TestGarminThreeFormatsAgree()
//       func TestGarminSummaryConventions()
//       func TestMagnetoSpeedSeries()
//       func TestFITTruncated()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package chrono

import (
	"math"
	"os"
	"path/filepath"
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
