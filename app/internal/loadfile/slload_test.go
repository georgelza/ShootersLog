////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   loadfile
//   Version               :   0.21.0
//   File                  :   slload_test.go
//   Created               :   20 Dec 2026
//   Revised               :   20 Dec 2026 @ 14:30
//
//   Writing and reading ShootersLog's own .slload definition: complete LoadRef + rifle snapshot.
//
//   Functions/Types:
//       func TestSLLoadRoundTrip()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package loadfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"logbook/internal/model"
)

func f64(v float64) *float64 { return &v }

func TestSLLoadRoundTrip(t *testing.T) {
	load := &model.LoadRef{
		Source:     "manual",
		Title:      "",
		BulletMake: "Hornady", BulletModel: "ELD-M", BulletLot: "BL-1",
		G1BC: f64(0.78), G7BC: f64(0.39), BulletLengthMm: f64(36.5),
		BulletTailMm: f64(2.2), BulletTailDiaAMm: f64(6.7), BulletTailDiaBMm: f64(6.1),
		BulletTailType: f64(2), BulletUBCS: "U2", BulletMaterial: "copper",
		PowderMake: "Vihtavuori", PowderModel: "N555", PowderLot: "PL-2",
		Powder:   &model.PowderData{MName: "Vihtavuori", PName: "N555", BulkDensityKgM3: f64(907), Source: "ChamberSim library"},
		ChargeGr: f64(41.5), COALMm: f64(71.12), HeadspaceMm: f64(59.2), ShoulderMm: f64(40.1),
		NeckTensionMm: f64(0.051), NeckWallThicknessMm: f64(0.33),
		BrassMake: "Lapua", BrassLot: "BA-3", CaseLengthMm: f64(51.69), CaseVolumeMl: f64(4.32),
		PrimerMake: "CCI", PrimerModel: "BR-4", PrimerLot: "PR-4",
		BarrelLengthMm: f64(660), TwistLengthMm: f64(203.2), SeatingDepthMm: f64(16.5),
		MassGr: f64(147), Model: "ELD-M", Note: "range load", PowderFillPct: f64(88.5),
		Path: "loads/old/old.csrload",
	}
	target := model.Target{
		ID: "T1", Label: "Target 1", Caliber: "6.5 Creedmoor", BulletMm: 6.71,
		Gun:  model.Gun{ID: "r1", Name: "Tika"},
		Load: load,
	}
	rifle := &model.Rifle{
		ID: "r1", Name: "Tika", Make: "Tikka", Model: "T3X", Caliber: "6.5 Creedmoor",
		BulletDiameterMm: f64(6.71), BarrelLengthMm: f64(610), TwistRateMm: f64(203.2),
		BarrelGrooves: func() *int { n := 4; return &n }(), ChassisMake: "KRG", ZeroRangeM: f64(100),
		Notes: "rifle notes", GunLicenseNumber: "SECRET-LICENCE", ActionSerialNumber: "SECRET-SERIAL",
	}
	doc := BuildSLLoad(target, rifle, time.Now())
	if doc.Format != SLLoadFormat || doc.Version != SLLoadVersion || doc.SavedAt == "" {
		t.Errorf("header = %+v", doc)
	}
	if doc.Caliber != "6.5 Creedmoor" || doc.BulletDiameterMm == nil || *doc.BulletDiameterMm != 6.71 {
		t.Errorf("cartridge fields = %+v", doc)
	}
	if doc.Gun.ID != "r1" || doc.Gun.Name != "Tika" {
		t.Errorf("gun = %+v", doc.Gun)
	}
	if doc.Rifle == nil || doc.Rifle.Name != "Tika" || doc.Rifle.BarrelLengthMm == nil || *doc.Rifle.BarrelLengthMm != 610 {
		t.Errorf("rifle snapshot = %+v", doc.Rifle)
	}
	if doc.Title == "" || !strings.Contains(doc.Title, "6.5 Creedmoor") || !strings.Contains(doc.Title, "N555") {
		t.Errorf("title = %q", doc.Title)
	}
	if doc.Load.Source != "slload" || doc.Load.Path != "" {
		t.Errorf("exported load source/path = %q / %q", doc.Load.Source, doc.Load.Path)
	}

	path := filepath.Join(t.TempDir(), SuggestName(doc))
	if !strings.HasSuffix(path, ".slload") {
		t.Errorf("suggested name = %q", path)
	}
	if err := WriteSLLoad(path, doc); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"SECRET-LICENCE", "SECRET-SERIAL"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("rifle licence/serial data should not be in a .slload: %s", secret)
		}
	}
	info, err := Read(path)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if info.Source != "slload" || info.Title != doc.Title || info.Caliber != "6.5 Creedmoor" ||
		info.GunName != "Tika" || info.GunID != "r1" {
		t.Errorf("info header = %+v", info)
	}
	if info.Diameter == nil || *info.Diameter != 6.71 || info.Rifle == nil || info.Rifle.Name != "Tika" {
		t.Errorf("info cartridge/rifle = %+v", info)
	}
	if info.Load == nil || info.Load.Path != path || info.Load.Source != "slload" {
		t.Fatalf("info.Load = %+v", info.Load)
	}
	L := info.Load
	if L.BulletMake != "Hornady" || L.BulletModel != "ELD-M" || L.BulletLot != "BL-1" ||
		L.G1BC == nil || *L.G1BC != 0.78 || L.G7BC == nil || *L.G7BC != 0.39 {
		t.Errorf("bullet fields = %+v", L)
	}
	if L.PowderMake != "Vihtavuori" || L.PowderModel != "N555" || L.PowderLot != "PL-2" ||
		L.Powder == nil || L.Powder.BulkDensityKgM3 == nil || *L.Powder.BulkDensityKgM3 != 907 {
		t.Errorf("powder fields = %+v", L)
	}
	if L.ChargeGr == nil || *L.ChargeGr != 41.5 || L.COALMm == nil || *L.COALMm != 71.12 ||
		L.HeadspaceMm == nil || *L.HeadspaceMm != 59.2 || L.ShoulderMm == nil || *L.ShoulderMm != 40.1 ||
		L.NeckTensionMm == nil || *L.NeckTensionMm != 0.051 ||
		L.NeckWallThicknessMm == nil || *L.NeckWallThicknessMm != 0.33 {
		t.Errorf("dimensions = %+v", L)
	}
	if L.BrassMake != "Lapua" || L.BrassLot != "BA-3" || L.CaseLengthMm == nil || *L.CaseLengthMm != 51.69 ||
		L.CaseVolumeMl == nil || *L.CaseVolumeMl != 4.32 {
		t.Errorf("brass fields = %+v", L)
	}
	if L.PrimerMake != "CCI" || L.PrimerModel != "BR-4" || L.PrimerLot != "PR-4" ||
		L.BarrelLengthMm == nil || *L.BarrelLengthMm != 660 || L.TwistLengthMm == nil || *L.TwistLengthMm != 203.2 ||
		L.SeatingDepthMm == nil || *L.SeatingDepthMm != 16.5 || L.MassGr == nil || *L.MassGr != 147 ||
		L.Model != "ELD-M" || L.Note != "range load" {
		t.Errorf("remaining load fields = %+v", L)
	}
	if L.PowderFillPct == nil || *L.PowderFillPct != 88.5 {
		t.Errorf("powder fill = %v", L.PowderFillPct)
	}

	// wrong format / unsupported version are refused
	bad := filepath.Join(t.TempDir(), "bad.slload")
	_ = os.WriteFile(bad, []byte(`{"format":"other","version":1,"load":{}}`), 0o644)
	if _, err := Read(bad); err == nil || !strings.Contains(err.Error(), "not a ShootersLog") {
		t.Errorf("wrong format should be refused: %v", err)
	}
	newer := filepath.Join(t.TempDir(), "newer.slload")
	_ = os.WriteFile(newer, []byte(`{"format":"shooterslog.slload","version":99,"load":{}}`), 0o644)
	if _, err := Read(newer); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Errorf("newer version should be refused: %v", err)
	}
}
