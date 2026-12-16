////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   main
//   Version               :   0.21.0
//   File                  :   bindings_mode.go
//   Created               :   15 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   Build-tag switch for the throw-away build the Wails CLI runs to write its bindings; it must not touch the
//   logbook on disk.
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

//go:build bindings

package main

// bindingsOnly is true for the throw-away build the Wails CLI runs to write its JavaScript bindings:
// in that build main() must not touch the logbook on disk — it would otherwise create a config.json
// and an index.json wherever the build happened to run.
const bindingsOnly = true
