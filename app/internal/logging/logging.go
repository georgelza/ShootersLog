////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   logging
//   Version               :   0.21.0
//   File                  :   logging.go
//   Created               :   20 Dec 2026
//   Revised               :   20 Dec 2026 @ 13:45
//
//   The run's interaction log: each time the program opens, a new logs/logbook_<datetime>.log file
//   is created under the logbook root. Levels are error, info, debug and trace; the active minimum
//   level can be changed in Settings while the program is running.
//
//   Functions/Types:
//       func Open()
//       func Close()
//       func Path()
//       func Level()
//       func SetLevel()
//       func ValidLevel()
//       func NormalizeLevel()
//       func Errorf()
//       func Infof()
//       func Debugf()
//       func Tracef()
//       func Log()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

// Package logging writes ShootersLog's interaction log to <root>/logs/logbook_<datetime>.log.
package logging

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	Error = "error"
	Info  = "info"
	Debug = "debug"
	Trace = "trace"
)

const (
	levelError = iota
	levelInfo
	levelDebug
	levelTrace
)

var levelNames = []string{Error, Info, Debug, Trace}
var levelLabels = []string{"ERROR", "INFO", "DEBUG", "TRACE"}

var (
	mu           sync.Mutex
	logFile      *os.File
	logPath      string
	currentLevel = levelInfo
)

func levelValue(name string) (int, string, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case Error:
		return levelError, Error, true
	case Info:
		return levelInfo, Info, true
	case Debug:
		return levelDebug, Debug, true
	case Trace:
		return levelTrace, Trace, true
	default:
		return 0, "", false
	}
}

// ValidLevel says whether name is one of error, info, debug or trace.
func ValidLevel(name string) bool {
	_, _, ok := levelValue(name)
	return ok
}

// NormalizeLevel returns a valid lower-case level, falling back to info.
func NormalizeLevel(name string) string {
	if _, n, ok := levelValue(name); ok {
		return n
	}
	return Info
}

// Open creates a fresh logs/logbook_<datetime>.log under root and makes it the active log. Any
// previous log file is closed. The level is set from lvl (invalid values become info). It returns
// the new log file's path.
func Open(root, lvl string) (string, error) {
	_, name, ok := levelValue(lvl)
	if !ok {
		name = Info
	}
	lvlVal, _, _ := levelValue(name)

	mu.Lock()
	defer mu.Unlock()
	if logFile != nil {
		_ = logFile.Close()
		logFile = nil
		logPath = ""
	}
	currentLevel = lvlVal
	dir := filepath.Join(root, "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	stamp := time.Now().Format("2006-01-02_15-04-05")
	base := "logbook_" + stamp
	p := filepath.Join(dir, base+".log")
	var f *os.File
	var err error
	for i := 0; i < 100; i++ {
		candidate := p
		if i > 0 {
			candidate = filepath.Join(dir, fmt.Sprintf("%s_%d.log", base, i))
		}
		f, err = os.OpenFile(candidate, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			p = candidate
			break
		}
		if !os.IsExist(err) {
			return "", err
		}
	}
	if f == nil {
		return "", fmt.Errorf("could not create a new log file under %s", dir)
	}
	logFile = f
	logPath = p
	writeLocked(levelInfo, "log started: level=%s file=%s", name, p)
	return p, nil
}

// Close logs the closing line and closes the active file.
func Close() {
	mu.Lock()
	defer mu.Unlock()
	if logFile == nil {
		return
	}
	writeLocked(levelInfo, "log closed")
	_ = logFile.Close()
	logFile = nil
	logPath = ""
}

// Path is the active log file's path, or "" when no log is open.
func Path() string {
	mu.Lock()
	defer mu.Unlock()
	return logPath
}

// Level is the active minimum log level.
func Level() string {
	mu.Lock()
	defer mu.Unlock()
	return levelNames[currentLevel]
}

// SetLevel changes the active minimum level while the program is running and logs the change with
// the new level. It returns the old and new level names.
func SetLevel(lvl string) (string, string) {
	val, name, ok := levelValue(lvl)
	if !ok {
		val, name = levelInfo, Info
	}
	mu.Lock()
	defer mu.Unlock()
	old := levelNames[currentLevel]
	if val == currentLevel {
		return old, old
	}
	currentLevel = val
	// The change line must survive the new threshold too: error when only errors are kept, info
	// for the other three levels.
	lineLevel := levelInfo
	if val == levelError {
		lineLevel = levelError
	}
	writeLocked(lineLevel, "log level changed: %s -> %s", old, name)
	return old, name
}

func writeLocked(lvl int, format string, args ...any) {
	if logFile == nil || lvl > currentLevel {
		return
	}
	msg := fmt.Sprintf(format, args...)
	msg = strings.ReplaceAll(msg, "\r", " ")
	msg = strings.ReplaceAll(msg, "\n", " ")
	_, _ = fmt.Fprintf(logFile, "%s %-5s %s\n", time.Now().Format(time.RFC3339), levelLabels[lvl], msg)
}

// Log writes at a named level; unknown levels are ignored.
func Log(lvl, format string, args ...any) {
	val, _, ok := levelValue(lvl)
	if !ok {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	writeLocked(val, format, args...)
}

// Errorf logs an error (always written unless no log is open).
func Errorf(format string, args ...any) { Log(Error, format, args...) }

// Infof logs a user action or lifecycle event.
func Infof(format string, args ...any) { Log(Info, format, args...) }

// Debugf logs diagnostic detail.
func Debugf(format string, args ...any) { Log(Debug, format, args...) }

// Tracef logs the most detailed diagnostic steps.
func Tracef(format string, args ...any) { Log(Trace, format, args...) }
