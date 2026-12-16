////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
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
