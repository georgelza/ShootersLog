////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   kestrel
//   Version               :   0.22.7.1
//   File                  :   kestrel.go
//   Created               :   26 Dec 2026
//   Revised               :   26 Dec 2026 @ 12:00
//
//   The Kestrel LiNK CSV data-log reader: timestamped environmental readings.
//
//   Functions/Types:
//       type Reading struct
//       type Log struct
//       type Options struct
//       type columns struct
//       func Parse()
//       func findHeader()
//       func parseDelimited()
//       func mapColumns()
//       func splitUnit()
//       func looksLikeUnitsRow()
//       func parseDate()
//       func parseTime()
//       func parseDateTime()
//       func parseNumber()
//       func parseDirection()
//       func convertTemperature()
//       func convertPressure()
//       func convertWind()
//       func convertAltitude()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

// Package kestrel reads Kestrel LiNK / Kestrel Ballistics CSV data logs into timestamped
// environmental readings. The exact columns vary by meter model and firmware: the reader finds the
// header row by its column names, reads a unit row (or units in the header) when present, and
// accepts comma, semicolon or tab separated exports.
package kestrel

import (
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Reading is one timestamped log row, converted to SI units for the Conditions card.
type Reading struct {
	Date         string   `json:"date,omitempty"` // yyyy-mm-dd when the log carries a date
	Time         string   `json:"time"`           // HH:MM:SS local wall clock
	TemperatureC *float64 `json:"temperature_C,omitempty"`
	PressureHpa  *float64 `json:"airPressure_hpa,omitempty"`
	HumidityPct  *float64 `json:"humidity_percent,omitempty"`
	WindMps      *float64 `json:"wind_mps,omitempty"`
	WindDirDeg   *float64 `json:"wind_direction_deg,omitempty"`
	AltitudeM    *float64 `json:"altitude_m,omitempty"`
}

// Log is one Kestrel CSV file parsed.
type Log struct {
	Format   string    `json:"format"`
	Name     string    `json:"name,omitempty"`
	Readings []Reading `json:"readings"`
}

// Options controls parsing: the file name and how an ambiguous slash date (01/02/2026) is read.
type Options struct {
	Name     string
	DayFirst bool // true for dd/mm/yyyy (default in ShootersLog), false for mm/dd/yyyy
}

type columns struct {
	dateTime        int
	date            int
	time            int
	temperature     int
	humidity        int
	stationPressure int
	otherPressure   int
	windSpeed       int
	windDir         int
	altitude        int
	units           map[int]string
}

func newColumns() columns {
	return columns{-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, map[int]string{}}
}

// Parse reads one Kestrel CSV export.
func Parse(data []byte, opts Options) (*Log, error) {
	text := strings.TrimPrefix(string(data), "\ufeff")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")

	hi, delim, header, ok := findHeader(lines)
	if !ok {
		return nil, fmt.Errorf("not a Kestrel CSV: no timestamp and environmental header row found")
	}
	cols := mapColumns(header)
	if cols.temperature < 0 && cols.humidity < 0 && cols.stationPressure < 0 && cols.otherPressure < 0 {
		return nil, fmt.Errorf("not a Kestrel CSV: no temperature, humidity or pressure column in %q", strings.Join(header, ", "))
	}

	// Everything after the header goes through the CSV reader so quoted fields and embedded
	// commas are handled; the delimiter came from the header line.
	rest := strings.Join(lines[hi+1:], "\n")
	cr := csv.NewReader(strings.NewReader(rest))
	cr.Comma = delim
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	records, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("kestrel csv: %v", err)
	}

	// A Kestrel export often puts the units on the row beneath the headings (empty in the date/time
	// columns). Consume that row when it looks like one; units in the header itself are already set.
	if len(records) > 0 && looksLikeUnitsRow(records[0], cols) {
		for i, cell := range records[0] {
			if u := strings.TrimSpace(cell); u != "" && isMappedColumn(cols, i) {
				cols.units[i] = u
			}
		}
		records = records[1:]
	}

	log := &Log{Format: "kestrel-link/csv", Name: opts.Name, Readings: []Reading{}}
	for _, rec := range records {
		if blankRecord(rec) {
			continue
		}
		var rawDate, rawTime string
		if cols.dateTime >= 0 && cols.dateTime < len(rec) {
			rawTime = rec[cols.dateTime]
		} else {
			if cols.date >= 0 && cols.date < len(rec) {
				rawDate = rec[cols.date]
			}
			if cols.time >= 0 && cols.time < len(rec) {
				rawTime = rec[cols.time]
			}
		}
		date, clock, ok := parseDateTime(rawDate, rawTime, opts.DayFirst)
		if !ok {
			continue
		}
		r := Reading{Date: date, Time: clock}
		has := false
		if v, ok := numberAt(rec, cols.temperature); ok {
			r.TemperatureC = fp(convertTemperature(v, unitAt(cols, cols.temperature)))
			has = true
		}
		if v, ok := numberAt(rec, cols.humidity); ok {
			r.HumidityPct = fp(v)
			has = true
		}
		if v, ok := numberAt(rec, cols.stationPressure); ok {
			r.PressureHpa = fp(convertPressure(v, unitAt(cols, cols.stationPressure)))
			has = true
		} else if v, ok := numberAt(rec, cols.otherPressure); ok {
			r.PressureHpa = fp(convertPressure(v, unitAt(cols, cols.otherPressure)))
			has = true
		}
		if v, ok := numberAt(rec, cols.windSpeed); ok {
			r.WindMps = fp(convertWind(v, unitAt(cols, cols.windSpeed)))
			has = true
		}
		if cols.windDir >= 0 && cols.windDir < len(rec) {
			if v, ok := parseDirection(rec[cols.windDir]); ok {
				r.WindDirDeg = fp(v)
				has = true
			}
		}
		if v, ok := numberAt(rec, cols.altitude); ok {
			r.AltitudeM = fp(convertAltitude(v, unitAt(cols, cols.altitude)))
			has = true
		}
		if !has {
			continue
		}
		log.Readings = append(log.Readings, r)
	}
	if len(log.Readings) == 0 {
		return nil, fmt.Errorf("kestrel csv: no timestamped readings found")
	}
	return log, nil
}

// findHeader scans the first lines for the row that reads as a Kestrel header under comma,
// semicolon or tab separation, allowing a few preamble lines above it.
func findHeader(lines []string) (int, rune, []string, bool) {
	bestScore, bestLine := 0, -1
	var bestDelim rune
	var bestFields []string
	for li, line := range lines {
		if li > 40 {
			break
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		for _, d := range []rune{',', ';', '\t'} {
			fields := parseDelimited(line, d)
			if len(fields) < 2 {
				continue
			}
			score := headerScore(fields)
			if score > bestScore {
				bestScore, bestLine, bestDelim, bestFields = score, li, d, fields
			}
		}
	}
	if bestLine < 0 || bestScore < 3 {
		return 0, ',', nil, false
	}
	return bestLine, bestDelim, bestFields, true
}

func parseDelimited(line string, delim rune) []string {
	cr := csv.NewReader(strings.NewReader(line))
	cr.Comma = delim
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	rec, err := cr.Read()
	if err != nil {
		return nil
	}
	return rec
}

func headerScore(fields []string) int {
	cols := mapColumns(fields)
	score := 0
	if cols.dateTime >= 0 || cols.date >= 0 || cols.time >= 0 {
		score += 2
	}
	for _, c := range []int{cols.temperature, cols.humidity, cols.stationPressure, cols.otherPressure, cols.windSpeed, cols.windDir, cols.altitude} {
		if c >= 0 {
			score++
		}
	}
	return score
}

// mapColumns maps the header names to measurement roles and extracts any unit written in the
// heading, such as "Temperature (°F)".
func mapColumns(header []string) columns {
	cols := newColumns()
	for i, raw := range header {
		name, unit := splitUnit(raw)
		if unit != "" {
			cols.units[i] = unit
		}
		n := normalizeName(name)
		if n == "" {
			continue
		}
		switch {
		case strings.Contains(n, "date") && strings.Contains(n, "time"),
			n == "datetime", n == "timestamp", n == "time stamp":
			if cols.dateTime < 0 {
				cols.dateTime = i
			}
		case n == "date" || strings.HasPrefix(n, "date"):
			if cols.date < 0 {
				cols.date = i
			}
		case n == "time" || strings.HasPrefix(n, "time"):
			if cols.time < 0 {
				cols.time = i
			}
		case isTemperature(n):
			if cols.temperature < 0 {
				cols.temperature = i
			}
		case isHumidity(n):
			if cols.humidity < 0 {
				cols.humidity = i
			}
		case strings.Contains(n, "pressure") || strings.Contains(n, "barometer") || n == "baro" || n == "barometric":
			if strings.Contains(n, "station") || strings.Contains(n, "absolute") {
				if cols.stationPressure < 0 {
					cols.stationPressure = i
				}
			} else if cols.otherPressure < 0 {
				cols.otherPressure = i
			}
		case isWindSpeed(n):
			if cols.windSpeed < 0 || strings.Contains(n, "average") || strings.Contains(n, "avg") {
				cols.windSpeed = i
			}
		case isWindDirection(n):
			if cols.windDir < 0 || strings.Contains(n, "wind") {
				cols.windDir = i
			}
		case isAltitude(n):
			if cols.altitude < 0 {
				cols.altitude = i
			}
		}
	}
	return cols
}

func isTemperature(n string) bool {
	if !strings.Contains(n, "temperature") && n != "temp" {
		return false
	}
	for _, bad := range []string{"dew", "wet", "heat", "chill", "density"} {
		if strings.Contains(n, bad) {
			return false
		}
	}
	return true
}

func isHumidity(n string) bool {
	return strings.Contains(n, "humidity") || n == "rh"
}

func isWindSpeed(n string) bool {
	if !strings.Contains(n, "wind") || strings.Contains(n, "chill") || strings.Contains(n, "direction") {
		return false
	}
	return strings.Contains(n, "speed") || strings.Contains(n, "spd") || n == "wind"
}

func isWindDirection(n string) bool {
	return strings.Contains(n, "wind direction") || strings.Contains(n, "wind dir") ||
		strings.Contains(n, "compass") || n == "direction" || strings.Contains(n, "direction")
}

func isAltitude(n string) bool {
	if strings.Contains(n, "density") {
		return false
	}
	return n == "altitude" || strings.Contains(n, "altitude") || strings.Contains(n, "elevation")
}

func normalizeName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	space := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			space = false
		} else if !space && b.Len() > 0 {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

func splitUnit(h string) (name, unit string) {
	h = strings.TrimSpace(h)
	name = h
	for _, pair := range [][2]string{{"(", ")"}, {"[", "]"}} {
		if i := strings.LastIndex(h, pair[0]); i >= 0 {
			if j := strings.Index(h[i:], pair[1]); j > 0 {
				inner := strings.TrimSpace(h[i+1 : i+j])
				if inner != "" {
					unit = inner
					name = strings.TrimSpace(h[:i] + " " + h[i+j+len(pair[1]):])
					break
				}
			}
		}
	}
	return name, unit
}

func isMappedColumn(cols columns, i int) bool {
	for _, c := range []int{cols.dateTime, cols.date, cols.time, cols.temperature, cols.humidity,
		cols.stationPressure, cols.otherPressure, cols.windSpeed, cols.windDir, cols.altitude} {
		if c == i {
			return true
		}
	}
	return false
}

// looksLikeUnitsRow says whether rec is the units row under the header: it has no parseable
// timestamp and at least one cell at a measured column is a unit token.
func looksLikeUnitsRow(rec []string, cols columns) bool {
	if len(rec) == 0 {
		return false
	}
	for _, c := range []int{cols.dateTime, cols.date, cols.time} {
		if c >= 0 && c < len(rec) && strings.TrimSpace(rec[c]) != "" {
			if c == cols.date {
				if _, ok := parseDate(rec[c], true); ok {
					return false
				}
			} else if _, _, ok := parseDateTime("", rec[c], true); ok {
				return false
			}
		}
	}
	for _, c := range []int{cols.temperature, cols.humidity, cols.stationPressure, cols.otherPressure, cols.windSpeed, cols.windDir, cols.altitude} {
		if c >= 0 && c < len(rec) && isUnitToken(strings.TrimSpace(rec[c])) {
			return true
		}
	}
	return false
}

func isUnitToken(s string) bool {
	if s == "" {
		return false
	}
	if _, ok := parseNumber(s); ok {
		return false
	}
	t := strings.ToLower(strings.TrimSpace(s))
	for _, u := range []string{"°c", "°f", "c", "f", "celsius", "fahrenheit", "%", "percent",
		"hpa", "mbar", "inhg", "psi", "pa", "mmhg", "torr", "m/s", "mph", "km/h", "kph",
		"kn", "knots", "ft/s", "ft", "feet", "m", "metre", "meter", "deg", "degree",
		"degrees", "°"} {
		if t == u {
			return true
		}
	}
	return false
}

func unitAt(cols columns, i int) string {
	if i < 0 {
		return ""
	}
	return cols.units[i]
}

func numberAt(rec []string, i int) (float64, bool) {
	if i < 0 || i >= len(rec) {
		return 0, false
	}
	return parseNumber(rec[i])
}

func parseNumber(s string) (float64, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\u00a0", ""))
	if s == "" || s == "-" || s == "--" || strings.EqualFold(s, "nan") {
		return 0, false
	}
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(s, "%"), "°"))
	if strings.Contains(s, ",") && !strings.Contains(s, ".") {
		s = strings.Replace(s, ",", ".", 1)
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func parseDirection(s string) (float64, bool) {
	if v, ok := parseNumber(s); ok {
		return v, true
	}
	pts := map[string]float64{
		"N": 0, "NNE": 22.5, "NE": 45, "ENE": 67.5, "E": 90, "ESE": 112.5, "SE": 135, "SSE": 157.5,
		"S": 180, "SSW": 202.5, "SW": 225, "WSW": 247.5, "W": 270, "WNW": 292.5, "NW": 315, "NNW": 337.5,
	}
	if v, ok := pts[strings.ToUpper(strings.TrimSpace(s))]; ok {
		return v, true
	}
	return 0, false
}

func parseDateTime(dateRaw, timeRaw string, dayFirst bool) (date, clock string, ok bool) {
	dateRaw = strings.TrimSpace(dateRaw)
	timeRaw = strings.TrimSpace(timeRaw)
	if dateRaw != "" {
		d, okD := parseDate(dateRaw, dayFirst)
		t, okT := parseTime(timeRaw)
		if okD && okT {
			return d, t, true
		}
		return "", "", false
	}
	if timeRaw == "" {
		return "", "", false
	}
	// combined field: "2026-12-25T09:15:00", "2026-12-25 09:15:00", "25/12/2026 9:15 AM"
	if i := strings.IndexAny(timeRaw, "Tt"); i > 0 {
		if d, okD := parseDate(timeRaw[:i], dayFirst); okD {
			if t, okT := parseTime(timeRaw[i+1:]); okT {
				return d, t, true
			}
		}
	}
	if i := strings.IndexByte(timeRaw, ' '); i > 0 {
		if d, okD := parseDate(timeRaw[:i], dayFirst); okD {
			if t, okT := parseTime(timeRaw[i+1:]); okT {
				return d, t, true
			}
		}
	}
	if t, okT := parseTime(timeRaw); okT {
		return "", t, true
	}
	return "", "", false
}

func parseDate(s string, dayFirst bool) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", false
	}
	for _, layout := range []string{"2006-01-02", "2006/01/02", "2006.01.02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02"), true
		}
	}
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '/' || r == '-' || r == '.' })
	if len(parts) != 3 {
		return "", false
	}
	a, b, c := parts[0], parts[1], parts[2]
	var year, month, day int
	if len(a) == 4 {
		year, _ = strconv.Atoi(a)
		month, _ = strconv.Atoi(b)
		day, _ = strconv.Atoi(c)
	} else {
		year, _ = strconv.Atoi(c)
		if len(c) == 2 {
			if year >= 70 {
				year += 1900
			} else {
				year += 2000
			}
		}
		x, _ := strconv.Atoi(a)
		y, _ := strconv.Atoi(b)
		switch {
		case x > 12 && y <= 12:
			day, month = x, y
		case y > 12 && x <= 12:
			month, day = x, y
		case dayFirst:
			day, month = x, y
		default:
			month, day = x, y
		}
	}
	if year < 1900 || month < 1 || month > 12 || day < 1 || day > 31 {
		return "", false
	}
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if t.Year() != year || int(t.Month()) != month || t.Day() != day {
		return "", false
	}
	return t.Format("2006-01-02"), true
}

func parseTime(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", false
	}
	for _, layout := range []string{
		"15:04:05", "15:04", "3:04:05 PM", "3:04 PM", "3:04:05PM", "3:04PM",
		"15:04:05.000", "15:04:05.0", "15:04:05Z07:00", "15:04:05Z0700",
		"15:04:05 -0700", "15:04:05 MST", "3:04:05 PM MST",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("15:04:05"), true
		}
	}
	if i := strings.IndexAny(s, "Tt"); i > 0 {
		if t, ok := parseTime(s[i+1:]); ok {
			return t, true
		}
	}
	return "", false
}

func convertTemperature(v float64, unit string) float64 {
	u := strings.ToLower(strings.TrimSpace(unit))
	if strings.Contains(u, "f") || strings.Contains(u, "fahrenheit") {
		return (v - 32) * 5 / 9
	}
	return v
}

func convertPressure(v float64, unit string) float64 {
	u := strings.ToLower(strings.TrimSpace(unit))
	switch {
	case strings.Contains(u, "inhg"):
		return v * 33.8638867
	case strings.Contains(u, "psi"):
		return v * 68.9475729
	case strings.Contains(u, "mmhg") || strings.Contains(u, "torr"):
		return v * 1.33322368
	case u == "pa" || strings.HasSuffix(u, " pa"):
		return v / 100
	default:
		return v // hPa / mbar
	}
}

func convertWind(v float64, unit string) float64 {
	u := strings.ToLower(strings.TrimSpace(unit))
	switch {
	case strings.Contains(u, "mph"):
		return v * 0.44704
	case strings.Contains(u, "km/h") || strings.Contains(u, "kph"):
		return v / 3.6
	case strings.Contains(u, "ft/s"):
		return v * 0.3048
	case strings.Contains(u, "kn") || strings.Contains(u, "knot"):
		return v * 0.514444
	default:
		return v // m/s
	}
}

func convertAltitude(v float64, unit string) float64 {
	u := strings.ToLower(strings.TrimSpace(unit))
	if strings.Contains(u, "ft") || strings.Contains(u, "feet") {
		return v * 0.3048
	}
	return v
}

func blankRecord(rec []string) bool {
	for _, c := range rec {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

func fp(v float64) *float64 { return &v }
