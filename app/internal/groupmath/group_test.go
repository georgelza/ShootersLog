////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   groupmath
//   Version               :   0.21.0
//   File                  :   group_test.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   The statistics against fixed vectors and against the devices' own summaries.
//
//   Functions/Types:
//       func near()
//       func TestAnglesAgainstTheReferenceSheet()
//       func TestESIsTheLongestPair()
//       func TestMeanRadiusAndSigma()
//       func TestSDConventions()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package groupmath

import (
	"math"
	"testing"
)

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

// The acceptance numbers of §8.2: a POI of (−30.2, −12.9) mm at 100 m is ATZ "U 0.44 R 1.04" MOA
// and "U 0.51 R 1.19" inch, and a 27.97 mm group is 0.962 MOA.
func TestAnglesAgainstTheReferenceSheet(t *testing.T) {
	// One hole at the reference POI: the group is zero, the offset is the whole story.
	st := Compute([]Point{{X: -30.2, Y: -12.9}}, 100)
	if !near(st.POIY, -12.9, 1e-9) || !near(st.POIX, -30.2, 1e-9) {
		t.Fatalf("POI = (%v, %v)", st.POIX, st.POIY)
	}
	if !near(st.ATZUpMoa, 0.4435, 0.002) {
		t.Errorf("ATZ up = %.4f MOA, want 0.4435", st.ATZUpMoa)
	}
	if !near(st.ATZRightMoa, 1.0383, 0.002) {
		t.Errorf("ATZ right = %.4f MOA, want 1.0383", st.ATZRightMoa)
	}
	if !near(st.ATZUpIn, 0.508, 0.002) {
		t.Errorf("ATZ up = %.4f in, want 0.508", st.ATZUpIn)
	}
	if !near(st.ATZRightIn, 1.189, 0.002) {
		t.Errorf("ATZ right = %.4f in, want 1.189", st.ATZRightIn)
	}
	// A group of 27.97 mm at 100 m is 0.962 MOA.
	g := Compute([]Point{{X: -13.985, Y: 0}, {X: 13.985, Y: 0}}, 100)
	if !near(g.ESmm, 27.97, 1e-6) {
		t.Fatalf("ES = %v", g.ESmm)
	}
	if !near(g.GroupMoa, 0.9616, 0.001) {
		t.Errorf("group = %.4f MOA, want 0.9616", g.GroupMoa)
	}
}

// ES is the longest pair of centres, not the bounding-box diagonal: the 200 m sheet proves it
// (their group 34.21 mm against a box diagonal of 42.76 mm).
func TestESIsTheLongestPair(t *testing.T) {
	// A box 26.87 x 33.26 with holes near — but not at — two opposite corners.
	pts := []Point{{X: 0, Y: 0}, {X: 26.87, Y: 10}, {X: 5, Y: 33.26}, {X: 26.0, Y: 0}}
	st := Compute(pts, 100)
	diag := math.Hypot(26.87-0, 33.26-0)
	if st.Wmm != 26.87 || st.Hmm != 33.26 {
		t.Fatalf("box = %.2f x %.2f, want 26.87 x 33.26", st.Wmm, st.Hmm)
	}
	if near(st.ESmm, diag, 1e-9) {
		t.Errorf("ES equals the box diagonal (%.2f); it must be the longest pair", diag)
	}
	var want float64
	for i := range pts {
		for j := i + 1; j < len(pts); j++ {
			if d := math.Hypot(pts[i].X-pts[j].X, pts[i].Y-pts[j].Y); d > want {
				want = d
			}
		}
	}
	if !near(st.ESmm, want, 1e-9) {
		t.Errorf("ES = %.3f, want %.3f (the longest pair)", st.ESmm, want)
	}
	if st.ESmm > diag {
		t.Errorf("ES %.2f exceeds the diagonal %.2f", st.ESmm, diag)
	}
}

// Mean radius and sigma are the sample estimators, as the measurements tab uses.
func TestMeanRadiusAndSigma(t *testing.T) {
	pts := []Point{{X: 0, Y: 0}, {X: 10, Y: 0}}
	st := Compute(pts, 100)
	if !near(st.MRmm, 5, 1e-9) {
		t.Errorf("MR = %v, want 5", st.MRmm)
	}
	if !near(st.SigmaX, 7.0711, 1e-4) {
		t.Errorf("sigma = %v, want 7.0711", st.SigmaX)
	}
}

// The Garmin five of §8.3: sample SD 7.40 fps, population 6.62 fps.
func TestSDConventions(t *testing.T) {
	fps := []float64{2632.9, 2637.3, 2642.1, 2645.2, 2652.2}
	v := make([]float64, len(fps))
	for i, f := range fps {
		v[i] = f * 0.3048
	}
	s := Velocities(v)
	if s.SD == nil || !near(*s.SD/0.3048, 7.40, 0.01) {
		t.Errorf("sample SD = %v fps, want 7.40", s.SD)
	}
	if s.SDPop == nil || !near(*s.SDPop/0.3048, 6.62, 0.01) {
		t.Errorf("population SD = %v fps, want 6.62", s.SDPop)
	}
	if s.Average == nil || !near(*s.Average/0.3048, 2641.94, 0.01) {
		t.Errorf("average = %v fps", s.Average)
	}
}
