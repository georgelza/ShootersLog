////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.21.0
//   File                  :   trajectory.go
//   Created               :   15 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   Retained velocity at the target from the G1/G7 drag function and the day's air.
//
//   Functions/Types:
//       type dragPoint struct
//       type trajConditions struct
//       func conditionsFor()
//       func airDensity()
//       func soundSpeedFPS()
//       func chosenBC()
//       func speedAtTarget()
//       func targetVelocity()
//       func dragDecel()
//       func dragCoefficient()
//       func interpolateCD()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"math"

	"logbook/internal/model"
)

type dragPoint struct {
	mach, cd float64
}

// trajConditions is the air the bullet flies through, reduced to the density relative to the
// standard atmosphere and the speed of sound at the day's temperature.
type trajConditions struct {
	densityRatio float64
	soundFPS     float64
}

const (
	ftPerM      = 3.280839895
	standardRho = 1.225 // kg/m³, ICAO sea-level standard atmosphere (15 °C, 1013.25 hPa, dry)
	// the point-mass drag coefficient for BC in lb/in² and v in ft/s: 0.08772 × standard air density
	// in slugs/ft³ (JBM's 2.08551e-4), with densityRatio applied separately for the day's air
	dragK = 2.08551e-4
)

// conditionsFor reads the day's conditions and turns them into the density ratio and sound speed.
// Missing conditions use the standard atmosphere: 15 °C, 1013.25 hPa, dry.
func conditionsFor(c model.Conditions) trajConditions {
	tempC, pressureHpa, humidity := 15.0, 1013.25, 0.0
	if c.TemperatureC != nil {
		tempC = *c.TemperatureC
	}
	if c.PressureHpa != nil {
		pressureHpa = *c.PressureHpa
	}
	if c.HumidityPct != nil {
		humidity = *c.HumidityPct
	}
	return trajConditions{
		densityRatio: airDensity(tempC, pressureHpa, humidity) / standardRho,
		soundFPS:     soundSpeedFPS(tempC),
	}
}

// airDensity is the moist-air density in kg/m³: p / (R · T_v), where T_v is the virtual temperature
// that accounts for the water vapour (Tetens saturation pressure).
func airDensity(tempC, pressureHpa, humidityPct float64) float64 {
	if pressureHpa <= 0 {
		pressureHpa = 1013.25
	}
	tK := tempC + 273.15
	if tK <= 0 {
		tK = 288.15
	}
	vapour := 0.0
	if humidityPct > 0 {
		es := 6.1078 * math.Pow(10, 7.5*tempC/(tempC+237.3))
		vapour = humidityPct / 100 * es
	}
	tv := tK
	if vapour > 0 && vapour < pressureHpa {
		tv = tK / (1 - 0.378*(vapour/pressureHpa))
	}
	return pressureHpa * 100 / (287.05 * tv)
}

// soundSpeedFPS is the speed of sound in ft/s at tempC, dry air (sqrt(γ·R·T)).
func soundSpeedFPS(tempC float64) float64 {
	tK := tempC + 273.15
	if tK <= 0 {
		tK = 288.15
	}
	return math.Sqrt(1.4*287.05*tK) * ftPerM
}

// chosenBC picks the ballistic coefficient to use: G7 when the load carries one (the modern
// boat-tail standard), otherwise G1. An absent/zero coefficient means the speed cannot be computed.
func chosenBC(l *model.LoadRef) (float64, string) {
	if l == nil {
		return 0, ""
	}
	if l.G7BC != nil && *l.G7BC > 0 {
		return *l.G7BC, "G7"
	}
	if l.G1BC != nil && *l.G1BC > 0 {
		return *l.G1BC, "G1"
	}
	return 0, ""
}

// flightToDistance integrates the G1/G7 drag function over distanceM metres and returns the
// retained velocity in m/s and the time of flight in seconds. It is the magnitude of velocity
// (the drop, wind and inclination do not change the drag distance materially at these ranges).
func flightToDistance(vMps, distanceM, bc float64, modelName string, c trajConditions) (float64, float64) {
	if distanceM <= 0 || vMps <= 0 || bc <= 0 || modelName == "" {
		return vMps, 0
	}
	targetFt := distanceM * ftPerM
	x, v, t := 0.0, vMps*ftPerM, 0.0
	const dt = 0.001 // s
	for x < targetFt && v > 1 {
		h := dt
		if v*h > targetFt-x {
			h = (targetFt - x) / v
			if h < 1e-9 {
				h = 1e-9
			}
		}
		a := func(vv float64) float64 { return -dragDecel(vv, bc, modelName, c) }
		k1x, k1v := v, a(v)
		k2x, k2v := v+0.5*h*k1v, a(v+0.5*h*k1v)
		k3x, k3v := v+0.5*h*k2v, a(v+0.5*h*k2v)
		k4x, k4v := v+h*k3v, a(v+h*k3v)
		x += h / 6 * (k1x + 2*k2x + 2*k3x + k4x)
		v += h / 6 * (k1v + 2*k2v + 2*k3v + k4v)
		t += h
		if x >= targetFt-1e-9 {
			break
		}
	}
	if v < 0 {
		v = 0
	}
	return v / ftPerM, t
}

// speedAtTarget is flightToDistance's retained velocity alone.
func speedAtTarget(vMps, distanceM, bc float64, modelName string, c trajConditions) float64 {
	v, _ := flightToDistance(vMps, distanceM, bc, modelName, c)
	return v
}

// spinRPM is the bullet's rotation rate at the muzzle: one turn per twistMm millimetres, so
// revolutions per minute = v(m/s) × 60 ÷ (twistMm/1000).
func spinRPM(vMps, twistMm float64) float64 {
	if vMps <= 0 || twistMm <= 0 {
		return 0
	}
	return vMps * 60 / (twistMm / 1000)
}

// flightToMachOne integrates the drag function from the muzzle until the bullet's speed falls to
// the local speed of sound (Mach 1, the supersonic → transonic boundary) and returns the distance
// in metres and the time in seconds. ok is false without a usable coefficient or when the bullet
// is already at/below Mach 1 at the muzzle (zero distance and time, ok true).
func flightToMachOne(vMps, bc float64, modelName string, c trajConditions) (distanceM, timeS float64, ok bool) {
	if vMps <= 0 || bc <= 0 || modelName == "" || c.soundFPS <= 0 {
		return 0, 0, false
	}
	soundMps := c.soundFPS / ftPerM
	if vMps <= soundMps {
		return 0, 0, true
	}
	x, v, t := 0.0, vMps*ftPerM, 0.0
	sound := c.soundFPS
	const dt = 0.001 // s
	for i := 0; i < 200000 && v > sound; i++ {
		h := dt
		a := func(vv float64) float64 { return -dragDecel(vv, bc, modelName, c) }
		k1x, k1v := v, a(v)
		k2x, k2v := v+0.5*h*k1v, a(v+0.5*h*k1v)
		k3x, k3v := v+0.5*h*k2v, a(v+0.5*h*k2v)
		k4x, k4v := v+h*k3v, a(v+h*k3v)
		xPrev, vPrev, tPrev := x, v, t
		x += h / 6 * (k1x + 2*k2x + 2*k3x + k4x)
		v += h / 6 * (k1v + 2*k2v + 2*k3v + k4v)
		t += h
		if v <= sound && vPrev > v {
			frac := (vPrev - sound) / (vPrev - v)
			if frac < 0 {
				frac = 0
			}
			if frac > 1 {
				frac = 1
			}
			return (xPrev + frac*(x-xPrev)) / ftPerM, tPrev + frac*h, true
		}
	}
	return x / ftPerM, t, v <= sound
}

// targetVelocity resolves a shot's speed at the page's distance: nil unless the load carries a
// usable G1/G7 coefficient and the page has a distance.
func targetVelocity(t model.Target, distanceM float64, vMps *float64, c trajConditions) (*float64, string) {
	if vMps == nil || distanceM <= 0 {
		return nil, ""
	}
	bc, modelName := chosenBC(t.Load)
	if bc <= 0 || modelName == "" {
		return nil, ""
	}
	out := speedAtTarget(*vMps, distanceM, bc, modelName, c)
	return &out, modelName
}

// dragDecel is the deceleration in ft/s² for a velocity in ft/s:
// dragK · densityRatio · CD(Mach)/BC · v².
func dragDecel(v, bc float64, modelName string, c trajConditions) float64 {
	if v <= 0 || bc <= 0 {
		return 0
	}
	sound := c.soundFPS
	if sound <= 0 {
		sound = 1116.4
	}
	cd := dragCoefficient(v/sound, modelName)
	return dragK * c.densityRatio * cd / bc * v * v
}

// dragCoefficient interpolates the Mach-CD table of the standard G1 or G7 projectile.
func dragCoefficient(mach float64, modelName string) float64 {
	if modelName == "G1" {
		return interpolateCD(g1Drag, mach)
	}
	return interpolateCD(g7Drag, mach)
}

func interpolateCD(table []dragPoint, mach float64) float64 {
	if len(table) == 0 {
		return 0
	}
	if mach <= table[0].mach {
		return table[0].cd
	}
	for i := 1; i < len(table); i++ {
		if mach <= table[i].mach {
			p0, p1 := table[i-1], table[i]
			t := (mach - p0.mach) / (p1.mach - p0.mach)
			return p0.cd + t*(p1.cd-p0.cd)
		}
	}
	return table[len(table)-1].cd
}

// g1Drag is the standard G1 projectile's CD against Mach number (BRL table, as distributed by JBM).
var g1Drag = []dragPoint{
	{0.00, 0.2629}, {0.05, 0.2558}, {0.10, 0.2487}, {0.15, 0.2413}, {0.20, 0.2344}, {0.25, 0.2278},
	{0.30, 0.2214}, {0.35, 0.2155}, {0.40, 0.2104}, {0.45, 0.2061}, {0.50, 0.2032}, {0.55, 0.2020},
	{0.60, 0.2034}, {0.70, 0.2165}, {0.725, 0.2230}, {0.75, 0.2313}, {0.775, 0.2417}, {0.80, 0.2546},
	{0.825, 0.2706}, {0.85, 0.2901}, {0.875, 0.3136}, {0.90, 0.3415}, {0.925, 0.3734}, {0.95, 0.4084},
	{0.975, 0.4448}, {1.00, 0.4805}, {1.025, 0.5136}, {1.05, 0.5427}, {1.075, 0.5677}, {1.10, 0.5883},
	{1.125, 0.6053}, {1.15, 0.6191}, {1.20, 0.6393}, {1.25, 0.6518}, {1.30, 0.6589}, {1.35, 0.6621},
	{1.40, 0.6625}, {1.45, 0.6607}, {1.50, 0.6573}, {1.55, 0.6528}, {1.60, 0.6474}, {1.65, 0.6413},
	{1.70, 0.6347}, {1.75, 0.6280}, {1.80, 0.6210}, {1.85, 0.6141}, {1.90, 0.6072}, {1.95, 0.6003},
	{2.00, 0.5934}, {2.05, 0.5867}, {2.10, 0.5804}, {2.15, 0.5743}, {2.20, 0.5685}, {2.25, 0.5630},
	{2.30, 0.5577}, {2.35, 0.5527}, {2.40, 0.5481}, {2.45, 0.5438}, {2.50, 0.5397}, {2.60, 0.5325},
	{2.70, 0.5264}, {2.80, 0.5211}, {2.90, 0.5168}, {3.00, 0.5133}, {3.10, 0.5105}, {3.20, 0.5084},
	{3.30, 0.5067}, {3.40, 0.5054}, {3.50, 0.5040}, {3.60, 0.5030}, {3.70, 0.5022}, {3.80, 0.5016},
	{3.90, 0.5010}, {4.00, 0.5006}, {4.20, 0.4998}, {4.40, 0.4995}, {4.60, 0.4992}, {4.80, 0.4990},
	{5.00, 0.4988},
}

// g7Drag is the standard G7 projectile's CD against Mach number.
var g7Drag = []dragPoint{
	{0.00, 0.1198}, {0.05, 0.1197}, {0.10, 0.1196}, {0.15, 0.1194}, {0.20, 0.1193}, {0.25, 0.1194},
	{0.30, 0.1194}, {0.35, 0.1194}, {0.40, 0.1193}, {0.45, 0.1193}, {0.50, 0.1194}, {0.55, 0.1193},
	{0.60, 0.1194}, {0.65, 0.1197}, {0.70, 0.1202}, {0.725, 0.1207}, {0.75, 0.1215}, {0.775, 0.1226},
	{0.80, 0.1242}, {0.825, 0.1266}, {0.85, 0.1306}, {0.875, 0.1368}, {0.90, 0.1464}, {0.925, 0.1660},
	{0.95, 0.2054}, {0.975, 0.2993}, {1.00, 0.3803}, {1.025, 0.4015}, {1.05, 0.4043}, {1.075, 0.4034},
	{1.10, 0.4014}, {1.125, 0.3987}, {1.15, 0.3955}, {1.20, 0.3884}, {1.25, 0.3810}, {1.30, 0.3732},
	{1.35, 0.3657}, {1.40, 0.3580}, {1.50, 0.3440}, {1.55, 0.3376}, {1.60, 0.3315}, {1.65, 0.3260},
	{1.70, 0.3209}, {1.75, 0.3160}, {1.80, 0.3117}, {1.85, 0.3078}, {1.90, 0.3042}, {1.95, 0.3010},
	{2.00, 0.2980}, {2.05, 0.2951}, {2.10, 0.2922}, {2.15, 0.2892}, {2.20, 0.2864}, {2.25, 0.2835},
	{2.30, 0.2807}, {2.35, 0.2779}, {2.40, 0.2752}, {2.45, 0.2725}, {2.50, 0.2697}, {2.55, 0.2670},
	{2.60, 0.2643}, {2.65, 0.2615}, {2.70, 0.2588}, {2.75, 0.2561}, {2.80, 0.2533}, {2.85, 0.2506},
	{2.90, 0.2479}, {2.95, 0.2451}, {3.00, 0.2424}, {3.10, 0.2368}, {3.20, 0.2313}, {3.30, 0.2258},
	{3.40, 0.2205}, {3.50, 0.2154}, {3.60, 0.2106}, {3.70, 0.2060}, {3.80, 0.2017}, {3.90, 0.1975},
	{4.00, 0.1935}, {4.20, 0.1861}, {4.40, 0.1793}, {4.60, 0.1730}, {4.80, 0.1672}, {5.00, 0.1618},
}
