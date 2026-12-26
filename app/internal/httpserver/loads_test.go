////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.22.7.1
//   File                  :   loads_test.go
//   Created               :   14 Dec 2026
//   Revised               :   22 Dec 2026 @ 16:40
//
//   The command line built for opening a load, including the fallback when the platform refuses the first form.
//
//   Functions/Types:
//       func TestSplitCommand()
//       func TestRunCommandReportsFailure()
//       func TestPropellantLibraryFromChamberSimData()
//       func TestResolveProgramBinary()
//       func TestOpenInProgramUsesConfiguredProgram()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"logbook/internal/config"
	"logbook/internal/store"
)

func TestSplitCommand(t *testing.T) {
	cases := map[string][]string{
		`open /Applications/ChamberSimReloaded.app`: {"open", "/Applications/ChamberSimReloaded.app"},
		`"/Applications/My App.app/x" --flag`:       {"/Applications/My App.app/x", "--flag"},
	}
	for in, want := range cases {
		got := splitCommand(in)
		if len(got) != len(want) {
			t.Fatalf("%q -> %v", in, got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%q -> %v, want %v", in, got, want)
			}
		}
	}
}

// A command that exists and exits at once must report success, and a command that fails must say so.
func TestRunCommandReportsFailure(t *testing.T) {
	if _, err := runCommand("true {load}", "/tmp/x.csrload", ""); err != nil {
		t.Errorf("true: %v", err)
	}
	if _, err := runCommand("/nonexistent/program {load}", "/tmp/x", ""); err == nil {
		t.Error("a missing program must be an error")
	}
	parts, note := argvFor("open ../build/debug/ChamberSimReloaded.app", "/tmp/x.csrload", "/tmp")
	if len(parts) != 4 || parts[0] != "open" || parts[1] != "-a" || parts[3] != "/tmp/x.csrload" || note == "" {
		t.Errorf("open with a load should ask the app to open the document: %v %q", parts, note)
	}
	if parts, _ := argvFor("open ../build/debug/ChamberSimReloaded.app", "", "/tmp"); len(parts) != 2 {
		t.Errorf("open without a load must stay a plain launch: %v", parts)
	}
	// a relative application path is made absolute: `open -a` knows only names and absolute paths
	if parts, _ := argvFor("open ../build/debug/ChamberSimReloaded.app", "/tmp/x.csrload", "/tmp"); !filepath.IsAbs(parts[2]) {
		t.Errorf("the application path should be absolute: %v", parts)
	}
	// the fallback starts a new instance with the path on its command line
	again := argvForAgain([]string{"open", "-a", "../X.app", "/tmp/x.csrload"}, "/tmp/x.csrload", "/tmp")
	if len(again) != 6 || again[0] != "open" || again[1] != "-n" || again[2] != "-a" || again[5] != "/tmp/x.csrload" {
		t.Errorf("fallback should use --args: %v", again)
	}
	if argvForAgain([]string{"open", "-n", "-a", "../X.app", "--args", "/tmp/x.csrload"}, "/tmp/x.csrload", "/tmp") != nil {
		t.Error("the --args form must not fall back to itself")
	}
	if argvForAgain([]string{"/usr/bin/myapp", "{load}"}, "/tmp/x.csrload", "/tmp") != nil {
		t.Error("a command with {load} must not fall back")
	}
	parts, note = argvFor("chambersim {load}", "/tmp/x.csrload", "/tmp")
	if len(parts) != 2 || parts[1] != "/tmp/x.csrload" || note != "" {
		t.Errorf("a {load} placeholder must be substituted: %v %q", parts, note)
	}
}

// ChamberSim's propellant library is read straight from data/propellants/*.json, located by walking
// up from the configured ChamberSim home (the app does not have to be running).
func TestPropellantLibraryFromChamberSimData(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "ChamberSim-Reloaded")
	appFile := filepath.Join(repo, "build", "debug", "ChamberSimReloaded.app")
	dataDir := filepath.Join(repo, "data", "propellants")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(appFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(appFile, []byte("app"), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := `[{"mname":"Vihtavuori","pname":"N568","pcd":907,"pc":1580,"Qex":3850,"Ba":0.4754,"k":1.23}]`
	if err := os.WriteFile(filepath.Join(dataDir, "vihtavuori.json"), []byte(lib), 0o644); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(tmp, "logbook-root")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Apps.ChamberSim = config.Program{Home: filepath.Dir(appFile), Binary: filepath.Base(appFile)}
	srv := &Server{Store: store.New(root), Config: cfg}
	got := srv.propellantsDir()
	if got != dataDir {
		t.Fatalf("propellantsDir = %q, want %q", got, dataDir)
	}
	list := loadPropellantLibrary(got)
	if len(list) != 1 {
		t.Fatalf("library records = %d: %+v", len(list), list)
	}
	r := list[0]
	if r.MName != "Vihtavuori" || r.PName != "N568" || r.BulkDensityKgM3 == nil || *r.BulkDensityKgM3 != 907 {
		t.Errorf("record = %+v", r)
	}
	if r.MaterialDensityKgM3 == nil || *r.MaterialDensityKgM3 != 1580 || r.EnergyKJkg == nil || *r.EnergyKJkg != 3850 {
		t.Errorf("record densities/energy = %+v", r)
	}
	if r.Source != "ChamberSim library" {
		t.Errorf("record source = %q", r.Source)
	}
}

// ChamberSim's projectile library is read straight from data/projectiles/*.json, located beside
// the propellant library; the bullet make, model, mass, diameter, length and BCs are kept.
func TestProjectileLibraryFromChamberSimData(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "ChamberSim-Reloaded")
	appFile := filepath.Join(repo, "build", "debug", "ChamberSimReloaded.app")
	dataDir := filepath.Join(repo, "data", "projectiles")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(appFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(appFile, []byte("app"), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := `[{"mname":"Berger","pname":"BT Target, Target 24425","caliber":".243","gdia":6.17,"glen":26.7,"gmass":90,"gpressure":250,"gtailtype":2,"gtaildiaA":6.17,"gtailh":2.8,"g1bc":0.409,"g7bc":0.21}]`
	if err := os.WriteFile(filepath.Join(dataDir, "berger.json"), []byte(lib), 0o644); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(tmp, "logbook-root")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Apps.ChamberSim = config.Program{Home: filepath.Dir(appFile), Binary: filepath.Base(appFile)}
	srv := &Server{Store: store.New(root), Config: cfg}
	got := srv.projectilesDir()
	if got != dataDir {
		t.Fatalf("projectilesDir = %q, want %q", got, dataDir)
	}
	list := loadBulletLibrary(got)
	if len(list) != 1 {
		t.Fatalf("library records = %d: %+v", len(list), list)
	}
	r := list[0]
	if r.MName != "Berger" || r.PName != "BT Target, Target 24425" {
		t.Errorf("record = %+v", r)
	}
	if r.MassGr == nil || *r.MassGr != 90 || r.DiameterMm == nil || *r.DiameterMm != 6.17 {
		t.Errorf("mass/diameter = %+v", r)
	}
	if r.LengthMm == nil || *r.LengthMm != 26.7 || r.G1BC == nil || *r.G1BC != 0.409 || r.G7BC == nil || *r.G7BC != 0.21 {
		t.Errorf("length/BCs = %+v", r)
	}
	if r.TailType == nil || *r.TailType != 2 || r.TailLengthMm == nil || *r.TailLengthMm != 2.8 {
		t.Errorf("tail = %+v", r)
	}
	if r.Source != "ChamberSim library" {
		t.Errorf("record source = %q", r.Source)
	}

	// the endpoint serves the same library for the page
	req := httptest.NewRequest("GET", "/api/projectiles", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("/api/projectiles status = %d: %s", w.Code, w.Body.String())
	}
	var served BulletLibrary
	if err := json.Unmarshal(w.Body.Bytes(), &served); err != nil {
		t.Fatalf("/api/projectiles JSON: %v", err)
	}
	if served.Source != dataDir || len(served.Projectiles) != 1 || served.Projectiles[0].PName != "BT Target, Target 24425" {
		t.Errorf("/api/projectiles = %+v", served)
	}
}

// ChamberSim's caliber library is read from data/calibers/*.json so the page can relate a
// cartridge name (6.5 Creedmoor) to its bore and bullet groove diameters (6.5 -> 6.71 mm).
func TestCaliberLibraryFromChamberSimData(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "ChamberSim-Reloaded")
	appFile := filepath.Join(repo, "build", "debug", "ChamberSimReloaded.app")
	dataDir := filepath.Join(repo, "data", "calibers")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(appFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(appFile, []byte("app"), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := `{"cipname":"6.5 Creedmoor","c_F":6.5,"c_Z":6.71,"G1":6.72,"ciptype":"1 rimless"}`
	if err := os.WriteFile(filepath.Join(dataDir, "6-5-creedmoor.json"), []byte(lib), 0o644); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(tmp, "logbook-root")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Apps.ChamberSim = config.Program{Home: filepath.Dir(appFile), Binary: filepath.Base(appFile)}
	srv := &Server{Store: store.New(root), Config: cfg}
	got := srv.calibersDir()
	if got != dataDir {
		t.Fatalf("calibersDir = %q, want %q", got, dataDir)
	}
	list := loadCaliberLibrary(got)
	if len(list) != 1 {
		t.Fatalf("library records = %d: %+v", len(list), list)
	}
	r := list[0]
	if r.CIPName != "6.5 Creedmoor" || r.BoreMm == nil || *r.BoreMm != 6.5 || r.GrooveMm == nil || *r.GrooveMm != 6.71 {
		t.Errorf("caliber record = %+v", r)
	}
	if r.BulletDiaG1Mm == nil || *r.BulletDiaG1Mm != 6.72 {
		t.Errorf("caliber G1 bullet diameter = %+v", r)
	}

	req := httptest.NewRequest("GET", "/api/calibers", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("/api/calibers status = %d: %s", w.Code, w.Body.String())
	}
	var served CaliberLibrary
	if err := json.Unmarshal(w.Body.Bytes(), &served); err != nil {
		t.Fatalf("/api/calibers JSON: %v", err)
	}
	if served.Source != dataDir || len(served.Calibers) != 1 || served.Calibers[0].CIPName != "6.5 Creedmoor" {
		t.Errorf("/api/calibers = %+v", served)
	}
}

// A program is its home folder plus binary name; a blank binary finds the program's usual name in
// the folder, and a bare name without a home is left for PATH to resolve.
func TestResolveProgramBinary(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "logbook")
	grtHome := filepath.Join(tmp, "grt_win")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(grtHome, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(grtHome, "GordonsReloadingTool.exe")
	if err := os.WriteFile(exe, []byte("exe"), 0o755); err != nil {
		t.Fatal(err)
	}
	csHome := filepath.Join(tmp, "chambersim")
	app := filepath.Join(csHome, "ChamberSimReloaded.app")
	if err := os.MkdirAll(app, 0o755); err != nil {
		t.Fatal(err)
	}
	qlHome := filepath.Join(tmp, "QuickLOAD")
	if err := os.MkdirAll(qlHome, 0o755); err != nil {
		t.Fatal(err)
	}
	qlExe := filepath.Join(qlHome, "QLOADFW.EXE")
	if err := os.WriteFile(qlExe, []byte("exe"), 0o755); err != nil {
		t.Fatal(err)
	}
	gmpHome := filepath.Join(tmp, "gmp")
	if err := os.MkdirAll(gmpHome, 0o755); err != nil {
		t.Fatal(err)
	}
	gmpExe := filepath.Join(gmpHome, "GMP")
	if err := os.WriteFile(gmpExe, []byte("exe"), 0o755); err != nil {
		t.Fatal(err)
	}
	srv := &Server{Store: store.New(root), Config: config.Default()}

	if got := srv.resolveProgramBinary("grt", config.Program{Home: grtHome, Binary: "GordonsReloadingTool.exe"}); got != exe {
		t.Errorf("home + binary = %q, want %q", got, exe)
	}
	if got := srv.resolveProgramBinary("grt", config.Program{Home: grtHome}); got != exe {
		t.Errorf("home with blank binary = %q, want %q", got, exe)
	}
	if got := srv.resolveProgramBinary("chambersim", config.Program{Home: csHome}); got != app {
		t.Errorf("ChamberSim .app discovery = %q, want %q", got, app)
	}
	if got := srv.resolveProgramBinary("quickload", config.Program{Home: qlHome}); got != qlExe {
		t.Errorf("QuickLOAD QLOADFW.EXE discovery = %q, want %q", got, qlExe)
	}
	if got := srv.resolveProgramBinary("gmp", config.Program{Home: gmpHome}); got != gmpExe {
		t.Errorf("GMP binary discovery = %q, want %q", got, gmpExe)
	}
	if got := srv.resolveProgramBinary("grt", config.Program{Binary: "GordonsReloadingTool"}); got != "GordonsReloadingTool" {
		t.Errorf("bare binary should stay for PATH lookup, got %q", got)
	}
	if got := srv.resolveProgramBinary("grt", config.Program{}); got != "" {
		t.Errorf("empty program should resolve to nothing, got %q", got)
	}
}

// Open in… chooses the program from the load source/extension and launches the configured binary
// with the load path. An unconfigured program gives a clear error instead of launching nothing.
func TestOpenInProgramUsesConfiguredProgram(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell script as the fake program")
	}
	tmp := t.TempDir()
	root := filepath.Join(tmp, "logbook")
	grtHome := filepath.Join(tmp, "grt_win")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(grtHome, 0o755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(grtHome, "GordonsReloadingTool")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gmpHome := filepath.Join(tmp, "gmp")
	if err := os.MkdirAll(gmpHome, 0o755); err != nil {
		t.Fatal(err)
	}
	gmpScript := filepath.Join(gmpHome, "GMP")
	if err := os.WriteFile(gmpScript, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Apps.GRT = config.Program{Home: grtHome, Binary: "GordonsReloadingTool"}
	cfg.Apps.GMP = config.Program{Home: gmpHome, Binary: "GMP"}
	srv := &Server{Store: store.New(root), Config: cfg}

	note, err := srv.openInProgram("grt", filepath.Join(tmp, "sample.grtload"))
	if err != nil {
		t.Fatalf("openInProgram(grt): %v", err)
	}
	if !strings.Contains(note, "GRT opened sample.grtload") {
		t.Errorf("note = %q", note)
	}
	note, err = srv.openInProgram("gmp", filepath.Join(tmp, "sample.grtload"))
	if err != nil {
		t.Fatalf("openInProgram(gmp): %v", err)
	}
	if !strings.Contains(note, "GMP opened sample.grtload") {
		t.Errorf("GMP note = %q", note)
	}
	if _, err := srv.openInProgram("quickload", ""); err == nil || !strings.Contains(err.Error(), "QuickLoad") {
		t.Errorf("unconfigured QuickLoad should fail with its name, got %v", err)
	}

	roles := []struct{ path, source, want string }{
		{"a.grtload", "", "grt"},
		{"a.csrload", "", "chambersim"},
		{"a.dat", "", "quickload"},
		{"any.bin", "grt", "grt"},
		{"a.grtload", "manual", "grt"},
		{"a.bin", "manual", "chambersim"},
	}
	roles = append(roles,
		struct{ path, source, want string }{"a.grtload", "gmp", "gmp"},
		struct{ path, source, want string }{"any.bin", "gmp", "gmp"},
	)
	for _, c := range roles {
		if got := programRoleForLoad(c.path, c.source); got != c.want {
			t.Errorf("programRoleForLoad(%q, %q) = %q, want %q", c.path, c.source, got, c.want)
		}
	}
}
