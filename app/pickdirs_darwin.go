////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   main
//   Version               :   0.21.0
//   File                  :   pickdirs_darwin.go
//   Created               :   18 Dec 2026
//   Revised               :   18 Dec 2026
//
//   The native folder panel for importing one or more entry data packs on macOS.
//
//   Functions/Types:
//       func (App) pickEntryDirs()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>
char *shooterslogPickEntryDirs(const char *startDir);
*/
import "C"

import (
	"strings"
	"unsafe"
)

// pickEntryDirs shows a multi-select folder panel; an empty slice means cancelled.
func (a *App) pickEntryDirs() ([]string, error) {
	start := C.CString(a.root)
	defer C.free(unsafe.Pointer(start))
	res := C.shooterslogPickEntryDirs(start)
	if res == nil {
		return nil, nil
	}
	defer C.free(unsafe.Pointer(res))
	raw := C.GoString(res)
	parts := strings.Split(raw, "\x00")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out, nil
}
