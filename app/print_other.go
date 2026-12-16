////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   main
//   Version               :   0.21.0
//   File                  :   print_other.go
//   Created               :   15 Dec 2026
//   Revised               :   15 Dec 2026 @ 10:05
//
//   Printing on Windows and Linux: the toolkit's own print dialog.
//
//   Functions/Types:
//       func (a *App) printReport()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

//go:build !darwin

package main

import wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

// printReport prints the window's page through the platform's print dialog.
func (a *App) printReport() {
	if a.ctx != nil {
		wailsruntime.WindowPrint(a.ctx)
	}
}
