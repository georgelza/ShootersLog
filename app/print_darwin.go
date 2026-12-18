////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   main
//   Version               :   0.21.0
//   File                  :   print_darwin.go
//   Created               :   15 Dec 2026
//   Revised               :   15 Dec 2026 @ 10:05
//
//   Printing on macOS with the paper and orientation from config.json.
//
//   The toolkits own print call (runtime.WindowPrint) hard-codes NSPaperOrientationLandscape, which is
//   why a portrait setting still came up sideways on the print preview. This asks Cocoa directly with
//   our own NSPrintInfo instead.
//
//   Functions/Types:
//       func (a *App) printReport()
//       func (a *App) saveReportPDF()
//       func printPaper()
//       func paperPoints()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#include <stdlib.h>
int shooterslogPrint(double widthPt, double heightPt, int landscape);
int shooterslogSavePDF(const char *path, double widthPt, double heightPt, int landscape);
*/
import "C"

import (
	"fmt"
	"unsafe"

	"logbook/internal/config"
)

// printReport prints the window's page on the paper config.json names: the paper size in points, the
// orientation as chosen, and no print margins (the report's own @page margin lays it out).
func (a *App) printReport() error {
	if a.ctx == nil {
		return fmt.Errorf("no window")
	}
	width, height, landscape := printPaper(a.config)
	if C.shooterslogPrint(C.double(width), C.double(height), C.int(landscape)) == 0 {
		return fmt.Errorf("the print dialog could not be opened")
	}
	return nil
}

// saveReportPDF writes the window's page straight to path as a PDF, using the same print CSS and
// paper settings as printReport.
func (a *App) saveReportPDF(path string) error {
	if a.ctx == nil {
		return fmt.Errorf("no window")
	}
	if path == "" {
		return fmt.Errorf("no file to save")
	}
	width, height, landscape := printPaper(a.config)
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	if C.shooterslogSavePDF(cpath, C.double(width), C.double(height), C.int(landscape)) == 0 {
		return fmt.Errorf("the PDF could not be written to %s", path)
	}
	return nil
}

// printPaper is the configured paper in points, portrait, and whether it should print landscape.
func printPaper(cfg *config.Config) (float64, float64, int) {
	width, height := paperPoints(cfg)
	landscape := 0
	if cfg != nil && cfg.Report.Orientation == "landscape" {
		landscape = 1
	}
	return width, height, landscape
}

// paperPoints is the paper in PostScript points (1 mm = 72/25.4 pt), portrait: width < height.
func paperPoints(cfg *config.Config) (float64, float64) {
	const mm = 72.0 / 25.4
	size := "A4"
	if cfg != nil && cfg.Report.PageSize != "" {
		size = cfg.Report.PageSize
	}
	switch size {
	case "A3":
		return 297 * mm, 420 * mm
	case "A5":
		return 148 * mm, 210 * mm
	case "Letter":
		return 612, 792
	case "Legal":
		return 612, 1008
	case "Tabloid":
		return 792, 1224
	default: // A4
		return 210 * mm, 297 * mm
	}
}
