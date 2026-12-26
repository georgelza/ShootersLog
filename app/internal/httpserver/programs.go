////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.22.7.1
//   File                  :   programs.go
//   Created               :   20 Dec 2026
//   Revised               :   22 Dec 2026 @ 16:40
//
//   Launching a load file in the program that made it: the program's folder and binary come from
//   Settings (apps.chambersim, apps.grt, apps.gmp, apps.quickload), and .app bundles on macOS are
//   opened through LaunchServices so an already-running copy comes to the front. GMP (GRT Multi
//   Platform) reads the same .grtload files as GRT and is selected explicitly with source "gmp".
//
//   Functions/Types:
//       func programRoleForLoad()
//       func defaultBinaryNames()
//       func (Server) programForRole()
//       func (Server) resolveProgramBinary()
//       func (Server) openInProgram()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"logbook/internal/config"
)

// programRoleForLoad picks the program from the load's source when it is one of the known
// reloading tools, otherwise from its extension, otherwise ChamberSim (the original default).
// A .grtload defaults to GRT; GMP is chosen explicitly by sending source "gmp".
func programRoleForLoad(path, source string) string {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "chambersim", "grt", "gmp", "quickload":
		return strings.ToLower(strings.TrimSpace(source))
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".grtload":
		return "grt"
	case ".slload":
		return ""
	case ".dat":
		return "quickload"
	default:
		return "chambersim"
	}
}

func defaultBinaryNames(role string) []string {
	switch role {
	case "chambersim":
		return []string{
			"ChamberSimReloaded.app", "ChamberSimReloaded.exe", "chambersim-reloaded",
			"ChamberSimReloaded", "chambersim-reloaded.AppImage", "ChamberSimReloaded.AppImage",
		}
	case "grt":
		return []string{
			"GordonsReloadingTool.exe", "GordonsReloadingTool", "GordonsReloadingTool.AppImage",
		}
	case "gmp":
		return []string{
			"GRTMultiPlatform.app", "GRTMultiPlatform.exe", "GRTMultiPlatform", "grtmultiplatform",
			"GMP.exe", "gmp.exe", "GMP", "gmp", "GMP.app", "GRTMultiPlatform.AppImage", "GMP.AppImage", "gmp.AppImage",
		}
	case "quickload":
		return []string{"QLOADFW.EXE", "qloadfw.exe", "QuickLoad.exe", "QuickLoad", "quickload"}
	}
	return nil
}

func programRoleKeyword(role string) string {
	switch role {
	case "chambersim":
		return "chambersim"
	case "grt":
		return "gordonsreloadingtool"
	case "gmp":
		return "grtmultiplatform"
	case "quickload":
		return "qload"
	}
	return ""
}

// programForRole returns the configured program and its display label.
func (s *Server) programForRole(role string) (config.Program, string, bool) {
	if s.Config == nil {
		return config.Program{}, "", false
	}
	switch role {
	case "chambersim":
		return s.Config.Apps.ChamberSim, "ChamberSim", true
	case "grt":
		return s.Config.Apps.GRT, "GRT", true
	case "gmp":
		return s.Config.Apps.GMP, "GMP", true
	case "quickload":
		return s.Config.Apps.QuickLoad, "QuickLoad", true
	}
	return config.Program{}, "", false
}

// resolveProgramBinary turns the home + binary pair into the path to launch. When Binary is blank
// it looks for the program's usual executable name in Home; when Home is blank a binary name is
// left alone so the operating system's PATH can resolve it.
func (s *Server) resolveProgramBinary(role string, p config.Program) string {
	root := ""
	if s.Store != nil {
		root = s.Store.Root
	}
	home := strings.TrimSpace(p.Home)
	bin := strings.TrimSpace(p.Binary)
	if home != "" {
		h := expandPath(home, root)
		// tolerate a home field that points straight at the executable/bundle
		if info, err := os.Stat(h); err == nil && !info.IsDir() {
			return absIfPossible(h)
		}
		if bin != "" {
			if filepath.IsAbs(bin) || strings.HasPrefix(bin, "~") {
				return absIfPossible(expandPath(bin, root))
			}
			joined := filepath.Join(h, bin)
			if _, err := os.Stat(joined); err == nil {
				return absIfPossible(joined)
			}
			// a relative binary with a folder in it may instead be relative to the logbook root
			if strings.ContainsAny(bin, `/\`) {
				fromRoot := expandPath(bin, root)
				if _, err := os.Stat(fromRoot); err == nil {
					return absIfPossible(fromRoot)
				}
			}
			return absIfPossible(joined)
		}
		for _, name := range defaultBinaryNames(role) {
			candidate := filepath.Join(h, name)
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				return absIfPossible(candidate)
			}
		}
		// No usual name matched: look for a single likely executable/bundle in the folder.
		ents, err := os.ReadDir(h)
		if err == nil {
			keyword := programRoleKeyword(role)
			var matches []string
			for _, e := range ents {
				name := e.Name()
				if strings.HasPrefix(name, ".") {
					continue
				}
				low := strings.ToLower(name)
				full := filepath.Join(h, name)
				if e.IsDir() {
					if strings.HasSuffix(low, ".app") &&
						(keyword == "" || strings.Contains(low, keyword)) {
						return absIfPossible(full)
					}
					continue
				}
				info, err := e.Info()
				if err != nil {
					continue
				}
				executable := strings.HasSuffix(low, ".exe") || strings.HasSuffix(low, ".appimage") ||
					(runtime.GOOS != "windows" && info.Mode()&0o111 != 0)
				if executable && (keyword == "" || strings.Contains(low, keyword)) {
					matches = append(matches, full)
				}
			}
			if len(matches) == 1 {
				return absIfPossible(matches[0])
			}
		}
		return ""
	}
	if bin != "" {
		if filepath.IsAbs(bin) || strings.HasPrefix(bin, "~") ||
			strings.ContainsAny(bin, `/\`) {
			return absIfPossible(expandPath(bin, root))
		}
		return bin // exec.LookPath in startCommand resolves a bare name
	}
	return ""
}

func absIfPossible(p string) string {
	if p == "" {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// openInProgram launches the program configured for role with loadPath as its document. macOS
// .app bundles go through `open -a` first (bringing an existing instance to the front) and fall
// back to `open -n -a ... --args` when LaunchServices refuses the document request.
func (s *Server) openInProgram(role, loadPath string) (string, error) {
	if role == "" {
		return "", fmt.Errorf("a .slload load belongs to ShootersLog — there is no external program to open it")
	}
	p, label, ok := s.programForRole(role)
	if !ok {
		return "", fmt.Errorf("unknown program %q", role)
	}
	binary := s.resolveProgramBinary(role, p)
	if binary == "" {
		return "", fmt.Errorf("no %s program configured in Settings (apps.%s)", label, strings.ToLower(role))
	}
	isMacApp := runtime.GOOS == "darwin" && strings.HasSuffix(strings.ToLower(binary), ".app")
	var parts []string
	var note string
	if isMacApp {
		parts = []string{"open", "-a", binary}
		if loadPath != "" {
			parts = append(parts, loadPath)
			note = label + " opened " + filepath.Base(loadPath)
		} else {
			note = label + " launched"
		}
	} else {
		parts = []string{binary}
		if loadPath != "" {
			parts = append(parts, loadPath)
			note = label + " opened " + filepath.Base(loadPath)
		} else {
			note = label + " launched"
		}
	}
	if n, err := startCommand(parts, note); err == nil {
		return n, nil
	} else if isMacApp {
		again := []string{"open", "-n", "-a", binary}
		againNote := label + " launched"
		if loadPath != "" {
			again = append(again, "--args", loadPath)
			againNote = label + " launched with " + filepath.Base(loadPath)
		}
		if n2, err2 := startCommand(again, againNote); err2 == nil {
			return n2, nil
		}
		return "", err
	} else {
		return "", err
	}
}
