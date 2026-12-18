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
//       func (a *App) saveReportPDF()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

//go:build !darwin

package main

import (
	"fmt"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// printReport prints the window's page through the platform's print dialog.
func (a *App) printReport() error {
	if a.ctx == nil {
		return fmt.Errorf("no window")
	}
	wailsruntime.WindowPrint(a.ctx)
	return nil
}

// saveReportPDF is the macOS WebKit print-to-PDF path; elsewhere the print dialog's own PDF printer
// does that job.
func (a *App) saveReportPDF(path string) error {
	return fmt.Errorf("saving a report as PDF is available on macOS; use File ▸ Print and choose a PDF printer")
}
