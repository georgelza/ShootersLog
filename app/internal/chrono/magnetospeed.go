////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   chrono
//   Version               :   0.21.0
//   File                  :   magnetospeed.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   The MagnetoSpeed CSV reader: one series per string in the file.
//
//   Functions/Types:
//       func parseMagnetoSpeed()
//       func convert()
//       func isNumber()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package chrono

import (
	"strings"

	"logbook/internal/model"
)

// parseMagnetoSpeed reads the MagnetoSpeed log: blocks of
//
//	Series,11, Shots:, 5
//	Min,2274, Max,2670
//	Avg,2534 ,S-D, 167
//	ES , 396
//	(blank)
//	Series,Shot,Speed
//	11, 1, 2670, ft/s
//	----,----,----,----
//
// One file holds several series, so it yields one dataset per series. The unit is in each row.
func parseMagnetoSpeed(data []byte, name string) ([]model.Dataset, error) {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(text, "\n")

	var out []model.Dataset
	var cur *model.Dataset
	unit := "ft/s"

	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "----") {
			continue
		}
		fields := trimAll(splitCSV(line))

		switch {
		case len(fields) >= 4 && strings.EqualFold(fields[0], "Series") &&
			strings.EqualFold(strings.TrimSpace(fields[2]), "Shots:"):
			// Series,11, Shots:, 5
			ds := model.Dataset{
				Format: "magnetospeed/csv",
				Name:   "Series " + strings.TrimSpace(fields[1]),
				Series: strings.TrimSpace(fields[1]),
			}
			out = append(out, ds)
			cur = &out[len(out)-1]
			continue

		case len(fields) >= 4 && strings.EqualFold(fields[0], "Min"):
			if cur != nil {
				if v, ok := atof(fields[1]); ok {
					_ = v // min is implied by the shots; kept out of the summary shape
				}
			}
			continue

		case len(fields) >= 4 && strings.EqualFold(fields[0], "Avg"):
			if cur != nil {
				if v, ok := atof(fields[1]); ok {
					cur.Summary.AverageMps = f(convert(v, unit))
				}
				if v, ok := atof(fields[3]); ok {
					cur.Summary.SdMps = f(convert(v, unit))
					cur.Summary.SDConvent = "sample" // MagnetoSpeed reports the sample SD
				}
			}
			continue

		case len(fields) >= 2 && strings.EqualFold(fields[0], "ES"):
			if cur != nil {
				if v, ok := atof(fields[1]); ok {
					cur.Summary.SpreadMps = f(convert(v, unit))
				}
			}
			continue
		}

		// A shot row: series, shot, speed, unit
		if cur == nil || len(fields) < 3 || !isNumber(fields[0]) {
			continue
		}
		if len(fields) >= 4 {
			unit = strings.ToLower(fields[3])
		}
		v, ok := atof(fields[2])
		if !ok {
			continue
		}
		cur.Shots = append(cur.Shots, model.ChronoShot{N: len(cur.Shots) + 1, Velocity: convert(v, unit)})
	}

	for i := range out {
		out[i].Summary.Count = len(out[i].Shots)
		if out[i].Name == "" {
			out[i].Name = strings.TrimSuffix(name, ".CSV")
		}
		if out[i].Summary.SDConvent == "" {
			out[i].Summary.SDConvent = "sample"
		}
	}
	if len(out) == 0 {
		return nil, errf("magnetospeed: no series found")
	}
	return out, nil
}

func convert(v float64, unit string) float64 {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "ft/s", "fps":
		return v * FpsToMps
	default:
		return v // m/s
	}
}

func isNumber(s string) bool {
	_, ok := atof(s)
	return ok
}
