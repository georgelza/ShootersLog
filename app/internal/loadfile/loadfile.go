////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   loadfile
//   Version               :   0.21.0
//   File                  :   loadfile.go
//   Created               :   14 Dec 2026
//   Revised               :   20 Dec 2026 @ 17:00
//
//   Reading a load file: .csrload, .grtload, QuickLOAD's .dat and ShootersLog's own .slload
//   (complete load + rifle).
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
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"logbook/internal/model"
)

const (
	Author    = "George Leonard"
	Email     = "georgelza@gmail.com"
	Version   = "0.21.0"
	Copyright = "Copyright 2026, - G Leonard"
)

// Info is what a load file told us. The names on the left are the logbook's; the names in the
// comments are the ones the file actually uses, taken from a real `.csrload`. For a `.slload` the
// complete model.LoadRef is also carried in Load; Source is "slload".
type Info struct {
	Source              string            `json:"source"` // "chambersim" | "grt" | "quickload" | "slload"
	Path                string            `json:"path"`
	Title               string            `json:"title,omitempty"`
	Caliber             string            `json:"caliber,omitempty"`           // CaliberName
	GunName             string            `json:"gunName,omitempty"`           // GunName
	GunID               string            `json:"gunId,omitempty"`             // .slload linked rifle id
	Rifle               *model.LoadRifle  `json:"rifle,omitempty"`             // .slload rifle snapshot
	BulletMake          string            `json:"bulletMake,omitempty"`        // projectile/mname
	BulletType          string            `json:"bulletModel,omitempty"`       // projectile/pname
	BulletMass          *float64          `json:"projectileMass_gr,omitempty"` // caliber/ps (grains) or projectile/mp (grams)
	Propellant          string            `json:"propellant,omitempty"`        // propellant/mname + pname
	Charge              *float64          `json:"charge_gr,omitempty"`         // propellant/mc (grams)
	Diameter            *float64          `json:"bulletDiameter_mm,omitempty"` // caliber/Dz or projectile/Dbul
	COALMm              *float64          `json:"coal_mm,omitempty"`           // caliber/oal
	HeadspaceMm         *float64          `json:"headspace_mm,omitempty"`      // ogive/CBTO reading
	ShoulderMm          *float64          `json:"shoulder_mm,omitempty"`       // case headspace / shoulder datum
	NeckTensionMm       *float64          `json:"neckTension_mm,omitempty"`    // neck tension
	NeckWallThicknessMm *float64          `json:"neckWallThickness_mm,omitempty"`
	CaseVolumeMl        *float64          `json:"caseVolume_ml,omitempty"`     // caliber/casevol (cm3)
	CaseLengthMm        *float64          `json:"caseLength_mm,omitempty"`     // caliber/caselen (mm)
	BarrelLengthMm      *float64          `json:"barrelLength_mm,omitempty"`   // gun/xe (mm)
	TwistLengthMm       *float64          `json:"twistLength_mm,omitempty"`    // gun/twistlen (mm)
	SeatingDepthMm      *float64          `json:"seatingDepth_mm,omitempty"`   // projectile/gdepth (mm)
	BulletLengthMm      *float64          `json:"bulletLength_mm,omitempty"`   // projectile/glen (mm)
	G1BC                *float64          `json:"g1BC,omitempty"`              // projectile/g1bc
	G7BC                *float64          `json:"g7BC,omitempty"`              // projectile/g7bc
	BulletTailMm        *float64          `json:"bulletTail_mm,omitempty"`     // projectile/gtailh (mm)
	TailDiaAMm          *float64          `json:"bulletTailDiaA_mm,omitempty"` // projectile/gTailDiaA (mm)
	TailDiaBMm          *float64          `json:"bulletTailDiaB_mm,omitempty"` // projectile/gTailDiaB (mm)
	TailType            *float64          `json:"bulletTailType,omitempty"`    // projectile/gTailType
	BulletUBCS          string            `json:"bulletUBCS,omitempty"`        // projectile/gUBCS
	BulletMaterial      string            `json:"bulletMaterial,omitempty"`    // projectile/gmaterial
	BulletLot           string            `json:"bulletLot,omitempty"`         // projectile/lotid
	PowderLot           string            `json:"powderLot,omitempty"`         // propellant/lotid
	BrassMake           string            `json:"brassMake,omitempty"`
	BrassLot            string            `json:"brassLot,omitempty"`
	PrimerMake          string            `json:"primerMake,omitempty"`
	PrimerModel         string            `json:"primerModel,omitempty"`
	PrimerLot           string            `json:"primerLot,omitempty"`
	Model               string            `json:"model,omitempty"`
	Note                string            `json:"note,omitempty"`
	Powder              *model.PowderData `json:"powder,omitempty"` // propellant block snapshot (pcd, pc, Qex, ...)
	// Load is the complete definition for a .slload file; nil for ChamberSim/GRT XML files.
	Load   *model.LoadRef `json:"load,omitempty"`
	Fields int            `json:"fields"` // how many inputs the file carried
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
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".slload" || (len(trimmed) > 0 && trimmed[0] == '{') {
		return readSLLoad(b, path)
	}
	if ext == ".dat" {
		return readQuickLoad(b, path)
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
	if info.Powder != nil {
		info.Powder.Source = "load file"
	}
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
	case "casevol": // case capacity, cm3 (= ml)
		if info.CaseVolumeMl == nil {
			if v, ok := num(); ok && v > 0 {
				info.CaseVolumeMl = &v
			}
		}
	case "caselen": // case length, mm
		if info.CaseLengthMm == nil {
			if v, ok := num(); ok && v > 0 {
				info.CaseLengthMm = &v
			}
		}
	case "xe": // barrel length, mm
		if info.BarrelLengthMm == nil {
			if v, ok := num(); ok && v > 0 {
				info.BarrelLengthMm = &v
			}
		}
	case "twistlen": // twist length, mm
		if info.TwistLengthMm == nil {
			if v, ok := num(); ok && v > 0 {
				info.TwistLengthMm = &v
			}
		}
	case "gdepth": // bullet seating depth, mm
		if info.SeatingDepthMm == nil {
			if v, ok := num(); ok && v > 0 {
				info.SeatingDepthMm = &v
			}
		}
	case "glen": // projectile overall length, mm
		if info.BulletLengthMm == nil {
			if v, ok := num(); ok && v > 0 {
				info.BulletLengthMm = &v
			}
		}
	case "g1bc":
		if info.G1BC == nil {
			if v, ok := num(); ok && v > 0 {
				info.G1BC = &v
			}
		}
	case "g7bc":
		if info.G7BC == nil {
			if v, ok := num(); ok && v > 0 {
				info.G7BC = &v
			}
		}
	case "gtailh":
		if info.BulletTailMm == nil {
			if v, ok := num(); ok && v > 0 {
				info.BulletTailMm = &v
			}
		}
	case "gtaildiaa":
		if info.TailDiaAMm == nil {
			if v, ok := num(); ok && v > 0 {
				info.TailDiaAMm = &v
			}
		}
	case "gtaildiab":
		if info.TailDiaBMm == nil {
			if v, ok := num(); ok && v > 0 {
				info.TailDiaBMm = &v
			}
		}
	case "gtailtype":
		if info.TailType == nil {
			if v, ok := num(); ok {
				info.TailType = &v
			}
		}
	case "gubcs":
		if info.BulletUBCS == "" {
			info.BulletUBCS = text
		}
	case "gmaterial":
		if info.BulletMaterial == "" {
			info.BulletMaterial = text
		}
	case "lotid":
		switch {
		case in("projectile") && info.BulletLot == "":
			info.BulletLot = text
		case in("propellant") && info.PowderLot == "":
			info.PowderLot = text
		}
	case "mname":
		switch {
		case in("propellant"):
			if info.Powder == nil {
				info.Powder = &model.PowderData{}
			}
			if info.Powder.MName == "" {
				info.Powder.MName = text
			}
			if info.Propellant == "" {
				info.Propellant = text
			}
		case in("projectile") && info.BulletMake == "":
			info.BulletMake = text
		}
	case "pname":
		switch {
		case in("propellant"):
			if info.Powder == nil {
				info.Powder = &model.PowderData{}
			}
			if info.Powder.PName == "" {
				info.Powder.PName = text
			}
			if info.Propellant == "" {
				info.Propellant = text
			} else if !strings.Contains(info.Propellant, text) {
				info.Propellant = strings.TrimSpace(info.Propellant + " " + text)
			}
		case in("projectile") && info.BulletType == "":
			info.BulletType = text
		}
	case "pcd", "pc", "qex", "ba", "k", "a0", "a1", "z1", "z2", "eta", "pt", "tcc", "tch", "qlty":
		if !in("propellant") {
			return
		}
		v, ok := num()
		if !ok {
			return
		}
		if info.Powder == nil {
			info.Powder = &model.PowderData{}
		}
		p := info.Powder
		switch name {
		case "pcd":
			p.BulkDensityKgM3 = &v
		case "pc":
			p.MaterialDensityKgM3 = &v
		case "qex":
			p.EnergyKJkg = &v
		case "ba":
			p.Ba = &v
		case "k":
			p.K = &v
		case "a0":
			p.A0 = &v
		case "a1":
			p.A1 = &v
		case "z1":
			p.Z1 = &v
		case "z2":
			p.Z2 = &v
		case "eta":
			p.Eta = &v
		case "pt":
			p.Pt = &v
		case "tcc":
			p.Tcc = &v
		case "tch":
			p.Tch = &v
		case "qlty":
			p.Qlty = &v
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
