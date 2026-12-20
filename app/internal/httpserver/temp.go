////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.21.0
//   File                  :   temp.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   Temporary files for uploads: written outside the entry, removed after the import.
//
//   Functions/Types:
//       func osCreateTemp()
//       func tempName()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"os"
	"path/filepath"
)

func osCreateTemp(ext string) (*os.File, error) {
	return os.CreateTemp("", "logbook-*"+ext)
}

func tempName(f *os.File) string { return filepath.Base(f.Name()) }
