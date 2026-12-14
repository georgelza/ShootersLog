/*
 * This file is part of ChamberSim Reloaded.
 *
 * Copyright (C) 2026 Schildkroet
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package config

import (
	"os"
	"path/filepath"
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
