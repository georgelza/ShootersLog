////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   chrono
//   Version               :   0.21.0
//   File                  :   labradar.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   The Labradar CSV reader: the report export, one series.
//
//   Functions/Types:
//       func parseLabradar()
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

// parseLabradar reads the Labradar report: semicolon-delimited, a `sep=;` first line, a preamble of
// key;value lines, then a table. Columns are matched by name, because firmware generations differ.
func parseLabradar(data []byte, name string) ([]model.Dataset, error) {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(text, "\n")

	ds := model.Dataset{Format: "labradar/csv", Name: strings.TrimSuffix(name, ".csv")}
	var header []string
	shotCol, speedCol, timeCol := -1, -1, -1
	unit := "fps"

	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(strings.ToLower(line), "sep=") {
			continue
		}
		fields := trimAll(strings.Split(line, ";"))

		if header == nil {
			lower := strings.ToLower(line)
			if strings.Contains(lower, "shot") && (strings.Contains(lower, "v0") || strings.Contains(lower, "vel")) {
				header = fields
				for j, h := range fields {
					k := strings.ToLower(h)
					switch {
					case strings.Contains(k, "shot"):
						shotCol = j
					case strings.Contains(k, "v0"), strings.Contains(k, "velocity"), strings.Contains(k, "vel"):
						if speedCol < 0 {
							speedCol = j
						}
					case strings.Contains(k, "time"):
						timeCol = j
					}
					if strings.Contains(k, "m/s") || strings.Contains(k, "mps") {
						unit = "mps"
					}
				}
				continue
			}
			// Preamble: Series No, Device ID, Projectile Weight...
			if len(fields) >= 2 {
				switch strings.ToLower(fields[0]) {
				case "series no":
					ds.Series = strings.TrimSpace(fields[1])
				case "projectile weight":
					if v, ok := atof(fields[1]); ok {
						ds.Summary.WeightGr = f(v)
					}
				case "date":
					ds.Summary.Note = strings.TrimSpace(fields[1])
				}
			}
			continue
		}

		if shotCol < 0 || shotCol >= len(fields) {
			continue
		}
		if _, ok := atof(fields[shotCol]); !ok {
			// Summary rows (Average, SD, ES) have a label in the first column.
			if len(fields) >= 2 {
				label := strings.ToLower(fields[0])
				if v, ok := atof(fields[1]); ok {
					switch {
					case strings.Contains(label, "average"):
						ds.Summary.AverageMps = f(convert(v, unit))
					case strings.Contains(label, "sd"), strings.Contains(label, "std"):
						ds.Summary.SdMps = f(convert(v, unit))
					case strings.Contains(label, "spread"), strings.Contains(label, "es"):
						ds.Summary.SpreadMps = f(convert(v, unit))
					}
				}
			}
			continue
		}
		if speedCol < 0 || speedCol >= len(fields) {
			continue
		}
		v, ok := atof(fields[speedCol])
		if !ok {
			continue
		}
		shot := model.ChronoShot{N: len(ds.Shots) + 1, Velocity: convert(v, unit)}
		if timeCol >= 0 && timeCol < len(fields) {
			shot.Time = parseClock(fields[timeCol])
		}
		ds.Shots = append(ds.Shots, shot)
	}

	if len(ds.Shots) == 0 {
		return nil, errf("labradar: no shots found")
	}
	ds.Summary.Count = len(ds.Shots)
	if ds.Summary.SDConvent == "" {
		ds.Summary.SDConvent = "device" // unverified until a real file shows which
	}
	return []model.Dataset{ds}, nil
}
