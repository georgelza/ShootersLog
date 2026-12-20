////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   loadfile
//   Version               :   0.21.0
//   File                  :   quickload.go
//   Created               :   20 Dec 2026
//   Revised               :   20 Dec 2026 @ 17:00
//
//   Reading QuickLOAD's saved load files (.dat): one name=value per line in Latin-1/Windows-1252,
//   with decimal commas. The field names and mapping follow BallisticaInterna's QuickLOAD reader
//   (pattyp, bultyp, pulver, buldia, bulgew, bullen, hullen, patlan, volful, mulbc1, laflen,
//   powwht); the file is never written back.
//
//   Functions/Types:
//       func readQuickLoad()
//       func parseQuickLoad()
//       func parseQLBullet()
//       func quickLoadNumber()
//       func decodeLoadText()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package loadfile

import (
	"bytes"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"logbook/internal/model"
)

const (
	inchMm          = 25.4
	mlPerGrainWater = 0.06479891 // 1 grain = 64.79891 mg; water density 1 g/ml
)

var (
	qlKeyPattern  = regexp.MustCompile(`^([A-Za-z0-9_]+)=(.*)$`)
	qlCIPSuffix   = regexp.MustCompile(`(?i)\s*\(CIP\)\s*$`)
	qlSmaxTail    = regexp.MustCompile(`(?i),?\s*-\s*smax:.*$`)
	qlBulletMaker = []struct {
		re   *regexp.Regexp
		name string
	}{
		{regexp.MustCompile(`(?i)\bAERO\b`), "Styria Arms"},
		{regexp.MustCompile(`(?i)Hornady`), "Hornady"},
		{regexp.MustCompile(`(?i)Nosler`), "Nosler"},
		{regexp.MustCompile(`(?i)Barnes`), "Barnes"},
		{regexp.MustCompile(`(?i)Sierra`), "Sierra"},
		{regexp.MustCompile(`(?i)Berger`), "Berger"},
		{regexp.MustCompile(`(?i)Lapua`), "Lapua"},
		{regexp.MustCompile(`(?i)Norma`), "Norma"},
		{regexp.MustCompile(`(?i)\bSAX\b`), "Sax"},
		{regexp.MustCompile(`(?i)Speer`), "Speer"},
		{regexp.MustCompile(`(?i)\bRWS\b`), "RWS"},
		{regexp.MustCompile(`(?i)Brenneke`), "Brenneke"},
		{regexp.MustCompile(`(?i)Swift`), "Swift"},
		{regexp.MustCompile(`(?i)Swiss Jagd`), "Swiss Jagd"},
		{regexp.MustCompile(`(?i)Lehigh`), "Lehigh"},
		{regexp.MustCompile(`(?i)Woodleigh`), "Woodleigh"},
		{regexp.MustCompile(`(?i)\bGECO\b`), "GECO"},
		{regexp.MustCompile(`(?i)Peregrine`), "Peregrine"},
		{regexp.MustCompile(`(?i)Remington`), "Remington"},
		{regexp.MustCompile(`(?i)Winchester`), "Winchester"},
		{regexp.MustCompile(`(?i)Federal`), "Federal"},
		{regexp.MustCompile(`(?i)Sako`), "Sako"},
		{regexp.MustCompile(`(?i)Prvi\s*Partizan|\bPPU\b`), "Prvi Partizan"},
		{regexp.MustCompile(`(?i)Sellier\s*&\s*Bellot|\bS&B\b`), "Sellier & Bellot"},
		{regexp.MustCompile(`(?i)Hawk`), "Hawk"},
		{regexp.MustCompile(`(?i)A-Square`), "A-Square"},
		{regexp.MustCompile(`(?i)Cutting\s*Edge`), "Cutting Edge"},
	}
)

// cp1252 maps the Windows-1252 characters in 0x80–0x9F; the remaining bytes are Latin-1.
var cp1252 = map[byte]rune{
	0x80: '€', 0x82: '‚', 0x83: 'ƒ', 0x84: '„', 0x85: '…', 0x86: '†', 0x87: '‡',
	0x88: 'ˆ', 0x89: '‰', 0x8A: 'Š', 0x8B: '‹', 0x8C: 'Œ', 0x8E: 'Ž',
	0x91: '‘', 0x92: '’', 0x93: '“', 0x94: '”', 0x95: '•', 0x96: '–', 0x97: '—',
	0x98: '˜', 0x99: '™', 0x9A: 'š', 0x9B: '›', 0x9C: 'œ', 0x9E: 'ž', 0x9F: 'Ÿ',
}

// readQuickLoad parses a QuickLOAD .dat load file into Info. A file is a QuickLOAD load when it
// carries pattyp, bultyp and pulver (the cartridge, bullet and powder fields). The first
// occurrence of each key wins, as QuickLOAD can repeat a key in its own files.
func readQuickLoad(b []byte, path string) (*Info, error) {
	values, fields := parseQuickLoad(b)
	if values["pattyp"] == "" || values["bultyp"] == "" || values["pulver"] == "" {
		return nil, fmt.Errorf("%s: not a QuickLOAD load file", filepath.Base(path))
	}
	info := &Info{Source: "quickload", Path: path, Fields: fields}
	info.Caliber = quickLoadCartridge(values["pattyp"])
	info.Propellant = strings.TrimSpace(values["pulver"])

	desc, diaIn, massGr := parseQLBullet(values["bultyp"])
	if maker := quickLoadBulletMaker(desc); maker != "" {
		info.BulletMake = maker
		model := desc
		if strings.HasPrefix(strings.ToLower(model), strings.ToLower(maker)) {
			model = strings.TrimSpace(model[len(maker):])
		}
		if model != "" {
			info.BulletType = model
		} else {
			info.BulletType = desc
		}
	} else if desc != "" {
		info.BulletType = desc
	}

	// The explicit fields win over the values tucked into bultyp.
	hasDia := false
	if v, ok := quickLoadPositive(values, "buldia"); ok {
		diaIn, hasDia = v, true
	} else if diaIn > 0 {
		hasDia = true
	} else if v, ok := quickLoadPositive(values, "kalzug"); ok {
		diaIn, hasDia = v, true
	}
	if hasDia && diaIn > 0 {
		mm := diaIn * inchMm
		info.Diameter = &mm
	}
	if v, ok := quickLoadPositive(values, "bulgew"); ok {
		massGr = v
	}
	if massGr > 0 {
		info.BulletMass = &massGr
	}
	if v, ok := quickLoadPositive(values, "bullen"); ok {
		mm := v * inchMm
		info.BulletLengthMm = &mm
	}
	hullen, hasHullen := quickLoadPositive(values, "hullen")
	if hasHullen {
		mm := hullen * inchMm
		info.CaseLengthMm = &mm
	}
	patlan, hasPatlan := quickLoadPositive(values, "patlan")
	if hasPatlan {
		mm := patlan * inchMm
		info.COALMm = &mm
	}
	bullen, hasBullen := quickLoadPositive(values, "bullen")
	if hasHullen && hasPatlan && hasBullen {
		if seat := (hullen + bullen - patlan) * inchMm; seat > 0 {
			info.SeatingDepthMm = &seat
		}
	}
	if v, ok := quickLoadPositive(values, "volful"); ok {
		ml := v * mlPerGrainWater
		info.CaseVolumeMl = &ml
	}
	if v, ok := quickLoadPositive(values, "mulbc1"); ok {
		info.G1BC = &v
	}
	if v, ok := quickLoadPositive(values, "laflen"); ok {
		mm := v * inchMm
		info.BarrelLengthMm = &mm
	}
	if v, ok := quickLoadPositive(values, "powwht"); ok {
		info.Charge = &v
	}

	ref := model.LoadRef{
		BulletMake:  info.BulletMake,
		BulletModel: info.BulletType,
		MassGr:      info.BulletMass,
		Propellant:  info.Propellant,
		ChargeGr:    info.Charge,
	}
	info.Title = SuggestTitle(info.Caliber, &ref)
	return info, nil
}

// parseQuickLoad reads the file's name=value lines after decoding Latin-1/Windows-1252 text.
func parseQuickLoad(b []byte) (map[string]string, int) {
	text := decodeLoadText(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
	values := map[string]string{}
	count := 0
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		m := qlKeyPattern.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		key := m[1]
		if _, seen := values[key]; seen {
			continue
		}
		values[key] = strings.TrimSpace(m[2])
		count++
	}
	return values, count
}

// parseQLBullet splits QuickLOAD's bultyp string (".308, 180, Brenneke TOG") into its description
// and, when present, the bullet diameter in inches and weight in grains embedded in the string.
func parseQLBullet(raw string) (desc string, diaIn, massGr float64) {
	s := strings.TrimSpace(qlSmaxTail.ReplaceAllString(strings.TrimSpace(raw), ""))
	parts := strings.Split(s, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	if len(parts) >= 2 {
		d, okD := quickLoadNumber(parts[0])
		w, okW := quickLoadNumber(parts[1])
		if okD && okW && d > 0 && d < 2 && w > 0 {
			diaIn, massGr = d, w
			if len(parts) > 2 {
				desc = strings.TrimSpace(strings.Join(parts[2:], ", "))
			}
			return desc, diaIn, massGr
		}
	}
	return s, 0, 0
}

func quickLoadBulletMaker(desc string) string {
	for _, rule := range qlBulletMaker {
		if rule.re.MatchString(desc) {
			return rule.name
		}
	}
	return ""
}

// quickLoadCartridge removes the "(CIP)" suffix and the leading point of inch calibers, as
// BallisticaInterna does (".300 WSM (CIP)" → "300 WSM").
func quickLoadCartridge(raw string) string {
	s := strings.TrimSpace(qlCIPSuffix.ReplaceAllString(strings.TrimSpace(raw), ""))
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, ".") {
		s = strings.TrimPrefix(s, ".")
	}
	return s
}

// quickLoadNumber reads a positive QuickLOAD number, accepting the decimal comma the program
// writes in some locales.
func quickLoadNumber(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", "."), 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func quickLoadPositive(values map[string]string, key string) (float64, bool) {
	raw, ok := values[key]
	if !ok || raw == "" {
		return 0, false
	}
	v, ok := quickLoadNumber(raw)
	if !ok || !(v > 0) {
		return 0, false
	}
	return v, true
}

// decodeLoadText returns UTF-8 text: valid UTF-8 is kept as is, otherwise the bytes are decoded as
// Windows-1252 (QuickLOAD writes Latin-1/ANSI).
func decodeLoadText(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	var out strings.Builder
	for _, c := range b {
		if r, ok := cp1252[c]; ok {
			out.WriteRune(r)
		} else {
			out.WriteRune(rune(c))
		}
	}
	return out.String()
}
