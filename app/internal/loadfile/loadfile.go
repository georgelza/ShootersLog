////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shotlog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShotLog_Logbook
//
//   Package               :   loadfile
//   Version               :   0.21.0
//   File                  :   loadfile.go
//   Created               :   14 Dec 2026
//   Revised               :   15 Dec 2026 @ 11:27
//
//   Reading a load file: the title, bullet, propellant, charge, COAL and mass from a .csrload or .grtload.
//
//   Functions/Types:
//       type Info struct
//       type input struct
//       type node struct
//       func Read()
//       func applyField()
//       func percentDecode()
//       func urlUnescape()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package loadfile

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	Author    = "George Leonard"
	Email     = "georgelza@gmail.com"
	Version   = "0.21.0"
	Copyright = "Copyright 2026, - G Leonard"
)

// Info is what a load file told us. The names on the left are the logbook's; the names in the
// comments are the ones the file actually uses, taken from a real `.csrload`.
type Info struct {
	Source     string   `json:"source"` // "chambersim" | "grt"
	Path       string   `json:"path"`
	Title      string   `json:"title,omitempty"`
	Caliber    string   `json:"caliber,omitempty"`           // CaliberName
	GunName    string   `json:"gunName,omitempty"`           // GunName
	BulletMake string   `json:"bulletMake,omitempty"`        // projectile/mname
	BulletType string   `json:"bulletModel,omitempty"`       // projectile/pname
	BulletMass *float64 `json:"projectileMass_gr,omitempty"` // caliber/ps (grains) or projectile/mp (grams)
	Propellant string   `json:"propellant,omitempty"`        // propellant/mname + pname
	Charge     *float64 `json:"charge_gr,omitempty"`         // propellant/mc (grams)
	Diameter   *float64 `json:"bulletDiameter_mm,omitempty"` // caliber/Dz or projectile/Dbul
	COALMm     *float64 `json:"coal_mm,omitempty"`           // caliber/oal
	Fields     int      `json:"fields"`                      // how many inputs the file carried
}

const grainsPerGram = 15.4323584

type input struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

type node struct {
	XMLName xml.Name
	Inputs  []input `xml:"input"`
	Vars    []input `xml:"var"`
	Nodes   []node  `xml:",any"`
	Text    string  `xml:",chardata"`
}

// Read parses a load file. Tolerant by design: an unknown element is skipped, a missing field is
// simply absent, and nothing is ever written back.
func Read(path string) (*Info, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var root node
	if err := xml.Unmarshal(b, &root); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	info := &Info{Path: path}
	switch root.XMLName.Local {
	case "ChamberSimReloaded":
		info.Source = "chambersim"
	case "GordonsReloadingTool":
		info.Source = "grt"
	default:
		return nil, fmt.Errorf("%s: not a ChamberSim or GRT load file", filepath.Base(path))
	}

	var fields int
	var walk func(n node, path []string)
	walk = func(n node, path []string) {
		section := strings.ToLower(n.XMLName.Local)
		here := append(path, section)
		if section == "title" {
			if t := strings.TrimSpace(percentDecode(n.Text)); t != "" && info.Title == "" {
				info.Title = t
			}
		}
		apply := func(in input) {
			fields++
			applyField(info, here, strings.ToLower(in.Name), percentDecode(in.Value))
		}
		for _, in := range n.Inputs {
			apply(in)
		}
		for _, in := range n.Vars {
			apply(in)
		}
		for _, child := range n.Nodes {
			walk(child, here)
		}
	}
	walk(root, nil)
	info.Fields = fields
	return info, nil
}

// applyField maps a file's field to ours. The `.csrload` names were read from a real file, so the
// mapping is by name and section; the heuristics at the end catch GRT's spelling.
func applyField(info *Info, path []string, name, value string) {
	in := func(section string) bool {
		for _, p := range path {
			if p == section {
				return true
			}
		}
		return false
	}
	num := func() (float64, bool) {
		v, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		return v, err == nil
	}
	text := strings.TrimSpace(value)

	switch name {
	case "calibername":
		if info.Caliber == "" {
			info.Caliber = text
		}
	case "gunname":
		if info.GunName == "" {
			info.GunName = text
		}
	case "oal":
		if info.COALMm == nil {
			if v, ok := num(); ok && v > 0 {
				info.COALMm = &v
			}
		}
	case "dz", "dbul":
		if info.Diameter == nil {
			if v, ok := num(); ok && v > 0 {
				info.Diameter = &v
			}
		}
	case "ps": // projectile weight, grains
		if info.BulletMass == nil {
			if v, ok := num(); ok && v > 0 {
				info.BulletMass = &v
			}
		}
	case "mp": // projectile mass, grams
		if info.BulletMass == nil {
			if v, ok := num(); ok && v > 0 {
				g := v * grainsPerGram
				info.BulletMass = &g
			}
		}
	case "mc": // charge mass, grams
		if info.Charge == nil {
			if v, ok := num(); ok && v > 0 {
				g := v * grainsPerGram
				info.Charge = &g
			}
		}
	case "mname":
		switch {
		case in("propellant") && info.Propellant == "":
			info.Propellant = text
		case in("projectile") && info.BulletMake == "":
			info.BulletMake = text
		}
	case "pname":
		switch {
		case in("propellant"):
			if info.Propellant == "" {
				info.Propellant = text
			} else if !strings.Contains(info.Propellant, text) {
				info.Propellant = strings.TrimSpace(info.Propellant + " " + text)
			}
		case in("projectile") && info.BulletType == "":
			info.BulletType = text
		}
	}
}

// percentDecode undoes the %20 style escaping the file uses for its strings.
func percentDecode(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	out, err := urlUnescape(s)
	if err != nil {
		return s
	}
	return out
}

func urlUnescape(s string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			v, err := strconv.ParseUint(s[i+1:i+3], 16, 8)
			if err != nil {
				return "", err
			}
			b.WriteByte(byte(v))
			i += 2
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String(), nil
}
