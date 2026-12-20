////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   groupmath
//   Version               :   0.21.0
//   File                  :   group.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   The geometry: extreme spread, width and height, mean radius, point of impact, adjustment to zero, CEP, and the
//   session's speeds.
//
//   Functions/Types:
//       type Stats struct
//       type Point struct
//       func MoaPerMmAt()
//       func Compute()
//       type Session struct
//       func Velocities()
//       func ElevationOnVelocity()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

// Package groupmath is the geometry: where the holes are, how big the group is, and what to dial.
// Millimetres in a target's frame, x right, y up, origin at that target's point of aim.
package groupmath

import "math"

const (
	Author    = "George Leonard"
	Email     = "georgelza@gmail.com"
	Version   = "0.21.0"
	Copyright = "Copyright 2026, - G Leonard"
)

// Stats is what the card, the report and the overlay print for one target.
type Stats struct {
	Count  int     `json:"count"`
	ESmm   float64 `json:"es_mm"` // longest pair of centres
	Wmm    float64 `json:"width_mm"`
	Hmm    float64 `json:"height_mm"`
	MRmm   float64 `json:"mr_mm"`
	POIX   float64 `json:"poi_x_mm"` // signed, +x right
	POIY   float64 `json:"poi_y_mm"` // signed, +y high
	SigmaX float64 `json:"sigma_x_mm"`
	SigmaY float64 `json:"sigma_y_mm"`
	CEPmm  float64 `json:"cep_mm"`

	GroupMoa float64 `json:"group_moa"`
	GroupMil float64 `json:"group_mil"`
	POIMoa   float64 `json:"poi_moa"`
	POIMil   float64 `json:"poi_mil"`

	// ATZ is the correction to dial: the opposite of the POI, magnitude plus a direction word.
	ATZUpMoa    float64 `json:"atz_up_moa,omitempty"`
	ATZRightMoa float64 `json:"atz_right_moa,omitempty"`
	ATZUpMil    float64 `json:"atz_up_mil,omitempty"`
	ATZRightMil float64 `json:"atz_right_mil,omitempty"`
	ATZUpIn     float64 `json:"atz_up_in,omitempty"`
	ATZRightIn  float64 `json:"atz_right_in,omitempty"`
	ATZUpCm     float64 `json:"atz_up_cm,omitempty"`
	ATZRightCm  float64 `json:"atz_right_cm,omitempty"`
}

// Point is a hole in millimetres from the aim.
type Point struct{ X, Y float64 }

// MoaPerMmAt is the angle of one millimetre at a distance, in minutes of arc.
func MoaPerMmAt(distanceM float64) float64 {
	if distanceM <= 0 {
		return 0
	}
	return math.Atan(0.001/distanceM) * 180 / math.Pi * 60 // 1 mm at that distance
}

// Compute returns the statistics of one target. Ignored holes are excluded.
func Compute(pts []Point, distanceM float64) Stats {
	var st Stats
	kept := make([]Point, 0, len(pts))
	for _, p := range pts {
		kept = append(kept, p)
	}
	n := len(kept)
	st.Count = n
	if n == 0 {
		return st
	}

	var sx, sy float64
	for _, p := range kept {
		sx += p.X
		sy += p.Y
	}
	cx, cy := sx/float64(n), sy/float64(n)
	st.POIX, st.POIY = cx, cy

	minX, maxX := kept[0].X, kept[0].X
	minY, maxY := kept[0].Y, kept[0].Y
	for _, p := range kept {
		minX, maxX = math.Min(minX, p.X), math.Max(maxX, p.X)
		minY, maxY = math.Min(minY, p.Y), math.Max(maxY, p.Y)
	}
	st.Wmm, st.Hmm = maxX-minX, maxY-minY

	// ES: the longest pair of centres, which is not the box diagonal.
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			d := math.Hypot(kept[i].X-kept[j].X, kept[i].Y-kept[j].Y)
			if d > st.ESmm {
				st.ESmm = d
			}
		}
	}

	var mr, vx, vy float64
	for _, p := range kept {
		mr += math.Hypot(p.X-cx, p.Y-cy)
		vx += (p.X - cx) * (p.X - cx)
		vy += (p.Y - cy) * (p.Y - cy)
	}
	st.MRmm = mr / float64(n)
	if n > 1 {
		st.SigmaX = math.Sqrt(vx / float64(n-1))
		st.SigmaY = math.Sqrt(vy / float64(n-1))
	}
	// Rayleigh CEP from the mean of the two sigmas: 0.5887 * (sx + sy).
	st.CEPmm = 0.5887 * (st.SigmaX + st.SigmaY)

	mmPerMoa := MoaPerMmAt(distanceM) // mm of angle per MOA at this distance -> mm * MoaPerMm
	if mmPerMoa > 0 {
		st.GroupMoa = st.ESmm * mmPerMoa
		st.POIMoa = math.Hypot(st.POIX, st.POIY) * mmPerMoa
	}
	if distanceM > 0 {
		st.POIMil = math.Hypot(st.POIX, st.POIY) / distanceM
		st.GroupMil = st.ESmm / distanceM
	}

	// ATZ is the opposite of the POI, split into its two axes and expressed in every unit the
	// settings offer, so the UI picks one without recomputing anything.
	if st.POIY < 0 {
		st.ATZUpMoa = -st.POIY * mmPerMoa
		st.ATZUpIn = -st.POIY / 25.4
		st.ATZUpCm = -st.POIY / 10
		if distanceM > 0 {
			st.ATZUpMil = -st.POIY / distanceM
		}
	}
	if st.POIX < 0 {
		st.ATZRightMoa = -st.POIX * mmPerMoa
		st.ATZRightIn = -st.POIX / 25.4
		st.ATZRightCm = -st.POIX / 10
		if distanceM > 0 {
			st.ATZRightMil = -st.POIX / distanceM
		}
	}
	return st
}

// Session is the chronograph side: over the speeds a target actually uses.
type Session struct {
	Count   int      `json:"count"`
	Average *float64 `json:"average_mps,omitempty"`
	SD      *float64 `json:"sd_mps,omitempty"` // sample (n-1)
	SDPop   *float64 `json:"sd_population_mps,omitempty"`
	Spread  *float64 `json:"spread_mps,omitempty"`
	Slope   *float64 `json:"velocity_slope_mm_per_ms,omitempty"`
	R2      *float64 `json:"velocity_r2,omitempty"`
}

// Velocities computes the session statistics over the given speeds (m/s).
func Velocities(v []float64) Session {
	var s Session
	s.Count = len(v)
	if len(v) == 0 {
		return s
	}
	var sum float64
	min, max := v[0], v[0]
	for _, x := range v {
		sum += x
		min, max = math.Min(min, x), math.Max(max, x)
	}
	avg := sum / float64(len(v))
	spread := max - min
	s.Average, s.Spread = &avg, &spread
	if len(v) > 1 {
		var ss float64
		for _, x := range v {
			ss += (x - avg) * (x - avg)
		}
		sd := math.Sqrt(ss / float64(len(v)-1))
		sdp := math.Sqrt(ss / float64(len(v)))
		s.SD, s.SDPop = &sd, &sdp
	}
	return s
}

// ElevationOnVelocity is the least-squares slope of y (mm) against speed (m/s), and r².
// Returned only when there is enough data to mean anything.
func ElevationOnVelocity(v []float64, y []float64) (slope, r2 float64, ok bool) {
	n := len(v)
	if n < 5 || n != len(y) {
		return 0, 0, false
	}
	var sv, sy float64
	for i := 0; i < n; i++ {
		sv += v[i]
		sy += y[i]
	}
	mv, my := sv/float64(n), sy/float64(n)
	var sxy, sxx, syy float64
	for i := 0; i < n; i++ {
		sxy += (v[i] - mv) * (y[i] - my)
		sxx += (v[i] - mv) * (v[i] - mv)
		syy += (y[i] - my) * (y[i] - my)
	}
	if sxx == 0 || syy == 0 {
		return 0, 0, false
	}
	slope = sxy / sxx
	r2 = sxy * sxy / (sxx * syy)
	return slope, r2, true
}
