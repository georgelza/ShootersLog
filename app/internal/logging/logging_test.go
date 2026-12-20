////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   logging
//   Version               :   0.21.0
//   File                  :   logging_test.go
//   Created               :   20 Dec 2026
//   Revised               :   20 Dec 2026 @ 13:45
//
//   The interaction log: a new file per open, level filtering, and changing the level at runtime.
//
//   Functions/Types:
//       func TestOpenWritesFilteredLogAndChangesLevel()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package logging

import (
	"os"
	"strings"
	"testing"
)

func readLog(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestOpenWritesFilteredLogAndChangesLevel(t *testing.T) {
	root := t.TempDir()
	defer Close()
	p, err := Open(root, "debug")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(p, root) || !strings.Contains(p, "logbook_") || !strings.HasSuffix(p, ".log") {
		t.Errorf("log path = %q", p)
	}
	if got := Path(); got != p {
		t.Errorf("Path() = %q, want %q", got, p)
	}
	if got := Level(); got != Debug {
		t.Errorf("Level() = %q, want debug", got)
	}
	Errorf("an error happened")
	Infof("opened entry abc")
	Debugf("a debug detail")
	Tracef("a trace detail")
	out := readLog(t, p)
	for _, want := range []string{"ERROR an error happened", "INFO  opened entry abc", "DEBUG a debug detail", "log started: level=debug"} {
		if !strings.Contains(out, want) {
			t.Errorf("log missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "a trace detail") {
		t.Errorf("trace should be filtered at debug level:\n%s", out)
	}

	old, now := SetLevel("trace")
	if old != Debug || now != Trace {
		t.Errorf("SetLevel = %s -> %s", old, now)
	}
	Tracef("now visible")
	out = readLog(t, p)
	if !strings.Contains(out, "log level changed: debug -> trace") || !strings.Contains(out, "TRACE now visible") {
		t.Errorf("trace level change not logged:\n%s", out)
	}

	old, now = SetLevel("error")
	if old != Trace || now != Error {
		t.Errorf("SetLevel = %s -> %s", old, now)
	}
	Infof("info hidden now")
	Errorf("still an error")
	out = readLog(t, p)
	if !strings.Contains(out, "log level changed: trace -> error") || !strings.Contains(out, "ERROR still an error") {
		t.Errorf("error level change/error not logged:\n%s", out)
	}
	if strings.Contains(out, "info hidden now") {
		t.Errorf("info should be filtered at error level:\n%s", out)
	}

	// a second Open starts a new file with a fresh level
	p2, err := Open(root, "info")
	if err != nil {
		t.Fatal(err)
	}
	if p2 == p {
		t.Error("a new Open should create a new log file")
	}
	Infof("second run")
	if out2 := readLog(t, p2); !strings.Contains(out2, "INFO  second run") {
		t.Errorf("second log missing line:\n%s", out2)
	}
	if !ValidLevel("trace") || ValidLevel("bogus") || NormalizeLevel("bogus") != Info {
		t.Error("level validation/normalization failed")
	}
}
