////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.21.0
//   File                  :   loads_test.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   The command line built for opening a load, including the fallback when the platform refuses the first form.
//
//   Functions/Types:
//       func TestSplitCommand()
//       func TestRunCommandReportsFailure()
//       func TestPropellantLibraryFromChamberSimData()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"os"
	"path/filepath"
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
// up from the configured apps.chambersim path (the app does not have to be running).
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
	cfg.Apps.ChamberSim = "open " + appFile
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
