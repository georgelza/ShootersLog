////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   loadfile
//   Version               :   0.21.0
//   File                  :   quickload_test.go
//   Created               :   20 Dec 2026
//   Revised               :   20 Dec 2026 @ 17:00
//
//   Reading a QuickLOAD .dat load file: cartridge, bullet, powder, charge, lengths, case capacity
//   and ballistic coefficient.
//
//   Functions/Types:
//       func TestReadQuickLoadDat()
//       func TestQuickLoadCommaRepeatedKeysAndLatin1()
//       func TestQuickLoadRejectsOtherDatFiles()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package loadfile

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadQuickLoadDat(t *testing.T) {
	dat := strings.Join([]string{
		"pattyp=.300 WSM (CIP)",
		"bultyp=.308, 180, Brenneke TOG",
		"pulver=Norma MRP",
		"buldia=0.308",
		"bulgew=180",
		"bullen=1.25",
		"hullen=2.1",
		"patlan=2.86",
		"volful=79.5",
		"kalzug=0.308",
		"wirkqu=48.4",
		"maxzul=440",
		"mulbc1=0.35",
		"laflen=24",
		"powwht=62.5",
		"powtmp=-5",
	}, "\r\n")
	path := filepath.Join(t.TempDir(), "My load.dat")
	if err := os.WriteFile(path, []byte(dat), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := Read(path)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	check := func(name string, got *float64, want float64) {
		t.Helper()
		if got == nil {
			t.Errorf("%s = nil, want %g", name, want)
			return
		}
		if math.Abs(*got-want) > 1e-6 {
			t.Errorf("%s = %g, want %g", name, *got, want)
		}
	}
	if info.Source != "quickload" || info.Caliber != "300 WSM" || info.BulletMake != "Brenneke" ||
		info.BulletType != "TOG" || info.Propellant != "Norma MRP" {
		t.Errorf("header fields: %+v", info)
	}
	check("bullet diameter", info.Diameter, 0.308*inchMm)
	check("bullet mass", info.BulletMass, 180)
	check("bullet length", info.BulletLengthMm, 1.25*inchMm)
	check("case length", info.CaseLengthMm, 2.1*inchMm)
	check("COAL", info.COALMm, 2.86*inchMm)
	check("seating depth", info.SeatingDepthMm, (2.1+1.25-2.86)*inchMm)
	check("case volume", info.CaseVolumeMl, 79.5*mlPerGrainWater)
	check("G1 BC", info.G1BC, 0.35)
	check("barrel length", info.BarrelLengthMm, 24*inchMm)
	check("charge", info.Charge, 62.5)
	if info.Title != "300 WSM · Brenneke TOG 180 gr · Norma MRP 62.5 gr" {
		t.Errorf("title = %q", info.Title)
	}
	if info.Fields == 0 {
		t.Error("fields should count the name=value lines read")
	}
}

func TestQuickLoadCommaRepeatedKeysAndLatin1(t *testing.T) {
	dat := append([]byte("pattyp=.308 Win. (CIP)\r\n"+
		"bultyp=.308, 165, Hornady BTHP Match 30631, - smax: 3.5\r\n"+
		"pulver=Vihtavuori N"), 0xE4)
	dat = append(dat, []byte(" 150\r\npowwht=45,5\r\npowwht=1\r\nbuldia=0,308\r\n")...)
	path := filepath.Join(t.TempDir(), "load.dat")
	if err := os.WriteFile(path, dat, 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := Read(path)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if info.Caliber != "308 Win." || info.BulletMake != "Hornady" || info.BulletType != "BTHP Match 30631" {
		t.Errorf("bullet/caliber = %+v", info)
	}
	if info.Propellant != "Vihtavuori Nä 150" {
		t.Errorf("Latin-1 propellant = %q", info.Propellant)
	}
	if info.Charge == nil || *info.Charge != 45.5 {
		t.Errorf("first powwht should win as 45.5, got %v", info.Charge)
	}
	if info.BulletMass == nil || *info.BulletMass != 165 {
		t.Errorf("weight from bultyp = %v", info.BulletMass)
	}
	if info.Diameter == nil || math.Abs(*info.Diameter-0.308*inchMm) > 1e-6 {
		t.Errorf("diameter from comma decimal = %v", info.Diameter)
	}
}

func TestQuickLoadRejectsOtherDatFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.dat")
	if err := os.WriteFile(path, []byte("hello=world\njust some text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(path); err == nil || !strings.Contains(err.Error(), "not a QuickLOAD load file") {
		t.Errorf("non-QuickLOAD .dat error = %v", err)
	}
}
