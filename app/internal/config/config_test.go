////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   config
//   Version               :   0.22.2
//   File                  :   config_test.go
//   Created               :   14 Dec 2026
//   Revised               :   22 Dec 2026 @ 16:40
//
//   Writing config.json from the preferences screen: a bad save leaves the good file alone.
//
//   Functions/Types:
//       func TestSaveTextRefusesWhatIsNotASettingsFile()
//       func TestSaveTextWritesWhatLoadReadsBack()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The preferences screen writes config.json from text. A bad save must leave the settings that work
// untouched — half-written settings are worse than none, because the program would then use them.
func TestSaveTextRefusesWhatIsNotASettingsFile(t *testing.T) {
	root := t.TempDir()
	good, err := os.ReadFile(Path(root))
	if err == nil {
		t.Fatalf("a fresh folder should have no config.json yet")
	}
	_ = good

	for _, bad := range []string{
		"",
		"   \n",
		"[1, 2, 3]",
		`{"units": `,
		`"just a string"`,
		"null",
	} {
		if err := SaveText(root, []byte(bad)); err == nil {
			t.Errorf("%q should not be accepted as config.json", bad)
		}
		if _, err := os.Stat(Path(root)); err == nil {
			t.Fatalf("%q was written; a rejected save must leave the file alone", bad)
		}
	}
}

func TestSaveTextWritesWhatLoadReadsBack(t *testing.T) {
	root := t.TempDir()
	text := `{
  "root": ".",
  "shooter": "G Leonard",
  "units": { "velocity": "fps", "length": "in" },
  "loads": { "roots": ["../loads"] },
  "somethingNew": { "kept": true }
}`
	if err := SaveText(root, []byte(text)); err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(Path(root))
	if err != nil {
		t.Fatal(err)
	}
	if len(written) == 0 || written[len(written)-1] != '\n' {
		t.Error("the file should end with a newline")
	}
	cfg, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Units["velocity"] != "fps" || cfg.Units["length"] != "in" {
		t.Errorf("units were not kept: %v", cfg.Units)
	}
	if len(cfg.Loads.Roots) != 1 || cfg.Loads.Roots[0] != "../loads" {
		t.Errorf("load folders were not kept: %v", cfg.Loads.Roots)
	}
	if cfg.Shooter != "G Leonard" {
		t.Errorf("shooter = %q", cfg.Shooter)
	}
	// a quantity the file does not name keeps its default, so an older file still opens
	if cfg.Units["wind"] != "m/s" {
		t.Errorf("a missing unit should fall back to the default, got %q", cfg.Units["wind"])
	}
	// an unknown key is the future's business, not a reason to refuse the file
	if raw, err := os.ReadFile(filepath.Join(root, "config.json")); err != nil || len(raw) == 0 {
		t.Errorf("the file is there: %v", err)
	}
}

// The overlay cards have defaults in config.json, and an older file without them still opens with
// the full default lists; a file naming one list keeps the default for the other.
func TestOverlayDefaultsAndPartialSettings(t *testing.T) {
	c := Default()
	if len(c.Overlay.Group) != 5 || c.Overlay.Group[0] != "es" || c.Overlay.Group[4] != "cep" {
		t.Errorf("default group overlay = %v", c.Overlay.Group)
	}
	if len(c.Overlay.Chrono) != 5 || c.Overlay.Chrono[0] != "shots" || c.Overlay.Chrono[4] != "spread" {
		t.Errorf("default chrono overlay = %v", c.Overlay.Chrono)
	}
	root := t.TempDir()
	if err := SaveText(root, []byte(`{"overlay":{"group":["mr","cep"]}}`)); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Overlay.Group) != 2 || loaded.Overlay.Group[0] != "mr" || loaded.Overlay.Group[1] != "cep" {
		t.Errorf("saved group overlay = %v", loaded.Overlay.Group)
	}
	if len(loaded.Overlay.Chrono) != 5 {
		t.Errorf("missing chrono overlay should keep defaults, got %v", loaded.Overlay.Chrono)
	}
}

// Wheel zoom is off unless the settings say otherwise.
func TestWheelZoomDefaultsOffAndPersists(t *testing.T) {
	if Default().WheelZoom {
		t.Error("wheel zoom should default off")
	}
	root := t.TempDir()
	if err := SaveText(root, []byte(`{"wheelZoom":true}`)); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.WheelZoom {
		t.Error("wheelZoom true should persist")
	}
}

// QuickLOAD's .dat and ShootersLog's own .slload extensions are always part of the load picker's
// extensions.
func TestLoadExtensionsAlwaysPresent(t *testing.T) {
	has := func(list []string, want string) bool {
		for _, e := range list {
			if e == want {
				return true
			}
		}
		return false
	}
	def := Default().Loads.Extensions
	for _, want := range []string{".csrload", ".grtload", ".dat", ".slload"} {
		if !has(def, want) {
			t.Errorf("default extensions = %v, want %s", def, want)
		}
	}
	root := t.TempDir()
	if err := SaveText(root, []byte(`{"loads":{"extensions":[".csrload",".grtload"]}}`)); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if !has(cfg.Loads.Extensions, ".dat") || !has(cfg.Loads.Extensions, ".slload") || len(cfg.Loads.Extensions) != 4 {
		t.Errorf("old extensions should gain .dat and .slload: %v", cfg.Loads.Extensions)
	}
}

// The Getting Started dialog is shown once: welcomeSeen defaults false and persists when set.
func TestWelcomeSeenDefaultsFalseAndPersists(t *testing.T) {
	if Default().WelcomeSeen {
		t.Error("welcomeSeen should default false so a first start shows the guide")
	}
	root := t.TempDir()
	if err := SaveText(root, []byte(`{"welcomeSeen":true}`)); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.WelcomeSeen {
		t.Error("welcomeSeen true should persist")
	}
}

// EntrySort defaults to newest date first and only accepts the supported orderings.
func TestEntrySortDefaultAndNormalization(t *testing.T) {
	if Default().EntrySort != "date_desc" {
		t.Errorf("default entrySort = %q, want date_desc", Default().EntrySort)
	}
	root := t.TempDir()
	if err := SaveText(root, []byte(`{"entrySort":"location_desc_date_asc"}`)); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(root)
	if err != nil || cfg.EntrySort != "location_desc_date_asc" {
		t.Errorf("saved entrySort = %q, err %v", cfg.EntrySort, err)
	}
	if err := SaveText(root, []byte(`{"entrySort":"bogus"}`)); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load(root)
	if err != nil || cfg.EntrySort != "date_desc" {
		t.Errorf("invalid entrySort should fall back to date_desc, got %q, err %v", cfg.EntrySort, err)
	}
}

// LogLevel defaults to info and must be one of error, info, debug or trace.
func TestLogLevelDefaultsAndNormalizes(t *testing.T) {
	if Default().LogLevel != "info" {
		t.Errorf("default log level = %q, want info", Default().LogLevel)
	}
	root := t.TempDir()
	if err := SaveText(root, []byte(`{"logLevel":"trace"}`)); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(root)
	if err != nil || cfg.LogLevel != "trace" {
		t.Errorf("saved log level = %q, err %v", cfg.LogLevel, err)
	}
	if err := SaveText(root, []byte(`{"logLevel":"verbose"}`)); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load(root)
	if err != nil || cfg.LogLevel != "info" {
		t.Errorf("invalid log level should fall back to info, got %q, err %v", cfg.LogLevel, err)
	}
}

// An older config.json holds apps as command strings, and a folder value is a valid GRT home.
// Load migrates them into home + binary; Save writes the two-field form.
func TestLegacyProgramStringsMigrateToHomeAndBinary(t *testing.T) {
	root := t.TempDir()
	appDir := filepath.Join(root, "ChamberSim-Reloaded", "build", "debug")
	appFile := filepath.Join(appDir, "ChamberSimReloaded.app")
	if err := os.MkdirAll(appFile, 0o755); err != nil {
		t.Fatal(err)
	}
	grtDir := filepath.Join(root, "grt_win")
	if err := os.MkdirAll(grtDir, 0o755); err != nil {
		t.Fatal(err)
	}
	text := `{
  "apps": {
    "chambersim": "open ChamberSim-Reloaded/build/debug/ChamberSimReloaded.app",
    "grt": "grt_win",
    "gmp": "GMP.exe",
    "quickload": "QuickLoad.exe"
  }
}`
	if err := SaveText(root, []byte(text)); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Apps.ChamberSim.Home != filepath.Join("ChamberSim-Reloaded", "build", "debug") ||
		cfg.Apps.ChamberSim.Binary != "ChamberSimReloaded.app" {
		t.Errorf("chambersim migration = %+v", cfg.Apps.ChamberSim)
	}
	if cfg.Apps.GRT.Home != "grt_win" || cfg.Apps.GRT.Binary != "" {
		t.Errorf("grt folder migration = %+v", cfg.Apps.GRT)
	}
	if cfg.Apps.QuickLoad.Home != "" || cfg.Apps.QuickLoad.Binary != "QuickLoad.exe" {
		t.Errorf("quickload migration = %+v", cfg.Apps.QuickLoad)
	}
	if cfg.Apps.GMP.Home != "" || cfg.Apps.GMP.Binary != "GMP.exe" {
		t.Errorf("gmp migration = %+v", cfg.Apps.GMP)
	}
	if err := cfg.Save(root); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(Path(root))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"home": "grt_win"`) ||
		!strings.Contains(string(raw), `"binary": "ChamberSimReloaded.app"`) {
		t.Errorf("saved config should hold the two-field programs:\n%s", raw)
	}
}

// Source choices are normalised on load, and the two-field program objects read back intact.
func TestProgramObjectsAndDataSourceChoices(t *testing.T) {
	root := t.TempDir()
	text := `{
  "apps": {
    "grt": { "home": "../grt_win", "binary": "GordonsReloadingTool.exe" },
    "gmp": { "home": "../gmp", "binary": "GMP" }
  },
  "dataSources": {
    "projectiles": "grt",
    "calibers": "bogus",
    "propellants": "",
    "grtSQLite": " ../grt_win/GordonsReloadingTool.plain.db ",
    "gmpData": " /Applications/GRTMultiPlatform.app/Contents/MacOS/Database ",
    "grtProjectiles": "",
    "chambersim": ""
  }
}`
	if err := SaveText(root, []byte(text)); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Apps.GRT.Home != "../grt_win" || cfg.Apps.GRT.Binary != "GordonsReloadingTool.exe" {
		t.Errorf("program object = %+v", cfg.Apps.GRT)
	}
	if cfg.Apps.GMP.Home != "../gmp" || cfg.Apps.GMP.Binary != "GMP" {
		t.Errorf("gmp program object = %+v", cfg.Apps.GMP)
	}
	if cfg.DataSources.Projectiles != "grt" {
		t.Errorf("projectiles source = %q", cfg.DataSources.Projectiles)
	}
	if cfg.DataSources.Calibers != "auto" || cfg.DataSources.Propellants != "auto" {
		t.Errorf("invalid/empty sources should be auto: %+v", cfg.DataSources)
	}
	if cfg.DataSources.GRTSQLite != "../grt_win/GordonsReloadingTool.plain.db" {
		t.Errorf("grt SQLite path was not trimmed: %q", cfg.DataSources.GRTSQLite)
	}
	if cfg.DataSources.GMPData != "/Applications/GRTMultiPlatform.app/Contents/MacOS/Database" {
		t.Errorf("gmp data path was not trimmed: %q", cfg.DataSources.GMPData)
	}
}

// GMP is a valid active data source and normalises case like the other choices.
func TestGMPSourceNormalization(t *testing.T) {
	root := t.TempDir()
	if err := SaveText(root, []byte(`{"dataSources":{"projectiles":"GMP","calibers":"gmp","propellants":"bogus"}}`)); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DataSources.Projectiles != "gmp" || cfg.DataSources.Calibers != "gmp" || cfg.DataSources.Propellants != "auto" {
		t.Errorf("sources = %+v", cfg.DataSources)
	}
}
