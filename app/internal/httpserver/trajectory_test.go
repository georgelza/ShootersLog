////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.21.0
//   File                  :   trajectory_test.go
//   Created               :   15 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   The retained-velocity model: standard air, loss over distance, G1/G7 agreement.
//
//   Functions/Types:
//       func fptr()
//       func TestAirDensityStandardAtmosphere()
//       func TestSpeedAtTargetG7AndG1Agree()
//       func TestSpeedAtTargetNeedsBC()
//       func TestSpinRPM()
//       func TestFlightToDistanceTime()
//       func TestFlightToMachOne()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"math"
	"testing"

	"logbook/internal/model"
)

func fptr(v float64) *float64 { return &v }

func TestAirDensityStandardAtmosphere(t *testing.T) {
	rho := airDensity(15, 1013.25, 0)
	if math.Abs(rho-1.225) > 0.002 {
		t.Errorf("standard atmosphere density = %v kg/m³, want ~1.225", rho)
	}
	// warmer or lower-pressure air is thinner
	if airDensity(30, 1013.25, 0) >= rho || airDensity(15, 900, 0) >= rho {
		t.Errorf("expected thinner air at 30 °C or 900 hPa")
	}
}

func TestSpeedAtTargetG7AndG1Agree(t *testing.T) {
	c := conditionsFor(model.Conditions{})
	var g7, g1 float64 = 0.442, 0.878
	v := 807.5 // m/s (~2649 fps): 300 PRC 250 gr
	atG7 := speedAtTarget(v, 50, g7, "G7", c)
	atG1 := speedAtTarget(v, 50, g1, "G1", c)
	t.Logf("50 m: muzzle %.1f m/s -> G7 %.1f m/s, G1 %.1f m/s", v, atG7, atG1)
	if atG7 >= v || atG7 < 700 {
		t.Errorf("G7 retained velocity at 50 m = %v", atG7)
	}
	if math.Abs(atG7-atG1) > 8 {
		t.Errorf("G7 and G1 coefficients of the same bullet disagree: %.2f vs %.2f m/s", atG7, atG1)
	}
	// further is slower
	if at100 := speedAtTarget(v, 100, g7, "G7", c); at100 >= atG7 {
		t.Errorf("100 m (%.1f) should be slower than 50 m (%.1f)", at100, atG7)
	}
	// thinner air loses less speed
	thin := conditionsFor(model.Conditions{PressureHpa: fptr(850.0)})
	if atThin := speedAtTarget(v, 50, g7, "G7", thin); atThin <= atG7 {
		t.Errorf("lower pressure should retain more speed: %.2f vs %.2f", atThin, atG7)
	}
}

func TestSpeedAtTargetNeedsBC(t *testing.T) {
	if bc, m := chosenBC(nil); bc != 0 || m != "" {
		t.Errorf("no load should have no BC: %v %q", bc, m)
	}
	if bc, m := chosenBC(&model.LoadRef{}); bc != 0 || m != "" {
		t.Errorf("no BC fields should give nothing: %v %q", bc, m)
	}
	if bc, m := chosenBC(&model.LoadRef{G1BC: fptr(0.5)}); bc != 0.5 || m != "G1" {
		t.Errorf("G1 fallback = %v %q", bc, m)
	}
	if bc, m := chosenBC(&model.LoadRef{G1BC: fptr(0.5), G7BC: fptr(0.25)}); bc != 0.25 || m != "G7" {
		t.Errorf("G7 preferred when both present: %v %q", bc, m)
	}
}

// Muzzle spin: one turn per twist length, in revolutions per minute.
func TestSpinRPM(t *testing.T) {
	const v, twist = 807.5, 203.2 // m/s, mm (1:8 in)
	want := v * 60 / (twist / 1000)
	if got := spinRPM(v, twist); math.Abs(got-want) > 1e-6 {
		t.Errorf("spinRPM = %v, want %v", got, want)
	}
	if got := spinRPM(v, 0); got != 0 {
		t.Errorf("no twist should give no spin: %v", got)
	}
	if got := spinRPM(0, twist); got != 0 {
		t.Errorf("no velocity should give no spin: %v", got)
	}
}

// Flight time over distance grows with distance and lags the constant-speed time because drag
// slows the bullet; without a BC it is not derivable.
func TestFlightToDistanceTime(t *testing.T) {
	c := conditionsFor(model.Conditions{})
	const v, bc = 807.5, 0.442
	at50, t50 := flightToDistance(v, 50, bc, "G7", c)
	at100, t100 := flightToDistance(v, 100, bc, "G7", c)
	if !(t100 > t50 && t50 > 0) {
		t.Errorf("flight times should grow: 50 m %.4f s, 100 m %.4f s", t50, t100)
	}
	if at100 >= at50 || at50 >= v {
		t.Errorf("retained speeds should fall: 50 m %.1f, 100 m %.1f", at50, at100)
	}
	if t100 <= 100/v {
		t.Errorf("drag flight time %.4f s should exceed the vacuum time %.4f s", t100, 100/v)
	}
	if got, secs := flightToDistance(v, 100, 0, "G7", c); got != v || secs != 0 {
		t.Errorf("no BC should give constant speed and no time: %v %v", got, secs)
	}
}

// The supersonic → transonic boundary (Mach 1) is reached some distance from the muzzle, its
// time growing with that distance; denser air shortens the run.
func TestFlightToMachOne(t *testing.T) {
	c := conditionsFor(model.Conditions{})
	const v, bc = 807.5, 0.442
	dist, secs, ok := flightToMachOne(v, bc, "G7", c)
	if !ok || dist <= 100 || secs <= 0.1 {
		t.Fatalf("supersonic distance = %.1f m, %.3f s, ok=%v", dist, secs, ok)
	}
	if dist > 3000 || secs > 5 {
		t.Errorf("supersonic distance/time out of range: %.1f m, %.3f s", dist, secs)
	}
	if d, s, ok := flightToMachOne(300, bc, "G7", c); !ok || d != 0 || s != 0 {
		t.Errorf("subsonic muzzle should be at the boundary already: %v %v %v", d, s, ok)
	}
	if _, _, ok := flightToMachOne(v, 0, "G7", c); ok {
		t.Error("no BC must not produce a supersonic distance")
	}
	dense := conditionsFor(model.Conditions{PressureHpa: fptr(1100.0)})
	if dDense, _, ok := flightToMachOne(v, bc, "G7", dense); ok && dDense >= dist {
		t.Errorf("denser air should shorten the supersonic run: %.1f m vs %.1f m", dDense, dist)
	}
}
