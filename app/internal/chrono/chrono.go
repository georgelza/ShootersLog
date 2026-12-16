////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   chrono
//   Version               :   0.21.0
//   File                  :   chrono.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   Reading chronograph exports into one normalised shape: per-shot speed in m/s, time of day, and the session's
//   own summary.
//
//   Functions/Types:
//       func Parse()
//       func ParseBytes()
//       func isFIT()
//       func isZip()
//       func isLabradar()
//       func isMagnetoSpeed()
//       func firstLines()
//       func f()
//       func parseClock()
//       func atof()
//       func splitCSV()
//       func trimAll()
//       func errf()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

// Package chrono reads chronograph exports into one normalised shape: per-shot speed in m/s,
// the device's own summary kept verbatim, and a record of which SD convention the device used.
package chrono

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"logbook/internal/model"
)

const (
	Author    = "George Leonard"
	Email     = "georgelza@gmail.com"
	Version   = "0.21.0"
	Copyright = "Copyright 2026, - G Leonard"
)

// FpsToMps and FtLbToJ are the only conversions in the importer.
const (
	FpsToMps = 0.3048
	FtLbToJ  = 1.3558179483314004
)

// Parse sniffs a chronograph file and returns one dataset per series it holds.
func Parse(path string) ([]model.Dataset, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseBytes(data, filepath.Base(path))
}

// ParseBytes is Parse without the file, for tests.
func ParseBytes(data []byte, name string) ([]model.Dataset, error) {
	if len(data) == 0 {
		return nil, errors.New("chrono: empty file")
	}
	switch {
	case isFIT(data):
		return parseFIT(data, name)
	case isZip(data):
		return parseGarminXLSX(data, name)
	case isLabradar(data):
		return parseLabradar(data, name)
	case isMagnetoSpeed(data):
		return parseMagnetoSpeed(data, name)
	default:
		return parseGarminCSV(data, name)
	}
}

func isFIT(d []byte) bool {
	if len(d) < 14 {
		return false
	}
	hdr := int(d[0])
	if hdr != 12 && hdr != 14 {
		return false
	}
	return string(d[8:12]) == ".FIT"
}

func isZip(d []byte) bool { return len(d) > 4 && d[0] == 'P' && d[1] == 'K' }

func isLabradar(d []byte) bool {
	s := strings.ToLower(string(firstLines(d, 3)))
	return strings.Contains(s, "sep=;") || strings.Contains(s, ";series no") || strings.Contains(s, ";v0")
}

func isMagnetoSpeed(d []byte) bool {
	s := strings.ToLower(string(firstLines(d, 2)))
	return strings.Contains(s, "series,") && strings.Contains(s, "shots:")
}

func firstLines(d []byte, n int) []byte {
	out := d
	for i, count := 0, 0; i < len(d) && count < n; i++ {
		if d[i] == '\n' {
			count++
			out = d[:i]
		}
	}
	return out
}

func f(v float64) *float64 { return &v }

// parseClock keeps the wall clock as the device wrote it.
func parseClock(s string) *model.Clock {
	s = strings.TrimSpace(strings.Trim(s, `"`))
	if s == "" {
		return nil
	}
	// Some exports write a full date-time; keep the time part.
	if i := strings.LastIndexAny(s, " T"); i >= 0 && strings.Count(s, ":") >= 2 {
		s = s[i+1:]
	}
	if strings.Count(s, ":") != 2 {
		return nil
	}
	c := model.Clock(s)
	return &c
}

func atof(s string) (float64, bool) {
	s = strings.TrimSpace(strings.Trim(s, `"`))
	if s == "" || s == "-" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil
}

// splitCSV handles quoted fields with commas inside.
func splitCSV(line string) []string {
	var out []string
	var cur strings.Builder
	inQ := false
	for _, r := range line {
		switch {
		case r == '"':
			inQ = !inQ
		case r == ',' && !inQ:
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	out = append(out, cur.String())
	return out
}

func trimAll(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = strings.TrimSpace(strings.Trim(s, `"`))
	}
	return out
}

func errf(format string, a ...any) error { return fmt.Errorf("chrono: "+format, a...) }
