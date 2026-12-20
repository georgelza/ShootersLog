////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   main
//   Version               :   0.21.0
//   File                  :   pickdirs_other.go
//   Created               :   18 Dec 2026
//   Revised               :   18 Dec 2026
//
//   The folder panel for importing entry data packs on Windows and Linux: the platform dialog picks
//   one folder (which may be an entry pack or a folder holding several entry folders).
//
//   Functions/Types:
//       func (App) pickEntryDirs()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

//go:build !darwin

package main

import wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

// pickEntryDirs asks for a folder; an empty slice means cancelled.
func (a *App) pickEntryDirs() ([]string, error) {
	if a.ctx == nil {
		return nil, nil
	}
	dir, err := wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:            "Import entry data packs (select an entry folder, or a folder holding entries)",
		DefaultDirectory: a.root,
	})
	if err != nil || dir == "" {
		return nil, err
	}
	return []string{dir}, nil
}
