////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   main
//   Version               :   0.21.0
//   File                  :   menu_title_other.go
//   Created               :   20 Dec 2026
//   Revised               :   20 Dec 2026 @ 13:30
//
//   The Preferences… title fix is macOS-only; other platforms keep the menu label as written.
//
//   Functions/Types:
//       func fixPreferencesMenuItem()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

//go:build !darwin

package main

func fixPreferencesMenuItem() {}
