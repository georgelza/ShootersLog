////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shotlog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShotLog_Logbook
//
//   Package               :   main
//   Version               :   0.21.0
//   File                  :   app_mode.go
//   Created               :   15 Dec 2026
//   Revised               :   15 Dec 2026 @ 12:52
//
//   Build-tag switch for the program itself (the bindings build reads the other).
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

//go:build !bindings

package main

// bindingsOnly is false for the program itself.
const bindingsOnly = false
