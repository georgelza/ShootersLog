////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   main
//   Version               :   0.22.7.1
//   File                  :   app_test.go
//   Created               :   14 Dec 2026
//   Revised               :   25 Dec 2026 @ 16:30
//
//   What the Open panel can be pointed at: an entry, a logbook, or neither.
//
//   Functions/Types:
//       func TestProgramConfiguredForToolsOpen()
//       func TestRevealLoadRefusesMissingFile()
//       func TestDialogStart()
//       func TestClassifyFolder()
//       func TestBrowserInvocation()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"logbook/internal/config"
	"logbook/internal/store"
)

func TestProgramConfiguredForToolsOpen(t *testing.T) {
	a := &App{config: config.Default()}
	for _, role := range []string{"chambersim", "grt", "gmp", "quickload"} {
		if a.programConfigured(role) {
			t.Errorf("%s should not be configured by default", role)
		}
	}
	a.config.Apps.GRT = config.Program{Home: "grt", Binary: "GordonsReloadingTool.exe"}
	if !a.programConfigured("grt") {
		t.Error("grt with home and binary should be configured")
	}
	a.config.Apps.GRT = config.Program{Home: "grt"}
	if a.programConfigured("grt") {
		t.Error("grt without binary should be greyed out")
	}
	a.config.Apps.GMP = config.Program{Home: "gmp", Binary: "GMP.exe"}
	if !a.programConfigured("gmp") {
		t.Error("gmp with home and binary should be configured")
	}
	a.config.Apps.GMP = config.Program{Home: "gmp"}
	if a.programConfigured("gmp") {
		t.Error("gmp without binary should be greyed out")
	}
}

// The configured browser app becomes the platform command that opens a web link; blank uses the
// platform default.
func TestBrowserInvocation(t *testing.T) {
	url := "https://maps.google.com/?q=1,2"
	cases := []struct {
		goos, browser, wantName string
		wantArgs                []string
	}{
		{"darwin", "", "open", []string{url}},
		{"darwin", "Safari", "open", []string{"-a", "Safari", url}},
		{"darwin", "Google Chrome", "open", []string{"-a", "Google Chrome", url}},
		{"darwin", "/Applications/Google Chrome.app", "open", []string{"-a", "/Applications/Google Chrome.app", url}},
		{"darwin", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", []string{url}},
		{"windows", "", "rundll32", []string{"url.dll,FileProtocolHandler", url}},
		{"windows", `C:\Program Files\Google\Chrome\Application\chrome.exe`, `C:\Program Files\Google\Chrome\Application\chrome.exe`, []string{url}},
		{"windows", "chrome.exe", "chrome.exe", []string{url}},
		{"windows", "firefox", "cmd", []string{"/c", "start", "", "firefox", url}},
		{"linux", "", "xdg-open", []string{url}},
		{"linux", "firefox", "firefox", []string{url}},
	}
	for _, c := range cases {
		name, args := browserInvocation(c.goos, c.browser, url)
		if name != c.wantName || strings.Join(args, "|") != strings.Join(c.wantArgs, "|") {
			t.Errorf("%s %q -> %q %q, want %q %q", c.goos, c.browser, name, args, c.wantName, c.wantArgs)
		}
	}
}

func TestRevealLoadRefusesMissingFile(t *testing.T) {
	root := t.TempDir()
	a := &App{root: root, store: store.New(root)}
	if err := a.RevealLoad("entry", ""); err == nil || !strings.Contains(err.Error(), "no file") {
		t.Errorf("empty path error = %v", err)
	}
	if err := a.RevealLoad("entry", "loads/missing.slload"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("missing file error = %v", err)
	}
}

// dialogStart resolves a Settings path to an existing folder for the Browse… panels: a folder
// stays as it is, a file (an app/script/database) opens its containing folder, and relative or ~
// paths are resolved against the logbook root/home. A path that is not there yet falls back to root.
func TestDialogStart(t *testing.T) {
	root := t.TempDir()
	a := &App{root: root}
	sub := filepath.Join(root, "apps", "tool")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(sub, "GordonsReloadingTool")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := a.dialogStart(sub); got != sub {
		t.Errorf("folder start = %q, want %q", got, sub)
	}
	if got := a.dialogStart(exe); got != sub {
		t.Errorf("file start = %q, want its folder %q", got, sub)
	}
	if got := a.dialogStart("apps/tool"); got != sub {
		t.Errorf("relative start = %q, want %q", got, sub)
	}
	if got := a.dialogStart("does/not/exist"); got != root {
		t.Errorf("missing start = %q, want root %q", got, root)
	}
	if got := a.dialogStart(""); got != root {
		t.Errorf("empty start = %q, want root %q", got, root)
	}
}

// A folder Browse… panel pointed at a macOS .app bundle starts inside its Contents/MacOS folder
// (where bundled data such as GRTMultiPlatform.app/Contents/MacOS/Database lives).
func TestFolderDialogStartOpensAppContents(t *testing.T) {
	root := t.TempDir()
	a := &App{root: root}
	app := filepath.Join(root, "GRTMultiPlatform.app")
	macOS := filepath.Join(app, "Contents", "MacOS")
	if err := os.MkdirAll(filepath.Join(macOS, "Database"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := a.folderDialogStart(app); got != macOS {
		t.Errorf("folderDialogStart(.app) = %q, want %q", got, macOS)
	}
	bin := filepath.Join(macOS, "GRTMultiPlatform")
	if err := os.WriteFile(bin, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := a.folderDialogStart(bin); got != macOS {
		t.Errorf("folderDialogStart(exe in app) = %q, want %q", got, macOS)
	}
	if got := a.folderDialogStart(filepath.Join(macOS, "Database")); got != filepath.Join(macOS, "Database") {
		t.Errorf("folderDialogStart(Database) = %q, want itself", got)
	}
}

// The Open panel asks for a folder. Which folder the user points at decides what happens: an entry
// (logbook.json in it) is opened, a logbook (a folder whose data folder holds entries) is adopted,
// and anything else is reported instead of quietly opening nothing.
func TestClassifyFolder(t *testing.T) {
	root := t.TempDir()

	entry := filepath.Join(root, "data", "12122026_Vlakplaas_GLeonard")
	if err := os.MkdirAll(filepath.Join(entry, "source_artefacts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(entry, "logbook.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	if kind, err := classifyFolder(entry); err != nil || kind != KindEntry {
		t.Errorf("an entry folder: %v %v", kind, err)
	}
	if kind, err := classifyFolder(root); err != nil || kind != KindLogbook {
		t.Errorf("a logbook folder: %v %v", kind, err)
	}
	// the entry names its logbook: the folder that holds data/
	if got, err := logbookRootForEntry(entry); err != nil || got != root {
		t.Errorf("the entry's logbook: %q %v, want %q", got, err, root)
	}
	if got, err := logbookRootForEntry(filepath.Join(root, "not-a-logbook", "loose-folder")); err == nil {
		t.Errorf("an entry outside any logbook should be refused: %q", got)
	}

	empty := filepath.Join(root, "not-a-logbook")
	if err := os.MkdirAll(filepath.Join(empty, "loose-folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := classifyFolder(empty); err == nil {
		t.Error("a folder of strangers should be refused, not opened")
	}
	if _, err := classifyFolder(filepath.Join(root, "gone")); err == nil {
		t.Error("a folder that does not exist should be an error")
	}

	// a hidden folder holds no entries: it is not what makes a folder a logbook
	hidden := filepath.Join(root, "hidden")
	if err := os.MkdirAll(filepath.Join(hidden, "data", ".trash", "12122026_x_y"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hidden, "data", ".trash", "12122026_x_y", "logbook.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := classifyFolder(hidden); err == nil {
		t.Error("only a visible folder with a document makes a logbook")
	}
}

// The report export names are safe file names and the format spellings map to the three formats.
func TestReportExportNamesAndFormats(t *testing.T) {
	cases := map[string]string{
		"Rifle_Tika 6.5/Creedmoor": "Rifle_Tika_6.5_Creedmoor",
		"  .hidden?  ":             "hidden",
		"":                         "report",
	}
	for in, want := range cases {
		if got := safeReportFileName(in); got != want {
			t.Errorf("safeReportFileName(%q) = %q, want %q", in, got, want)
		}
	}
	for format, want := range map[string]string{"": "pdf", "PDF": "pdf", "rtf": "rtf", "Word": "docx", "doc": "docx"} {
		got, err := parseReportFormat(format)
		if err != nil || got.id != want {
			t.Errorf("parseReportFormat(%q) = %q, %v; want %q", format, got.id, err, want)
		}
	}
	if _, err := parseReportFormat("exe"); err == nil {
		t.Error("an unknown format should be refused")
	}
}

// Importing accepts several selected entry folders, or a folder that holds several entries (such as
// a copied data/ directory); stray and hidden folders are ignored and duplicates collapse.
func TestExpandEntryDirs(t *testing.T) {
	root := t.TempDir()
	mk := func(rel string) string {
		dir := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "logbook.json"), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	one := mk("backup/entry-one")
	two := mk("backup/entry-two")
	if err := os.MkdirAll(filepath.Join(root, "backup", "not-an-entry"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = mk("backup/.hidden")

	// selecting the parent folder picks up its entry children only
	got := expandEntryDirs([]string{filepath.Join(root, "backup")})
	if len(got) != 2 || got[0] != one || got[1] != two {
		t.Errorf("parent folder -> %v, want [%s %s]", got, one, two)
	}
	// selecting an entry directly and also through its parent does not duplicate it
	got = expandEntryDirs([]string{one, filepath.Join(root, "backup")})
	if len(got) != 2 {
		t.Errorf("direct + parent -> %v", got)
	}
	if got := expandEntryDirs([]string{filepath.Join(root, "backup", "not-an-entry")}); len(got) != 0 {
		t.Errorf("a non-entry folder -> %v", got)
	}
}
