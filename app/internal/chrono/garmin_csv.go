////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   chrono
//   Version               :   0.21.0
//   File                  :   garmin_csv.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   The Garmin Xero CSV reader: one session per file, with the device's own summary.
//
//   Functions/Types:
//       func parseGarminCSV()
//       func readGarminSummary()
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

// parseGarminCSV reads the Xero's CSV: a BOM, a quoted title line, a header row, one row per shot,
// then a summary block of label/value pairs.
func parseGarminCSV(data []byte, name string) ([]model.Dataset, error) {
	text := strings.TrimPrefix(string(data), "\ufeff")
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(lines) < 2 {
		return nil, errf("csv: too short")
	}

	ds := model.Dataset{Format: "garmin-xero/csv", Name: strings.Trim(strings.TrimSpace(lines[0]), `"`)}
	if ds.Name == "" {
		ds.Name = strings.TrimSuffix(name, ".csv")
	}

	// Which column is the speed, and in which unit?
	col := map[string]int{}
	unit := ""
	inShots := false
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		fields := trimAll(splitCSV(line))

		if !inShots {
			if h := strings.ToLower(fields[0]); h == "#" {
				for j, h := range fields {
					col[strings.ToLower(h)] = j
				}
				for k := range col {
					switch {
					case strings.Contains(k, "speed (mps)") || strings.Contains(k, "speed (m/s)"):
						unit = "mps"
					case strings.Contains(k, "speed (fps)"):
						unit = "fps"
					}
				}
				inShots = true
			}
			continue
		}

		// Shot rows: a number in the first column.
		if _, err := atof(fields[0]); err == false {
			// Not a shot row: either the summary or the end of the table.
			if v, ok := atof(fields[0]); ok {
				_ = v
			} else {
				readGarminSummary(&ds.Summary, fields)
			}
			continue
		}

		shot := model.ChronoShot{N: len(ds.Shots) + 1}
		speedCol := -1
		for k, j := range col {
			if strings.HasPrefix(k, "speed") {
				speedCol = j
			}
		}
		if speedCol < 0 || speedCol >= len(fields) {
			continue
		}
		v, ok := atof(fields[speedCol])
		if !ok {
			continue
		}
		if unit == "fps" {
			v *= FpsToMps
		}
		shot.Velocity = v

		if j, ok := col["time"]; ok && j < len(fields) {
			shot.Time = parseClock(fields[j])
		}
		if j, ok := col["δ avg (fps)"]; ok && j < len(fields) {
			if d, ok := atof(fields[j]); ok {
				if unit == "fps" {
					d *= FpsToMps
				}
				shot.DeltaAvg = f(d)
			}
		} else if j, ok := col["δ avg (m/s)"]; ok && j < len(fields) {
			if d, ok := atof(fields[j]); ok {
				shot.DeltaAvg = f(d)
			}
		}
		if j, ok := col["ke (ft-lb)"]; ok && j < len(fields) {
			if e, ok := atof(fields[j]); ok {
				shot.EnergyJ = f(e * FtLbToJ)
			}
		}
		if j, ok := col["power factor (kgr⋅ft/s)"]; ok && j < len(fields) {
			if pf, ok := atof(fields[j]); ok {
				shot.PowerFact = f(pf)
			}
		}
		if j, ok := col["clean bore"]; ok && j < len(fields) && fields[j] != "" {
			shot.Bore = "clean"
		}
		if j, ok := col["cold bore"]; ok && j < len(fields) && fields[j] != "" {
			shot.Bore = "cold"
		}
		if j, ok := col["shot notes"]; ok && j < len(fields) {
			shot.Note = fields[j]
		}
		ds.Shots = append(ds.Shots, shot)
	}

	ds.Summary.Count = len(ds.Shots)
	if ds.Summary.SDConvent == "" && len(ds.Shots) > 0 {
		ds.Summary.SDConvent = "population" // the Xero reports population σ
	}
	return []model.Dataset{ds}, nil
}

// readGarminSummary picks the label/value pairs at the bottom of the file.
func readGarminSummary(s *model.Summary, fields []string) {
	if len(fields) < 2 {
		return
	}
	label := strings.ToUpper(fields[0])
	val := fields[1]
	num := func() (float64, bool) { return atof(val) }

	switch {
	case strings.Contains(label, "AVERAGE SPEED"):
		if v, ok := num(); ok {
			// The label does not say which unit; the shot column already decided, so store as-is
			// only when it is clearly fps (the Xero writes fps in the CSV).
			s.AverageMps = f(v * FpsToMps)
		}
	case strings.Contains(label, "STD DEV"):
		if v, ok := num(); ok {
			s.SdMps = f(v * FpsToMps)
		}
	case strings.Contains(label, "SPREAD"):
		if v, ok := num(); ok {
			s.SpreadMps = f(v * FpsToMps)
		}
	case strings.Contains(label, "AVERAGE POWER FACTOR"):
		if v, ok := num(); ok {
			s.AveragePF = f(v)
		}
	case strings.Contains(label, "PROJECTILE WEIGHT"):
		if v, ok := num(); ok {
			s.WeightGr = f(v)
		}
	case strings.Contains(label, "AVG KINETIC ENERGY"):
		if v, ok := num(); ok {
			s.AverageJ = f(v * FtLbToJ)
		}
	case strings.Contains(label, "SESSION NOTE"):
		s.Note = strings.Trim(strings.TrimSpace(val), `"`)
	}
}
