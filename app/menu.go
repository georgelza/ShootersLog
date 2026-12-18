////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   main
//   Version               :   0.21.0
//   File                  :   menu.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   The menu bar: Shooterslog, File, Edit, Tools, Window and Help.
//
//   Functions/Types:
//       func (App) menu()
//       func (App) emit()
//       func (App) warn()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package main

import (
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// menu is the window's menu bar.
//
// On macOS the *first* submenu is the application menu, whatever it is called — which is why the
// File items were showing up under the program's name: the File submenu was first. The application
// menu is therefore declared first and explicitly ("Shooterslog": Preferences, Reload, Quit),
// followed by File (new, open, save, save as, print), Edit, Tools, Window and Help.
func (a *App) menu() *menu.Menu {
	application := menu.NewMenuFromItems(
		menu.Text("Preferences…", keys.CmdOrCtrl(","), func(*menu.CallbackData) {
			// the page shows the settings screen: config.json, edited in the window itself
			a.emit("preferences")
		}),
		menu.Text("Reload Configuration", nil, func(*menu.CallbackData) {
			a.ReloadConfiguration()
		}),
		menu.Separator(),
		menu.Text("Quit Shooterslog", keys.CmdOrCtrl("q"), func(*menu.CallbackData) {
			if a.ctx != nil {
				wailsruntime.Quit(a.ctx)
			}
		}),
	)
	file := menu.NewMenuFromItems(
		menu.Text("New Entry", keys.CmdOrCtrl("n"), func(*menu.CallbackData) {
			a.emit("new-entry")
		}),
		menu.Text("Open…", keys.CmdOrCtrl("o"), func(*menu.CallbackData) {
			// a folder: the logbook itself, or one entry. In its own goroutine, so a cancelled
			// panel cannot hold the menu.
			go func() {
				if _, err := a.Open(); err != nil {
					a.warn("Could not open that folder", err.Error())
				}
			}()
		}),
		menu.Text("Rifles…", nil, func(*menu.CallbackData) {
			a.emit("rifles")
		}),
		menu.Separator(),
		menu.Text("Save", keys.CmdOrCtrl("s"), func(*menu.CallbackData) {
			a.emit("save")
		}),
		menu.Text("Save As…", keys.Combo("s", keys.CmdOrCtrlKey, keys.ShiftKey), func(*menu.CallbackData) {
			a.emit("save-as")
		}),
		menu.Separator(),
		menu.Text("Print…", keys.CmdOrCtrl("p"), func(*menu.CallbackData) {
			a.emit("print")
		}),
	)
	// Export is a submenu: Entry… and Rifle… both ask for the format (PDF, RTF, Word) next; Rifle…
	// first shows the rifle list. Overlay is the selected target’s PNG written to output_artefacts/.
	export := menu.NewMenuFromItems(
		menu.Text("Entry…", nil, func(*menu.CallbackData) { a.emit("export-entry") }),
		menu.Text("Rifle…", nil, func(*menu.CallbackData) { a.emit("export-rifle") }),
		menu.Text("Overlay", nil, func(*menu.CallbackData) { a.emit("export-overlay") }),
	)
	tools := menu.NewMenuFromItems(
		menu.Text("Import Entries…", nil, func(*menu.CallbackData) { a.emit("import-entries") }),
		menu.Text("Import Rifle…", nil, func(*menu.CallbackData) { a.emit("import-rifle") }),
		menu.Separator(),
		menu.SubMenu("Export", export),
	)
	// Window: the report as a tab, and the usual window items. The toolkit's Window-menu role is a
	// whole submenu of its own and cannot carry an extra item, so the items are named here.
	window := menu.NewMenuFromItems(
		menu.Text("Report", keys.CmdOrCtrl("r"), func(*menu.CallbackData) {
			a.emit("report")
		}),
		menu.Separator(),
		menu.Text("Minimize", keys.CmdOrCtrl("m"), func(*menu.CallbackData) {
			if a.ctx != nil {
				wailsruntime.WindowMinimise(a.ctx)
			}
		}),
		menu.Text("Zoom", nil, func(*menu.CallbackData) {
			if a.ctx != nil {
				wailsruntime.WindowToggleMaximise(a.ctx)
			}
		}),
		menu.Text("Full Screen", keys.Combo("f", keys.ControlKey, keys.CmdOrCtrlKey), func(*menu.CallbackData) {
			if a.ctx != nil {
				wailsruntime.WindowFullscreen(a.ctx)
			}
		}),
	)
	help := menu.NewMenuFromItems(
		menu.Text("About Shooterslog", nil, func(*menu.CallbackData) { a.emit("about") }),
		menu.Text("Open Logbook Folder", nil, func(*menu.CallbackData) {
			if err := a.RevealRoot(); err != nil {
				a.warn("Could not open the folder", err.Error())
			}
		}),
	)
	return menu.NewMenuFromItems(
		menu.SubMenu("Shooterslog", application),
		menu.SubMenu("File", file),
		menu.EditMenu(),
		menu.SubMenu("Tools", tools),
		menu.SubMenu("Window", window),
		menu.SubMenu("Help", help),
	)
}

// emit tells the page which menu item was chosen; the page owns what each one does to the record.
func (a *App) emit(action string) {
	if a.ctx == nil {
		return
	}
	wailsruntime.EventsEmit(a.ctx, "menu", action)
}

// warn shows a failure the user can only have caused by choosing a file.
func (a *App) warn(title, message string) {
	if a.ctx == nil {
		return
	}
	_, _ = wailsruntime.MessageDialog(a.ctx, wailsruntime.MessageDialogOptions{
		Type:    wailsruntime.ErrorDialog,
		Title:   title,
		Message: message,
	})
}
