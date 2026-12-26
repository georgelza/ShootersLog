////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.22.7.1
//   File                  :   sources_test.go
//   Created               :   20 Dec 2026
//   Revised               :   22 Dec 2026 @ 16:40
//
//   GRT XML and SQLite library readers, source selection and the manual fallback when no library
//   is readable.
//
//   Functions/Types:
//       func writeGRTDB()
//       func TestGRTProjectileXMLParsing()
//       func TestGRTCaliberXMLParsing()
//       func TestGRTDatabaseParsing()
//       func TestActiveSourceSelectionAndManualFallback()
//       func TestGRTSQLiteResolutionOrder()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"logbook/internal/config"
	"logbook/internal/store"
)

// writeGRTDB makes a small plain SQLite database with the tables/columns GRT uses.
func writeGRTDB(t *testing.T, path, projectile, propellant, caliber string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	stmts := []string{
		`CREATE TABLE projectile (mname TEXT, pname TEXT, caliber TEXT, gdia REAL, glen REAL,
			gmass REAL, g1bc REAL, g7bc REAL, gtailtype INTEGER, gtailh REAL, gtaildiaA REAL,
			gtaildiaB REAL, gpressure REAL, descr TEXT, geloescht INTEGER)`,
		`CREATE TABLE propellant (mname TEXT, pname TEXT, pcd REAL, pc REAL, Qex REAL, Ba REAL,
			k REAL, a0 REAL, a1 REAL, z1 REAL, z2 REAL, eta REAL, pt REAL, tcc REAL, tch REAL,
			Qlty REAL, cdate TEXT, origin TEXT, descr TEXT, geloescht INTEGER)`,
		`CREATE TABLE caliber (cipname TEXT, altname TEXT, c_F REAL, c_Z REAL, G1 REAL, geloescht INTEGER)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	if projectile != "" {
		_, err := db.Exec(`INSERT INTO projectile VALUES
			(?, 'Test Model', '.264', 6.71, 33.6, 120, 0.352, 0.180, 2, 2.5, 6.7, 6.1, 230, '', 0)`,
			projectile)
		if err != nil {
			t.Fatal(err)
		}
	}
	if propellant != "" {
		_, err := db.Exec(`INSERT INTO propellant VALUES
			(?, 'Test Powder', 962, 1580, 3800, 0.6894, 1.2297, 0, 0, 0, 0, 0, 21, 0, 0, 0, '', '', '', 0)`,
			propellant)
		if err != nil {
			t.Fatal(err)
		}
	}
	if caliber != "" {
		_, err := db.Exec(`INSERT INTO caliber VALUES (?, '', 6.5, 6.71, 6.72, 0)`, caliber)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestGRTProjectileXMLParsing(t *testing.T) {
	dir := t.TempDir()
	xml1 := `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<GordonsReloadingTool>
  <projectilefile>
    <var name="mname" value="Cutting%20Edge" />
    <var name="pname" value="CutEDGE%20Test" />
    <var name="caliber" value=".264" />
    <var name="gdia" value="6.71" />
    <var name="glen" value="33.6" />
    <var name="gmass" value="120.0" />
    <var name="g1bc" value="0.352" />
    <var name="g7bc" value="0.000" />
    <var name="gtailType" value="2" />
    <var name="gtailh" value="2.5" />
    <var name="gtailDiaA" value="6.7" />
    <var name="gtailDiaB" value="6.1" />
    <var name="gpressure" value="230" />
    <var name="descr" value="A%20bonded%20bullet" />
  </projectilefile>
  <projectilefile>
    <var name="mname" value="Cutting%20Edge" />
    <var name="pname" value="CutEDGE%20Test" />
    <var name="caliber" value=".264" />
    <var name="gdia" value="6.71" />
    <var name="glen" value="33.6" />
    <var name="gmass" value="140.0" />
    <var name="g1bc" value="0.500" />
    <var name="g7bc" value="0.250" />
    <var name="gtailType" value="2" />
    <var name="gtailh" value="2.5" />
    <var name="gtailDiaA" value="6.7" />
    <var name="gtailDiaB" value="6.1" />
    <var name="gmaterial" value="Copper%20Alloy" />
  </projectilefile>
</GordonsReloadingTool>`
	if err := os.WriteFile(filepath.Join(dir, "cutting.projectile.xml"), []byte(xml1), 0o644); err != nil {
		t.Fatal(err)
	}
	// exact duplicate of the first record in another file: deduplicated
	dup := `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<GordonsReloadingTool>
  <projectilefile>
    <var name="mname" value="Cutting%20Edge" />
    <var name="pname" value="CutEDGE%20Test" />
    <var name="caliber" value=".264" />
    <var name="gdia" value="6.71" />
    <var name="glen" value="33.6" />
    <var name="gmass" value="120.0" />
    <var name="g1bc" value="0.352" />
    <var name="g7bc" value="0.000" />
    <var name="gtailType" value="2" />
    <var name="gtailh" value="2.5" />
    <var name="gtailDiaA" value="6.7" />
    <var name="gtailDiaB" value="6.1" />
    <var name="gpressure" value="230" />
    <var name="descr" value="A%20bonded%20bullet" />
  </projectilefile>
</GordonsReloadingTool>`
	if err := os.WriteFile(filepath.Join(dir, "dup.projectile.xml"), []byte(dup), 0o644); err != nil {
		t.Fatal(err)
	}
	// malformed XML is skipped without losing the rest
	if err := os.WriteFile(filepath.Join(dir, "broken.projectile.xml"), []byte("<GordonsReloadingTool><projectilefile>"), 0o644); err != nil {
		t.Fatal(err)
	}

	recs := loadGRTProjectilesXML(dir)
	if len(recs) != 2 {
		t.Fatalf("records = %d, want 2 (duplicate removed, differing mass kept): %+v", len(recs), recs)
	}
	var r120, r140 *BulletRecord
	for i := range recs {
		if recs[i].MassGr != nil && *recs[i].MassGr == 120 {
			r120 = &recs[i]
		}
		if recs[i].MassGr != nil && *recs[i].MassGr == 140 {
			r140 = &recs[i]
		}
	}
	if r120 == nil || r140 == nil {
		t.Fatalf("expected both weights, got %+v", recs)
	}
	if r120.MName != "Cutting Edge" || r120.PName != "CutEDGE Test" || r120.Caliber != ".264" {
		t.Errorf("decoded names/caliber = %+v", *r120)
	}
	if r120.DiameterMm == nil || *r120.DiameterMm != 6.71 || r120.LengthMm == nil || *r120.LengthMm != 33.6 {
		t.Errorf("diameter/length = %+v", *r120)
	}
	if r120.G1BC == nil || *r120.G1BC != 0.352 || r120.G7BC == nil || *r120.G7BC != 0 {
		t.Errorf("BCs = %+v", *r120)
	}
	if r120.TailType == nil || *r120.TailType != 2 || r120.TailLengthMm == nil || *r120.TailLengthMm != 2.5 {
		t.Errorf("tail = %+v", *r120)
	}
	if r120.PressureBar == nil || *r120.PressureBar != 230 || r120.Descr != "A bonded bullet" {
		t.Errorf("pressure/descr = %+v", *r120)
	}
	if r120.Source != "GRT projectiles" {
		t.Errorf("source = %q", r120.Source)
	}
	if r140.Material != "Copper Alloy" {
		t.Errorf("material = %q", r140.Material)
	}
}

func TestGRTCaliberXMLParsing(t *testing.T) {
	dir := t.TempDir()
	xml := `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<GordonsReloadingTool>
  <caliberfile>
    <var name="cipname" value="6.5%20Creedmoor" />
    <var name="altname" value="" />
    <var name="c_F" value="6.5" />
    <var name="c_Z" value="6.71" />
    <var name="G1" value="6.72" />
  </caliberfile>
  <caliberfile>
    <var name="cipname" value="7%20mm%20PRC%20-%20SAAMI" />
    <var name="altname" value="7%20Precision%20Rifle%20Cartridge" />
    <var name="c_F" value="7.04" />
    <var name="c_Z" value="7.21" />
    <var name="G1" value="7.22" />
  </caliberfile>
</GordonsReloadingTool>`
	if err := os.WriteFile(filepath.Join(dir, "6-5.prc.caliber"), []byte(xml), 0o644); err != nil {
		t.Fatal(err)
	}
	recs := loadGRTCaliberXML(dir)
	if len(recs) != 2 {
		t.Fatalf("calibers = %d: %+v", len(recs), recs)
	}
	var cm *CaliberRecord
	for i := range recs {
		if recs[i].CIPName == "6.5 Creedmoor" {
			cm = &recs[i]
		}
	}
	if cm == nil || cm.BoreMm == nil || *cm.BoreMm != 6.5 || cm.GrooveMm == nil || *cm.GrooveMm != 6.71 ||
		cm.BulletDiaG1Mm == nil || *cm.BulletDiaG1Mm != 6.72 {
		t.Errorf("6.5 Creedmoor = %+v", cm)
	}
}

func TestGRTDatabaseParsing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "GRT data")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "GordonsReloadingTool.plain.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE projectile (mname TEXT, pname TEXT, caliber TEXT, gdia REAL, glen REAL,
			gmass REAL, g1bc REAL, g7bc REAL, gtailtype INTEGER, gtailh REAL, gtaildiaA REAL,
			gtaildiaB REAL, gpressure REAL, descr TEXT, geloescht INTEGER)`,
		`CREATE TABLE propellant (mname TEXT, pname TEXT, pcd REAL, pc REAL, Qex REAL, Ba REAL,
			k REAL, a0 REAL, a1 REAL, z1 REAL, z2 REAL, eta REAL, pt REAL, tcc REAL, tch REAL,
			Qlty REAL, cdate TEXT, origin TEXT, descr TEXT, geloescht INTEGER)`,
		`CREATE TABLE caliber (cipname TEXT, altname TEXT, c_F REAL, c_Z REAL, G1 REAL, geloescht INTEGER)`,
		`INSERT INTO projectile VALUES ('Barnes','LRX 127', '.264', 6.71, 35.6, 127, 0.468, 0, 2, 2.5, 6.7, 6.1, 350, '', 0)`,
		`INSERT INTO projectile VALUES ('Barnes','LRX 127', '.264', 6.71, 35.6, 127, 0.468, 0, 2, 2.5, 6.7, 6.1, 350, '', 0)`,
		`INSERT INTO projectile VALUES ('Barnes','LRX 127', '.264', 6.71, 35.6, 127, 0.490, 0, 2, 2.5, 6.7, 6.1, 350, '', 0)`,
		`INSERT INTO projectile VALUES ('Barnes','Gone', '.264', 6.71, 35.6, 127, 0.468, 0, 2, 2.5, 6.7, 6.1, 350, '', 1)`,
		`INSERT INTO propellant VALUES ('Accurate','2015', 962, 1580, 3800, 0.6894, 1.2297, 0, 0, 0, 0, 0, 21, 0, 0, 0, '', '', '', 0)`,
		`INSERT INTO propellant VALUES ('Accurate','2015', 962, 1580, 3800, 0.6894, 1.2297, 0, 0, 0, 0, 0, 21, 0, 0, 0, '', '', '', 0)`,
		`INSERT INTO propellant VALUES ('Accurate','1680', 1046, 1550, 3900, 0.8731, 1.2235, 0, 0, 0, 0, 0, 21, 0, 0, 0, '', '', '', 1)`,
		`INSERT INTO caliber VALUES ('6.5 Creedmoor', '', 6.5, 6.71, 6.72, 0)`,
		`INSERT INTO caliber VALUES ('Deleted', '', 5, 5.1, 5.1, 1)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	if !isPlainSQLite(dbPath) {
		t.Error("test database should be detected as plain SQLite")
	}
	recs, err := loadGRTDBProjectiles(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	// exact duplicate removed; same name with a different BC kept; deleted row skipped
	if len(recs) != 2 {
		t.Fatalf("projectiles = %d, want 2: %+v", len(recs), recs)
	}
	r := recs[0]
	if r.MName != "Barnes" || r.PName != "LRX 127" || r.DiameterMm == nil || *r.DiameterMm != 6.71 ||
		r.MassGr == nil || *r.MassGr != 127 || r.G1BC == nil || *r.G1BC != 0.468 {
		t.Errorf("projectile record = %+v", r)
	}
	if r.Source != "GRT database" {
		t.Errorf("source = %q", r.Source)
	}

	powders, err := loadGRTDBPropellants(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(powders) != 1 {
		t.Fatalf("propellants = %d, want 1: %+v", len(powders), powders)
	}
	p := powders[0]
	if p.MName != "Accurate" || p.PName != "2015" || p.BulkDensityKgM3 == nil || *p.BulkDensityKgM3 != 962 ||
		p.MaterialDensityKgM3 == nil || *p.MaterialDensityKgM3 != 1580 ||
		p.EnergyKJkg == nil || *p.EnergyKJkg != 3800 || p.Ba == nil || *p.Ba != 0.6894 {
		t.Errorf("powder record = %+v", p)
	}
	if p.Source != "GRT database" {
		t.Errorf("powder source = %q", p.Source)
	}

	cals, err := loadGRTDBCalibers(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(cals) != 1 || cals[0].CIPName != "6.5 Creedmoor" || cals[0].GrooveMm == nil || *cals[0].GrooveMm != 6.71 {
		t.Errorf("calibers = %+v", cals)
	}

	// an encrypted SQLCipher header is not mistaken for a plain database
	enc := filepath.Join(t.TempDir(), "GordonsReloadingTool.db")
	if err := os.WriteFile(enc, []byte("\xde\xfa\x41\x9f\x46\xea\x55\x79"), 0o644); err != nil {
		t.Fatal(err)
	}
	if isPlainSQLite(enc) {
		t.Error("encrypted header must not be accepted as plain SQLite")
	}
}

// chamberSimTestData makes a ChamberSim data folder with one projectile, caliber and propellant.
func chamberSimTestData(t *testing.T, root string) (appHome, dataDir string) {
	t.Helper()
	repo := filepath.Join(root, "ChamberSim-Reloaded")
	appHome = filepath.Join(repo, "build", "debug")
	dataDir = filepath.Join(repo, "data")
	for _, d := range []string{appHome, filepath.Join(dataDir, "projectiles"), filepath.Join(dataDir, "calibers"), filepath.Join(dataDir, "propellants")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(appHome, "ChamberSimReloaded.app"), []byte("app"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "projectiles", "berger.json"),
		[]byte(`[{"mname":"Berger","pname":"BT","caliber":".243","gdia":6.17,"glen":26.7,"gmass":90,"g1bc":0.409,"g7bc":0.21}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "calibers", "6-5.json"),
		[]byte(`{"cipname":"ChamberSim Caliber","c_F":6.5,"c_Z":6.71,"G1":6.72}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "propellants", "vihta.json"),
		[]byte(`[{"mname":"Vihtavuori","pname":"N555","pcd":907}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	return appHome, dataDir
}

// The active source is chosen independently for each library; only that source is read (no
// cross-source duplicates), and "none" or an unreadable source leaves the lists empty so the page
// falls back to manual fields.
func TestActiveSourceSelectionAndManualFallback(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "logbook")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	csHome, csData := chamberSimTestData(t, tmp)
	grtHome := filepath.Join(tmp, "grt_win")
	if err := os.MkdirAll(filepath.Join(grtHome, "projectiles"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeGRTDB(t, filepath.Join(grtHome, "GordonsReloadingTool.plain.db"), "GRT Bullet", "GRT Powder", "GRT Caliber")
	xml := `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<GordonsReloadingTool><projectilefile>
  <var name="mname" value="XML%20Bullet" />
  <var name="pname" value="XML%20Model" />
  <var name="caliber" value=".264" />
  <var name="gdia" value="6.71" />
  <var name="gmass" value="140" />
</projectilefile></GordonsReloadingTool>`
	if err := os.WriteFile(filepath.Join(grtHome, "projectiles", "x.projectile.xml"), []byte(xml), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Apps.ChamberSim = config.Program{Home: csHome, Binary: "ChamberSimReloaded.app"}
	cfg.Apps.GRT = config.Program{Home: grtHome}
	cfg.DataSources.Projectiles = "chambersim"
	cfg.DataSources.Calibers = "chambersim"
	cfg.DataSources.Propellants = "chambersim"
	srv := &Server{Store: store.New(root), Config: cfg, grtRunning: func() bool { return false }}

	// ChamberSim active for all three
	if lib := srv.projectileLibrary(); lib.Source != filepath.Join(csData, "projectiles") ||
		len(lib.Projectiles) != 1 || lib.Projectiles[0].MName != "Berger" {
		t.Errorf("ChamberSim projectiles = %+v", lib)
	}
	if lib := srv.caliberLibrary(); len(lib.Calibers) != 1 || lib.Calibers[0].CIPName != "ChamberSim Caliber" {
		t.Errorf("ChamberSim calibers = %+v", lib)
	}
	if lib := srv.propellantLibrary(); len(lib.Propellants) != 1 || lib.Propellants[0].PName != "N555" {
		t.Errorf("ChamberSim propellants = %+v", lib)
	}

	// GRT active for each library: only the GRT records, no ChamberSim merge
	cfg.DataSources.Projectiles = "grt"
	cfg.DataSources.Calibers = "grt"
	cfg.DataSources.Propellants = "grt"
	lib := srv.projectileLibrary()
	if len(lib.Projectiles) != 1 || lib.Projectiles[0].MName != "GRT Bullet" ||
		!strings.HasPrefix(lib.Source, "GRT database: ") {
		t.Errorf("GRT projectiles = %+v", lib)
	}
	if lib := srv.caliberLibrary(); len(lib.Calibers) != 1 || lib.Calibers[0].CIPName != "GRT Caliber" {
		t.Errorf("GRT calibers = %+v", lib)
	}
	if lib := srv.propellantLibrary(); len(lib.Propellants) != 1 || lib.Propellants[0].PName != "Test Powder" {
		t.Errorf("GRT propellants = %+v", lib)
	}

	// auto prefers ChamberSim when readable; manually disabled leaves manual fields
	cfg.DataSources.Projectiles = "auto"
	if lib := srv.projectileLibrary(); len(lib.Projectiles) != 1 || lib.Projectiles[0].MName != "Berger" {
		t.Errorf("auto should prefer readable ChamberSim, got %+v", lib)
	}
	cfg.DataSources.Projectiles = "none"
	cfg.DataSources.Calibers = "none"
	cfg.DataSources.Propellants = "none"
	if lib := srv.projectileLibrary(); len(lib.Projectiles) != 0 || lib.Source != "" {
		t.Errorf("none should leave projectiles empty, got %+v", lib)
	}
	req := httptest.NewRequest("GET", "/api/projectiles", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 200 || strings.Contains(w.Body.String(), "null") {
		t.Errorf("/api/projectiles manual fallback = %d %s", w.Code, w.Body.String())
	}
	var served BulletLibrary
	if err := json.Unmarshal(w.Body.Bytes(), &served); err != nil || len(served.Projectiles) != 0 || served.Source != "" {
		t.Errorf("/api/projectiles = %+v (err %v)", served, err)
	}

	// auto with ChamberSim unreadable falls through to GRT
	cfg.DataSources.Projectiles = "auto"
	cfg.DataSources.ChamberSim = filepath.Join(tmp, "missing-data")
	if lib := srv.projectileLibrary(); len(lib.Projectiles) != 1 || lib.Projectiles[0].MName != "GRT Bullet" {
		t.Errorf("auto fallback to GRT = %+v", lib)
	}
}

// The program's binary may live outside its base folder (an absolute path in Binary), while the
// base is crawled for data files anywhere underneath it; neither JSON nor XML layouts need fixed
// subfolder names.
func TestProgramBaseCrawlFindsNestedData(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "logbook")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}

	// ChamberSim base with library data nested under resources/data, binary outside the base.
	csBase := filepath.Join(tmp, "ChamberSimData")
	csProj := filepath.Join(csBase, "resources", "data", "projectiles")
	csCal := filepath.Join(csBase, "resources", "data", "calibers")
	csPow := filepath.Join(csBase, "resources", "data", "propellants")
	for _, d := range []string{csProj, csCal, csPow} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(csProj, "p.json"),
		[]byte(`[{"mname":"Berger","pname":"Nested","gdia":6.17,"gmass":90}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(csCal, "c.json"),
		[]byte(`{"cipname":"6 mm Nested","c_F":6.02,"c_Z":6.17}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(csPow, "w.json"),
		[]byte(`[{"mname":"Vihtavuori","pname":"N150","pcd":900}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	otherDir := filepath.Join(tmp, "Applications", "ChamberSim")
	if err := os.MkdirAll(otherDir, 0o755); err != nil {
		t.Fatal(err)
	}
	csApp := filepath.Join(otherDir, "ChamberSimReloaded.app")
	if err := os.MkdirAll(csApp, 0o755); err != nil {
		t.Fatal(err)
	}

	// GRT base with the database and XML folders in nested directories; binary outside the base.
	grtBase := filepath.Join(tmp, "GRTData")
	grtDBDir := filepath.Join(grtBase, "store")
	grtProj := filepath.Join(grtBase, "exports", "projectiles")
	grtCal := filepath.Join(grtBase, "exports", "calibers")
	for _, d := range []string{grtDBDir, grtProj, grtCal} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeGRTDB(t, filepath.Join(grtDBDir, "GordonsReloadingTool.plain.db"), "Nested DB Bullet", "Nested DB Powder", "Nested DB Caliber")
	grtAppDir := filepath.Join(tmp, "bin", "grt")
	if err := os.MkdirAll(grtAppDir, 0o755); err != nil {
		t.Fatal(err)
	}
	grtApp := filepath.Join(grtAppDir, "grt.sh")
	if err := os.WriteFile(grtApp, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Apps.ChamberSim = config.Program{Home: csBase, Binary: csApp}
	cfg.Apps.GRT = config.Program{Home: grtBase, Binary: grtApp}
	cfg.DataSources.Projectiles = "chambersim"
	cfg.DataSources.Calibers = "chambersim"
	cfg.DataSources.Propellants = "chambersim"
	srv := &Server{Store: store.New(root), Config: cfg, grtRunning: func() bool { return false }}

	if got := srv.resolveProgramBinary("chambersim", cfg.Apps.ChamberSim); got != csApp {
		t.Errorf("ChamberSim binary outside home = %q, want %q", got, csApp)
	}
	if got := srv.resolveProgramBinary("grt", cfg.Apps.GRT); got != grtApp {
		t.Errorf("GRT script binary outside home = %q, want %q", got, grtApp)
	}
	if got := srv.projectilesDir(); got != csProj {
		t.Errorf("ChamberSim nested projectiles = %q, want %q", got, csProj)
	}
	if got := srv.calibersDir(); got != csCal {
		t.Errorf("ChamberSim nested calibers = %q, want %q", got, csCal)
	}
	if got := srv.propellantsDir(); got != csPow {
		t.Errorf("ChamberSim nested propellants = %q, want %q", got, csPow)
	}
	if lib := srv.projectileLibrary(); len(lib.Projectiles) != 1 || lib.Projectiles[0].PName != "Nested" {
		t.Errorf("ChamberSim nested projectiles library = %+v", lib)
	}

	// GRT active all three: the nested database is found by crawling the base.
	cfg.DataSources.Projectiles = "grt"
	cfg.DataSources.Calibers = "grt"
	cfg.DataSources.Propellants = "grt"
	if lib := srv.projectileLibrary(); len(lib.Projectiles) != 1 || lib.Projectiles[0].MName != "Nested DB Bullet" ||
		!strings.Contains(lib.Source, filepath.Join("store", "GordonsReloadingTool.plain.db")) {
		t.Errorf("GRT nested DB projectiles = %+v", lib)
	}
	if lib := srv.caliberLibrary(); len(lib.Calibers) != 1 || lib.Calibers[0].CIPName != "Nested DB Caliber" {
		t.Errorf("GRT nested DB calibers = %+v", lib)
	}
	if lib := srv.propellantLibrary(); len(lib.Propellants) != 1 || lib.Propellants[0].MName != "Nested DB Powder" {
		t.Errorf("GRT nested DB propellants = %+v", lib)
	}
}

// With no SQLite database readable, the GRT base crawl finds projectiles/calibers/propellants
// folders in either format: XML exports or JSON library files.
func TestGRTAutoCrawlFindsJSONAndXMLFolders(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "logbook")
	grtBase := filepath.Join(tmp, "grt_base")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{
		filepath.Join(grtBase, "deep", "one", "projectiles"),
		filepath.Join(grtBase, "share", "calibers"),
		filepath.Join(grtBase, "share", "powders"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	xml := `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<GordonsReloadingTool><projectilefile>
  <var name="mname" value="XML%20Maker" />
  <var name="pname" value="Deep%20Bullet" />
  <var name="caliber" value=".264" />
  <var name="gdia" value="6.71" />
  <var name="gmass" value="140" />
</projectilefile></GordonsReloadingTool>`
	if err := os.WriteFile(filepath.Join(grtBase, "deep", "one", "projectiles", "deep.projectile.xml"), []byte(xml), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(grtBase, "share", "calibers", "cal.json"),
		[]byte(`[{"cipname":"JSON Caliber","c_F":6.5,"c_Z":6.71}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(grtBase, "share", "powders", "pow.xml"),
		[]byte(`<GordonsReloadingTool><propellantfile>
  <var name="mname" value="XML%20Powder%20Co" />
  <var name="pname" value="PX%201" />
  <var name="pcd" value="950" />
</propellantfile></GordonsReloadingTool>`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Apps.GRT = config.Program{Home: grtBase}
	cfg.DataSources.Projectiles = "grt"
	cfg.DataSources.Calibers = "grt"
	cfg.DataSources.Propellants = "grt"
	srv := &Server{Store: store.New(root), Config: cfg, grtRunning: func() bool { return false }}

	lib := srv.projectileLibrary()
	if len(lib.Projectiles) != 1 || lib.Projectiles[0].PName != "Deep Bullet" || lib.Projectiles[0].MName != "XML Maker" {
		t.Errorf("deep XML projectiles = %+v", lib)
	}
	if lib := srv.caliberLibrary(); len(lib.Calibers) != 1 || lib.Calibers[0].CIPName != "JSON Caliber" {
		t.Errorf("JSON calibers = %+v", lib)
	}
	if lib := srv.propellantLibrary(); len(lib.Propellants) != 1 || lib.Propellants[0].PName != "PX 1" ||
		lib.Propellants[0].BulkDensityKgM3 == nil || *lib.Propellants[0].BulkDensityKgM3 != 950 {
		t.Errorf("XML propellants = %+v", lib)
	}
}

// GRT source order: live database when GRT is running (if plain SQLite), then the decrypted
// .plain.db, then projectiles/*.projectile.xml. The encrypted live file is skipped safely.
func TestGRTSQLiteResolutionOrder(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "logbook")
	grtHome := filepath.Join(tmp, "grt_win")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(grtHome, "projectiles"), 0o755); err != nil {
		t.Fatal(err)
	}
	live := filepath.Join(grtHome, "GordonsReloadingTool.db")
	plain := filepath.Join(grtHome, "GordonsReloadingTool.plain.db")
	if err := os.WriteFile(live, []byte("\xde\xfa\x41\x9f\x46\xea\x55\x79"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeGRTDB(t, plain, "Plain Bullet", "Plain Powder", "Plain Caliber")
	xml := `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<GordonsReloadingTool><projectilefile>
  <var name="mname" value="XML%20Bullet" />
  <var name="pname" value="XML%20Model" />
  <var name="caliber" value=".264" />
  <var name="gdia" value="6.71" />
  <var name="gmass" value="140" />
</projectilefile></GordonsReloadingTool>`
	if err := os.WriteFile(filepath.Join(grtHome, "projectiles", "x.projectile.xml"), []byte(xml), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Apps.GRT = config.Program{Home: grtHome, Binary: "GordonsReloadingTool.exe"}
	cfg.DataSources.Projectiles = "grt"
	running := false
	srv := &Server{Store: store.New(root), Config: cfg, grtRunning: func() bool { return running }}

	// not running: the decrypted copy is read, not the XML
	lib := srv.projectileLibrary()
	if len(lib.Projectiles) != 1 || lib.Projectiles[0].MName != "Plain Bullet" ||
		!strings.Contains(lib.Source, "GordonsReloadingTool.plain.db") {
		t.Errorf("not running: %+v", lib)
	}
	// running but live DB encrypted: safely falls back to the decrypted copy
	running = true
	lib = srv.projectileLibrary()
	if len(lib.Projectiles) != 1 || lib.Projectiles[0].MName != "Plain Bullet" {
		t.Errorf("running with encrypted live DB: %+v", lib)
	}
	// no plain copy either: XML projectiles
	if err := os.Remove(plain); err != nil {
		t.Fatal(err)
	}
	lib = srv.projectileLibrary()
	if len(lib.Projectiles) != 1 || lib.Projectiles[0].MName != "XML Bullet" || lib.Source != filepath.Join(grtHome, "projectiles") {
		t.Errorf("XML fallback: %+v", lib)
	}
	// a readable live database wins while GRT is running
	if err := os.Remove(live); err != nil {
		t.Fatal(err)
	}
	writeGRTDB(t, live, "Live Bullet", "Live Powder", "Live Caliber")
	lib = srv.projectileLibrary()
	if len(lib.Projectiles) != 1 || lib.Projectiles[0].MName != "Live Bullet" || !strings.Contains(lib.Source, "GordonsReloadingTool.db") {
		t.Errorf("running with plain live DB: %+v", lib)
	}
	// explicit configured SQLite path overrides discovery
	explicit := filepath.Join(tmp, "elsewhere.db")
	writeGRTDB(t, explicit, "Explicit Bullet", "", "")
	cfg.DataSources.GRTSQLite = explicit
	lib = srv.projectileLibrary()
	if len(lib.Projectiles) != 1 || lib.Projectiles[0].MName != "Explicit Bullet" || lib.Source != "GRT database: "+explicit {
		t.Errorf("explicit SQLite: %+v", lib)
	}
}

// writeGMPXMLDir writes GMP's GRT-format XML files (the same tables GRT reads and writes) into dir.
func writeGMPXMLDir(t *testing.T, dir, tag string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	bullet := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<GordonsReloadingTool><projectilefile>
  <var name="mname" value="%s%%20Maker" />
  <var name="pname" value="%s%%20Bullet" />
  <var name="caliber" value=".264" />
  <var name="gdia" value="6.71" />
  <var name="glen" value="34" />
  <var name="gmass" value="140" />
  <var name="g1bc" value="0.5" />
</projectilefile></GordonsReloadingTool>`, tag, tag)
	caliber := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<GordonsReloadingTool><caliberfile>
  <var name="cipname" value="%s%%20Creedmoor" />
  <var name="altname" value="" />
  <var name="c_F" value="6.5" />
  <var name="c_Z" value="6.71" />
  <var name="G1" value="6.72" />
</caliberfile></GordonsReloadingTool>`, tag)
	propellant := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<GordonsReloadingTool><propellantfile>
  <var name="mname" value="%s%%20Powder" />
  <var name="pname" value="%s%%201" />
  <var name="pcd" value="950" />
  <var name="pc" value="1580" />
  <var name="Qex" value="3900" />
</propellantfile></GordonsReloadingTool>`, tag, tag)
	for name, text := range map[string]string{
		"projectile.xml": bullet,
		"caliber.xml":    caliber,
		"propellant.xml": propellant,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// GMP data is read from GRTMultiPlatform.app/Contents/MacOS/Database (whether GMP is configured by
// its .app/home or its binary), with the user's own XML entries and edited Database taking
// precedence, and an explicit gmpData path pointing inside the .app or at a data folder.
func TestGMPSourcesFromAppBundleUserAndExplicit(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "logbook")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(tmp, "GRTMultiPlatform.app")
	macOS := filepath.Join(app, "Contents", "MacOS")
	shipped := filepath.Join(macOS, "Database")
	writeGMPXMLDir(t, shipped, "Shipped")
	bin := filepath.Join(macOS, "GRTMultiPlatform")
	if err := os.WriteFile(bin, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	cleanUser := filepath.Join(tmp, "empty-user")
	if err := os.MkdirAll(cleanUser, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Apps.GMP = config.Program{Binary: bin}
	cfg.DataSources.Projectiles = "gmp"
	cfg.DataSources.Calibers = "gmp"
	cfg.DataSources.Propellants = "gmp"
	srv := &Server{Store: store.New(root), Config: cfg, gmpConfigDir: func() string { return cleanUser }}

	lib := srv.projectileLibrary()
	if len(lib.Projectiles) != 1 || lib.Projectiles[0].MName != "Shipped Maker" ||
		lib.Projectiles[0].PName != "Shipped Bullet" || lib.Projectiles[0].Source != "GMP projectiles" ||
		lib.Source != shipped {
		t.Errorf("GMP shipped projectiles = %+v", lib)
	}
	if cal := srv.caliberLibrary(); len(cal.Calibers) != 1 || cal.Calibers[0].CIPName != "Shipped Creedmoor" || cal.Source != shipped {
		t.Errorf("GMP shipped calibers = %+v", cal)
	}
	if prop := srv.propellantLibrary(); len(prop.Propellants) != 1 || prop.Propellants[0].MName != "Shipped Powder" ||
		prop.Propellants[0].Source != "GMP propellants" || prop.Source != shipped {
		t.Errorf("GMP shipped propellants = %+v", prop)
	}

	// Home pointing at the .app bundle (not Contents/MacOS) resolves the same Database folder.
	cfg.Apps.GMP = config.Program{Home: app}
	if lib := srv.projectileLibrary(); len(lib.Projectiles) != 1 || lib.Projectiles[0].MName != "Shipped Maker" {
		t.Errorf("GMP .app Home projectiles = %+v", lib)
	}

	// Auto falls through to GMP when ChamberSim and GRT are not readable.
	cfg.DataSources.ChamberSim = filepath.Join(tmp, "no-chambersim")
	cfg.DataSources.Projectiles = "auto"
	cfg.DataSources.Calibers = "auto"
	cfg.DataSources.Propellants = "auto"
	if lib := srv.projectileLibrary(); len(lib.Projectiles) != 1 || lib.Projectiles[0].MName != "Shipped Maker" {
		t.Errorf("auto fallback to GMP projectiles = %+v", lib)
	}

	// The user's edited Database is read first, user root XML entries are included, and the
	// shipped Database is not mixed in when the edited copy has records.
	userRoot := filepath.Join(tmp, "GRTMultiPlatform")
	writeGMPXMLDir(t, filepath.Join(userRoot, "Database"), "Edited")
	userXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<GordonsReloadingTool><projectilefile>
  <var name="mname" value="User%20Maker" />
  <var name="pname" value="User%20Bullet" />
  <var name="caliber" value=".308" />
  <var name="gdia" value="7.82" />
  <var name="gmass" value="168" />
</projectilefile></GordonsReloadingTool>`
	if err := os.WriteFile(filepath.Join(userRoot, "projectile.xml"), []byte(userXML), 0o644); err != nil {
		t.Fatal(err)
	}
	userSrv := &Server{Store: store.New(root), Config: cfg, gmpConfigDir: func() string { return userRoot }}
	lib = userSrv.projectileLibrary()
	if len(lib.Projectiles) != 2 {
		t.Fatalf("GMP user projectiles = %d, want Edited + User: %+v", len(lib.Projectiles), lib.Projectiles)
	}
	foundEdited, foundUser := false, false
	for _, r := range lib.Projectiles {
		switch r.MName {
		case "Edited Maker":
			foundEdited = true
		case "User Maker":
			foundUser = true
		case "Shipped Maker":
			t.Errorf("shipped Database should not be read when the edited Database exists: %+v", r)
		}
	}
	if !foundEdited || !foundUser {
		t.Errorf("missing edited/user records: %+v", lib.Projectiles)
	}
	if cal := userSrv.caliberLibrary(); len(cal.Calibers) != 1 || cal.Calibers[0].CIPName != "Edited Creedmoor" {
		t.Errorf("GMP edited calibers = %+v", cal)
	}
	if prop := userSrv.propellantLibrary(); len(prop.Propellants) != 1 || prop.Propellants[0].MName != "Edited Powder" {
		t.Errorf("GMP edited propellants = %+v", prop)
	}

	// A portable UserData folder next to the program is also read.
	portable := filepath.Join(macOS, "UserData")
	if err := os.MkdirAll(portable, 0o755); err != nil {
		t.Fatal(err)
	}
	portableXML := strings.ReplaceAll(strings.ReplaceAll(userXML, "User%20Maker", "Portable%20Maker"), "User%20Bullet", "Portable%20Bullet")
	if err := os.WriteFile(filepath.Join(portable, "projectile.xml"), []byte(portableXML), 0o644); err != nil {
		t.Fatal(err)
	}
	if lib := srv.projectileLibrary(); len(lib.Projectiles) != 2 {
		t.Errorf("portable UserData projectile not found: %+v", lib.Projectiles)
	} else {
		found := false
		for _, r := range lib.Projectiles {
			if r.MName == "Portable Maker" {
				found = true
			}
		}
		if !found {
			t.Errorf("portable UserData projectile missing: %+v", lib.Projectiles)
		}
	}

	// Explicit gmpData points at the .app/... location (bundle or its Database folder) and works
	// even without GMP Home/Binary configured.
	explicitRoot := filepath.Join(tmp, "explicit-GMP")
	explicitApp := filepath.Join(explicitRoot, "GRTMultiPlatform.app")
	explicitDB := filepath.Join(explicitApp, "Contents", "MacOS", "Database")
	writeGMPXMLDir(t, explicitDB, "Explicit")
	for _, explicitPath := range []string{explicitApp, explicitDB} {
		cfg.Apps.GMP = config.Program{}
		cfg.DataSources.GMPData = explicitPath
		cfg.DataSources.Projectiles = "gmp"
		srvExplicit := &Server{Store: store.New(root), Config: cfg, gmpConfigDir: func() string { return cleanUser }}
		if lib := srvExplicit.projectileLibrary(); len(lib.Projectiles) != 1 ||
			lib.Projectiles[0].MName != "Explicit Maker" || lib.Source != explicitDB {
			t.Errorf("explicit GMP data %q: %+v", explicitPath, lib)
		}
	}
}
