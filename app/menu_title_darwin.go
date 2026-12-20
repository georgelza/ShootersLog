////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   main
//   Version               :   0.21.0
//   File                  :   menu_title_darwin.go
//   Created               :   20 Dec 2026
//   Revised               :   20 Dec 2026 @ 13:30
//
//   AppKit rewrites a Preferences… menu item to Settings… (and gives it a gear icon) in apps built
//   against the macOS 13 SDK. Put the Preferences… title back once the window is ready.
//
//   Functions/Types:
//       func fixPreferencesMenuItem()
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
void shooterslogFixPreferencesMenu(void);
*/
import "C"

// fixPreferencesMenuItem restores the application menu's Preferences… item after AppKit's Ventura+
// automatic Settings… rewrite.
func fixPreferencesMenuItem() {
	C.shooterslogFixPreferencesMenu()
}
