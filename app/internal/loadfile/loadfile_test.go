////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   loadfile
//   Version               :   0.21.0
//   File                  :   loadfile_test.go
//   Created               :   15 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   Reading a ChamberSim load file: cartridge, bullet, gun and powder details.
//
//   Functions/Types:
//       func TestReadChamberSimLoadDetails()
//       func TestReadRealChamberSimLoad()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package loadfile

import (
	"os"
	"path/filepath"
	"testing"
)

// A ChamberSim load file's inputs carry the ballistic coefficients, bullet length, case volume and
// the gun's barrel/twist beside the bullet make and model.
func TestReadChamberSimLoadDetails(t *testing.T) {
	xml := `<ChamberSimReloaded format="2" version="0.20"><load>
<title>300%20PRC</title>
<caliber>
<input name="CaliberName" value="300%20PRC"/>
<input name="oal" value="93.98"/>
<input name="caselen" value="65.53"/>
<input name="casevol" value="6.3438"/>
<input name="Dz" value="7.82"/>
</caliber>
<gun>
<input name="GunName" value="Emirates"/>
<input name="xe" value="812.8"/>
<input name="twistlen" value="203.2"/>
</gun>
<projectile>
<input name="mname" value="Hornady"/>
<input name="pname" value="A-Tip%20Match%203092"/>
<input name="lotid" value="B1"/>
<input name="Dbul" value="7.82"/>
<input name="mp" value="16.1997274999375"/>
<input name="gdepth" value="18.75"/>
<input name="glen" value="47.2"/>
<input name="gtailh" value="4.06"/>
<input name="gTailDiaA" value="7.82"/>
<input name="gTailDiaB" value="6.78"/>
<input name="gTailType" value="2"/>
<input name="g1bc" value="0.878"/>
<input name="g7bc" value="0.442"/>
<input name="gUBCS" value="U1"/>
<input name="gmaterial" value="jacketed"/>
</projectile>
<propellant>
<input name="mname" value="Vihtavuori"/>
<input name="pname" value="N568"/>
<input name="lotid" value="P9"/>
<input name="mc" value="4.69792097498188"/>
<input name="Ba" value="0.4754"/>
<input name="Qex" value="3850"/>
<input name="k" value="1.23"/>
<input name="a0" value="0"/>
<input name="a1" value="0"/>
<input name="z1" value="0.3"/>
<input name="z2" value="0.6"/>
<input name="eta" value="0"/>
<input name="pc" value="1580"/>
<input name="pcd" value="907"/>
<input name="pt" value="21"/>
<input name="tcc" value="0"/>
<input name="tch" value="0"/>
</propellant>
</load></ChamberSimReloaded>`
	path := filepath.Join(t.TempDir(), "load.csrload")
	if err := os.WriteFile(path, []byte(xml), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := Read(path)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	check := func(name string, got, want float64) {
		t.Helper()
		if got != want {
			t.Errorf("%s = %g, want %g", name, got, want)
		}
	}
	if info.Source != "chambersim" || info.GunName != "Emirates" || info.BulletMake != "Hornady" || info.BulletType != "A-Tip Match 3092" {
		t.Errorf("header fields: %+v", info)
	}
	check("bullet length", *info.BulletLengthMm, 47.2)
	check("G1 BC", *info.G1BC, 0.878)
	check("G7 BC", *info.G7BC, 0.442)
	check("case volume", *info.CaseVolumeMl, 6.3438)
	check("case length", *info.CaseLengthMm, 65.53)
	check("barrel length", *info.BarrelLengthMm, 812.8)
	check("twist length", *info.TwistLengthMm, 203.2)
	check("seating depth", *info.SeatingDepthMm, 18.75)
	check("tail height", *info.BulletTailMm, 4.06)
	check("tail dia A", *info.TailDiaAMm, 7.82)
	check("tail dia B", *info.TailDiaBMm, 6.78)
	check("tail type", *info.TailType, 2)
	if info.BulletUBCS != "U1" || info.BulletMaterial != "jacketed" || info.BulletLot != "B1" || info.PowderLot != "P9" {
		t.Errorf("string extras: %+v", info)
	}
	if info.Propellant != "Vihtavuori N568" {
		t.Errorf("propellant = %q", info.Propellant)
	}
	if info.Powder == nil {
		t.Fatal("propellant block snapshot missing")
	}
	if info.Powder.MName != "Vihtavuori" || info.Powder.PName != "N568" {
		t.Errorf("powder names = %q %q", info.Powder.MName, info.Powder.PName)
	}
	check("bulk density", *info.Powder.BulkDensityKgM3, 907)
	check("material density", *info.Powder.MaterialDensityKgM3, 1580)
	check("energy content", *info.Powder.EnergyKJkg, 3850)
	check("vivacity", *info.Powder.Ba, 0.4754)
	if info.Powder.Source != "load file" {
		t.Errorf("powder source = %q", info.Powder.Source)
	}
}

// The real 300 PRC load file in the repository exposes the same figures.
func TestReadRealChamberSimLoad(t *testing.T) {
	path := filepath.Join("..", "..", "..", "..", "loads", "300prc_1.csrload")
	if _, err := os.Stat(path); err != nil {
		t.Skip("300prc_1.csrload not present")
	}
	info, err := Read(path)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if info.G1BC == nil || *info.G1BC != 0.878 || info.G7BC == nil || *info.G7BC != 0.442 {
		t.Errorf("BCs = %v / %v", info.G1BC, info.G7BC)
	}
	if info.BulletLengthMm == nil || *info.BulletLengthMm != 47.2 {
		t.Errorf("bullet length = %v", info.BulletLengthMm)
	}
	if info.CaseVolumeMl == nil || *info.CaseVolumeMl < 6.3 {
		t.Errorf("case volume = %v", info.CaseVolumeMl)
	}
	if info.Powder == nil || info.Powder.BulkDensityKgM3 == nil || *info.Powder.BulkDensityKgM3 != 907 {
		t.Errorf("powder snapshot = %+v", info.Powder)
	}
}
