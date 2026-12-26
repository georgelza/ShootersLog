////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   kestrel
//   Version               :   0.22.7.1
//   File                  :   kestrel_test.go
//   Created               :   26 Dec 2026
//   Revised               :   26 Dec 2026 @ 12:00
//
//   Reading Kestrel LiNK CSV logs: header/unit rows, conversions, timestamp formats.
//
//   Functions/Types:
//       func TestParseKestrelUnitsRow()
//       func TestParseKestrelInlineUnitsAndSemicolons()
//       func TestParseKestrelRejectsNonKestrel()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package kestrel

import (
	"math"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-4 }

func has(v *float64, want float64) bool { return v != nil && math.Abs(*v-want) < 1e-4 }

// A Kestrel-style CSV with a preamble, a units row, both station and barometric pressure (station
// wins) and US units.
func TestParseKestrelUnitsRow(t *testing.T) {
	csv := "Kestrel LiNK data log\r\n" +
		"Date & Time,Temperature,Relative Humidity,Station Pressure,Barometric Pressure,Wind Speed,Compass Magnetic Direction,Altitude,Density Altitude\r\n" +
		",°F,%,inHg,inHg,mph,°,ft,ft\r\n" +
		"25/12/2026 09:15:00,68.0,45.5,29.92,30.10,4.5,270,4020,3500\r\n" +
		"25/12/2026 09:20:00,69.8,44.0,29.90,30.08,5.0,NNW,4020,3500\r\n" +
		"\r\n"
	log, err := Parse([]byte(csv), Options{Name: "kestrel.csv", DayFirst: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(log.Readings) != 2 {
		t.Fatalf("readings = %d, want 2", len(log.Readings))
	}
	r := log.Readings[0]
	if r.Date != "2026-12-25" || r.Time != "09:15:00" {
		t.Errorf("timestamp = %q %q, want 2026-12-25 09:15:00", r.Date, r.Time)
	}
	if !has(r.TemperatureC, (68.0-32)*5/9) {
		t.Errorf("temperature = %v, want %.2f C", r.TemperatureC, (68.0-32)*5/9)
	}
	if !has(r.HumidityPct, 45.5) || !has(r.PressureHpa, 29.92*33.8638867) {
		t.Errorf("humidity/pressure = %v/%v", r.HumidityPct, r.PressureHpa)
	}
	if !has(r.WindMps, 4.5*0.44704) || !has(r.WindDirDeg, 270) {
		t.Errorf("wind = %v / %v", r.WindMps, r.WindDirDeg)
	}
	if !has(r.AltitudeM, 4020*0.3048) {
		t.Errorf("altitude = %v", r.AltitudeM)
	}
	if !has(log.Readings[1].WindDirDeg, 337.5) {
		t.Errorf("compass point NNW = %v, want 337.5", log.Readings[1].WindDirDeg)
	}
}

// Units in the headings, semicolon separation and separate Date/Time columns.
func TestParseKestrelInlineUnitsAndSemicolons(t *testing.T) {
	csv := "Date;Time;Temperature (°C);Relative Humidity (%);Pressure (hPa);Wind Speed (km/h);Wind Direction (deg)\n" +
		"25-12-2026;10:30;21.5;50;900.0;9.0;180\n" +
		"2026-12-25;10:31;22.0;49;899.5;7.2;185\n"
	log, err := Parse([]byte(csv), Options{Name: "inline.csv", DayFirst: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(log.Readings) != 2 {
		t.Fatalf("readings = %d, want 2", len(log.Readings))
	}
	r := log.Readings[0]
	if r.Date != "2026-12-25" || r.Time != "10:30:00" {
		t.Errorf("timestamp = %q %q", r.Date, r.Time)
	}
	if !has(r.TemperatureC, 21.5) || !has(r.HumidityPct, 50) || !has(r.PressureHpa, 900) {
		t.Errorf("values = %v / %v / %v", r.TemperatureC, r.HumidityPct, r.PressureHpa)
	}
	if !has(r.WindMps, 2.5) || !has(r.WindDirDeg, 180) {
		t.Errorf("wind = %v / %v, want 2.5 m/s and 180 deg", r.WindMps, r.WindDirDeg)
	}
}

// An ambiguous slash date follows the configured day-first setting, and time-only logs are
// accepted with the time alone.
func TestParseKestrelDateFormatAndTimeOnly(t *testing.T) {
	us := "Date & Time,Temperature (°F),Humidity (%)\n12/25/2026 07:05 AM,50,40\n"
	log, err := Parse([]byte(us), Options{DayFirst: false})
	if err != nil || len(log.Readings) != 1 {
		t.Fatalf("US date: log=%v err=%v", log, err)
	}
	if log.Readings[0].Date != "2026-12-25" || log.Readings[0].Time != "07:05:00" {
		t.Errorf("US timestamp = %q %q", log.Readings[0].Date, log.Readings[0].Time)
	}
	eu := "Date & Time,Temperature (°C),Humidity (%)\n25/12/2026 07:05,20,40\n"
	log, err = Parse([]byte(eu), Options{DayFirst: true})
	if err != nil || len(log.Readings) != 1 || log.Readings[0].Date != "2026-12-25" {
		t.Errorf("EU date: %+v err=%v", log, err)
	}
	timeOnly := "Time,Temperature (°C),Humidity (%)\n09:15,20,40\n09:20,21,41\n"
	log, err = Parse([]byte(timeOnly), Options{})
	if err != nil || len(log.Readings) != 2 || log.Readings[0].Date != "" || log.Readings[0].Time != "09:15:00" {
		t.Errorf("time-only: %+v err=%v", log, err)
	}
}

func TestParseKestrelRejectsNonKestrel(t *testing.T) {
	for _, s := range []string{
		"",
		"just some notes\nnot a weather log\n",
		"Date,Time,Speed (FPS)\n2026-12-25,09:00,2800\n",
	} {
		if _, err := Parse([]byte(s), Options{}); err == nil {
			t.Errorf("expected an error for %q", s)
		}
	}
}

// Calypso Anemotracker-style track CSV: semicolon separated, °C/m/s/hPa units in the headings,
// a gust column ignored and Wind Direction in degrees.
func TestParseCalypsoStyle(t *testing.T) {
	csv := "Date;Time;Wind Speed (m/s);Wind Gust (m/s);Wind Direction (deg);Temperature (°C);Humidity (%);Pressure (hPa)\n" +
		"25/12/2026;09:10:00;3.2;5.1;120;22.4;48;905.2\n" +
		"25/12/2026;09:11:00;2.8;4.0;125;22.1;49;905.0\n"
	log, err := Parse([]byte(csv), Options{Name: "anemotracker.csv", DayFirst: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(log.Readings) != 2 {
		t.Fatalf("readings = %d, want 2", len(log.Readings))
	}
	r := log.Readings[0]
	if r.Date != "2026-12-25" || r.Time != "09:10:00" {
		t.Errorf("timestamp = %q %q", r.Date, r.Time)
	}
	if !has(r.TemperatureC, 22.4) || !has(r.HumidityPct, 48) || !has(r.PressureHpa, 905.2) {
		t.Errorf("temperature/humidity/pressure = %v/%v/%v", r.TemperatureC, r.HumidityPct, r.PressureHpa)
	}
	if !has(r.WindMps, 3.2) || !has(r.WindDirDeg, 120) {
		t.Errorf("wind = %v/%v, want 3.2 m/s and 120°", r.WindMps, r.WindDirDeg)
	}
}

// VORTEX ACE / GeoBallistics-style CSV: a UTC timestamp, °F/inHg/mph units.
func TestParseVortexStyle(t *testing.T) {
	csv := "Timestamp,Temperature (°F),Relative Humidity (%),Barometric Pressure (inHg),Wind Speed (mph),Wind Direction (deg)\n" +
		"2026-12-25T09:15:00Z,68.0,45.5,29.92,4.5,270\n"
	log, err := Parse([]byte(csv), Options{Name: "ace.csv"})
	if err != nil {
		t.Fatal(err)
	}
	if len(log.Readings) != 1 {
		t.Fatalf("readings = %d, want 1", len(log.Readings))
	}
	r := log.Readings[0]
	if r.Date != "2026-12-25" || r.Time != "09:15:00" {
		t.Errorf("timestamp = %q %q", r.Date, r.Time)
	}
	if !has(r.TemperatureC, (68.0-32)*5/9) || !has(r.HumidityPct, 45.5) || !has(r.PressureHpa, 29.92*33.8638867) {
		t.Errorf("values = %v/%v/%v", r.TemperatureC, r.HumidityPct, r.PressureHpa)
	}
	if !has(r.WindMps, 4.5*0.44704) || !has(r.WindDirDeg, 270) {
		t.Errorf("wind = %v/%v", r.WindMps, r.WindDirDeg)
	}
}
