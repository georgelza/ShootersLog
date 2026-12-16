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
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"path/filepath"
	"testing"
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
