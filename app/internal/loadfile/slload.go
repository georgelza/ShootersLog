////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   loadfile
//   Version               :   0.21.0
//   File                  :   slload.go
//   Created               :   20 Dec 2026
//   Revised               :   20 Dec 2026 @ 14:30
//
//   ShootersLog's own .slload load definition: build it from a target's Load card, write it as
//   JSON and read it back with the complete LoadRef plus the linked rifle snapshot and cartridge
//   fields. A .slload can be loaded into any target and survives changing the rifle.
//
//   Functions/Types:
//       func BuildSLLoad()
//       func WriteSLLoad()
//       func readSLLoad()
//       func SuggestTitle()
//       func SuggestName()
//       func rifleSnapshot()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package loadfile

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"logbook/internal/model"
)

const (
	SLLoadFormat  = "shooterslog.slload"
	SLLoadVersion = 1
)

// BuildSLLoad builds the reusable .slload document from a target and its linked rifle (if any).
// The load is snapshotted in full; its source becomes "slload" and its old local path is cleared.
func BuildSLLoad(target model.Target, rifle *model.Rifle, savedAt time.Time) model.ShootersLogLoad {
	doc := model.ShootersLogLoad{
		Format:  SLLoadFormat,
		Version: SLLoadVersion,
		SavedAt: savedAt.UTC().Format(time.RFC3339),
		Caliber: target.Caliber,
		Gun:     target.Gun,
	}
	if target.BulletMm > 0 {
		d := target.BulletMm
		doc.BulletDiameterMm = &d
	}
	if rifle != nil {
		doc.Rifle = rifleSnapshot(rifle)
		if strings.TrimSpace(doc.Caliber) == "" {
			doc.Caliber = rifle.Caliber
		}
		if doc.BulletDiameterMm == nil && rifle.BulletDiameterMm != nil && *rifle.BulletDiameterMm > 0 {
			d := *rifle.BulletDiameterMm
			doc.BulletDiameterMm = &d
		}
	}
	if doc.Rifle == nil && target.Load != nil {
		// no linked rifle profile: keep the rifle-side values the Load card carries (gun name,
		// calibre, barrel length/twist) in the rifle snapshot rather than under load data
		if strings.TrimSpace(target.Gun.Name) != "" || strings.TrimSpace(doc.Caliber) != "" ||
			target.Load.BarrelLengthMm != nil || target.Load.TwistLengthMm != nil {
			doc.Rifle = &model.LoadRifle{
				ID: target.Gun.ID, Name: target.Gun.Name, Caliber: doc.Caliber,
				BulletDiameterMm: doc.BulletDiameterMm,
				BarrelLengthMm:   target.Load.BarrelLengthMm,
				TwistLengthMm:    target.Load.TwistLengthMm,
			}
		}
	}
	if doc.Rifle != nil && target.Load != nil {
		if doc.Rifle.BarrelLengthMm == nil {
			doc.Rifle.BarrelLengthMm = target.Load.BarrelLengthMm
		}
		if doc.Rifle.TwistLengthMm == nil {
			doc.Rifle.TwistLengthMm = target.Load.TwistLengthMm
		}
	}
	if target.Load != nil {
		external := isExternalLoadSource(target.Load.Source)
		l := *target.Load
		l.Source = "slload"
		l.Path = ""
		// Barrel length and twist are not ShootersLog load values. A manually created (or
		// ShootersLog-defined) load keeps them only in the rifle snapshot; a payload that came from
		// .csrload/.grtload/QuickLoad is left as received, including those fields under load.
		if !external {
			l.BarrelLengthMm = nil
			l.TwistLengthMm = nil
		}
		// The title always describes the load as it is now, not the file it may once have been
		// copied from (an old .csrload title otherwise survives edits to bullet/powder/calibre).
		l.Title = SuggestTitle(doc.Caliber, &l)
		doc.Title = l.Title
		doc.Load = l
	}
	return doc
}

func isExternalLoadSource(source string) bool {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "chambersim", "grt", "quickload":
		return true
	}
	return false
}

// WriteSLLoad writes the .slload document as indented JSON, atomically (temporary file then rename).
func WriteSLLoad(path string, doc model.ShootersLogLoad) error {
	if doc.Format == "" {
		doc.Format = SLLoadFormat
	}
	if doc.Version == 0 {
		doc.Version = SLLoadVersion
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// readSLLoad parses a .slload JSON document into Info, carrying the complete LoadRef in Load.
func readSLLoad(b []byte, path string) (*Info, error) {
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	var doc model.ShootersLogLoad
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	if doc.Format != SLLoadFormat {
		return nil, fmt.Errorf("%s: not a ShootersLog .slload file", filepath.Base(path))
	}
	if doc.Version > SLLoadVersion {
		return nil, fmt.Errorf("%s: .slload version %d is newer than this program supports", filepath.Base(path), doc.Version)
	}
	l := doc.Load
	l.Source = "slload"
	l.Path = path
	// Older .slload files may put barrel length/twist under load or twistRate_mm under the rifle.
	// Keep any payload fields as received; fill the rifle snapshot too so display/loading has them.
	if l.BarrelLengthMm != nil || l.TwistLengthMm != nil {
		if doc.Rifle == nil {
			doc.Rifle = &model.LoadRifle{Name: doc.Gun.Name, Caliber: doc.Caliber, BulletDiameterMm: doc.BulletDiameterMm}
		}
		if doc.Rifle.BarrelLengthMm == nil {
			doc.Rifle.BarrelLengthMm = l.BarrelLengthMm
		}
		if doc.Rifle.TwistLengthMm == nil {
			doc.Rifle.TwistLengthMm = l.TwistLengthMm
		}
	}
	info := &Info{
		Source:              "slload",
		Path:                path,
		Title:               doc.Title,
		Caliber:             doc.Caliber,
		GunName:             doc.Gun.Name,
		GunID:               doc.Gun.ID,
		Rifle:               doc.Rifle,
		Load:                &l,
		Fields:              1,
		BulletMake:          l.BulletMake,
		BulletType:          l.BulletModel,
		BulletMass:          l.MassGr,
		Propellant:          l.PowderName(),
		Charge:              l.ChargeGr,
		COALMm:              l.COALMm,
		HeadspaceMm:         l.HeadspaceMm,
		ShoulderMm:          l.ShoulderMm,
		NeckTensionMm:       l.NeckTensionMm,
		NeckWallThicknessMm: l.NeckWallThicknessMm,
		CaseVolumeMl:        l.CaseVolumeMl,
		CaseLengthMm:        l.CaseLengthMm,
		BarrelLengthMm:      infoBarrelLength(doc.Rifle, &l),
		TwistLengthMm:       infoTwistLength(doc.Rifle, &l),
		SeatingDepthMm:      l.SeatingDepthMm,
		BulletLengthMm:      l.BulletLengthMm,
		G1BC:                l.G1BC,
		G7BC:                l.G7BC,
		BulletTailMm:        l.BulletTailMm,
		TailDiaAMm:          l.BulletTailDiaAMm,
		TailDiaBMm:          l.BulletTailDiaBMm,
		TailType:            l.BulletTailType,
		BulletUBCS:          l.BulletUBCS,
		BulletMaterial:      l.BulletMaterial,
		BulletLot:           l.BulletLot,
		PowderLot:           l.PowderLot,
		BrassMake:           l.BrassMake,
		BrassLot:            l.BrassLot,
		PrimerMake:          l.PrimerMake,
		PrimerModel:         l.PrimerModel,
		PrimerLot:           l.PrimerLot,
		Model:               l.Model,
		Note:                l.Note,
		Powder:              l.Powder,
	}
	if doc.BulletDiameterMm != nil && *doc.BulletDiameterMm > 0 {
		d := *doc.BulletDiameterMm
		info.Diameter = &d
	}
	if strings.TrimSpace(info.Caliber) == "" && doc.Rifle != nil {
		info.Caliber = doc.Rifle.Caliber
	}
	if strings.TrimSpace(info.GunName) == "" && doc.Rifle != nil {
		info.GunName = doc.Rifle.Name
	}
	if info.Diameter == nil && doc.Rifle != nil && doc.Rifle.BulletDiameterMm != nil && *doc.Rifle.BulletDiameterMm > 0 {
		d := *doc.Rifle.BulletDiameterMm
		info.Diameter = &d
	}
	if strings.TrimSpace(info.Title) == "" {
		info.Title = SuggestTitle(info.Caliber, &l)
	}
	return info, nil
}

// infoBarrelLength / infoTwistLength read the rifle snapshot's barrel and twist for the Info
// preview fields (they are rifle properties, not load fields).
func infoBarrelLength(r *model.LoadRifle, l *model.LoadRef) *float64 {
	if r != nil && r.BarrelLengthMm != nil {
		return r.BarrelLengthMm
	}
	if l != nil {
		return l.BarrelLengthMm
	}
	return nil
}

func infoTwistLength(r *model.LoadRifle, l *model.LoadRef) *float64 {
	if r != nil && r.TwistLengthMm != nil {
		return r.TwistLengthMm
	}
	if l != nil {
		return l.TwistLengthMm
	}
	return nil
}

// rifleSnapshot copies the shooting-relevant fields of a rifle into the .slload snapshot.
func rifleSnapshot(r *model.Rifle) *model.LoadRifle {
	if r == nil {
		return nil
	}
	return &model.LoadRifle{
		ID:                   r.ID,
		Name:                 r.Name,
		Make:                 r.Make,
		Model:                r.Model,
		Caliber:              r.Caliber,
		BulletDiameterMm:     r.BulletDiameterMm,
		ActionMake:           r.ActionMake,
		ActionModel:          r.ActionModel,
		BarrelMake:           r.BarrelMake,
		BarrelLengthMm:       r.BarrelLengthMm,
		BarrelGrooves:        r.BarrelGrooves,
		BarrelTwistDirection: r.BarrelTwistDirection,
		TwistLengthMm:        r.TwistRateMm,
		BarrelContour:        r.BarrelContour,
		ChassisMake:          r.ChassisMake,
		ChassisModel:         r.ChassisModel,
		ZeroRangeM:           r.ZeroRangeM,
		ZeroRangeUnit:        r.ZeroRangeUnit,
		Notes:                r.Notes,
	}
}

func shortNum(v float64, decimals int) string {
	s := strconv.FormatFloat(v, 'f', decimals, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	return s
}

// SuggestTitle returns a human-readable title such as
// "6.5 Creedmoor · Hornady ELD-M 147 gr · Vihtavuori N555 41.5 gr".
func SuggestTitle(caliber string, l *model.LoadRef) string {
	if l == nil {
		return strings.TrimSpace(caliber)
	}
	var parts []string
	if c := strings.TrimSpace(caliber); c != "" {
		parts = append(parts, c)
	}
	bullet := strings.TrimSpace(l.BulletMake + " " + l.BulletModel)
	if l.MassGr != nil && *l.MassGr > 0 {
		if bullet == "" {
			bullet = shortNum(*l.MassGr, 1) + " gr"
		} else {
			bullet += " " + shortNum(*l.MassGr, 1) + " gr"
		}
	}
	if bullet != "" {
		parts = append(parts, bullet)
	}
	powder := strings.TrimSpace(l.PowderName())
	if l.ChargeGr != nil && *l.ChargeGr > 0 {
		if powder == "" {
			powder = shortNum(*l.ChargeGr, 2) + " gr"
		} else {
			powder += " " + shortNum(*l.ChargeGr, 2) + " gr"
		}
	}
	if powder != "" {
		parts = append(parts, powder)
	}
	return strings.Join(parts, " · ")
}

// SuggestName returns the default export file name: <caliber>_<bullet weight>.slload, with
// spaces/filename-unsafe characters replaced by underscores.
func SuggestName(doc model.ShootersLogLoad) string {
	var parts []string
	if c := strings.TrimSpace(doc.Caliber); c != "" {
		parts = append(parts, c)
	}
	if doc.Load.MassGr != nil && *doc.Load.MassGr > 0 {
		parts = append(parts, shortNum(*doc.Load.MassGr, 1))
	}
	base := strings.Join(parts, "_")
	if base == "" {
		base = strings.TrimSpace(doc.Title)
	}
	if base == "" {
		base = "load"
	}
	var b strings.Builder
	for _, r := range base {
		switch {
		case r < 32, strings.ContainsRune(`\/:*?"<>|`, r):
			b.WriteByte('_')
		case r == ' ':
			b.WriteByte('_')
		case r == '·':
			b.WriteByte('-')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Trim(b.String(), "._-")
	// keep the name to a sensible length (runes, not bytes)
	runes := []rune(out)
	if len(runes) > 100 {
		out = string(runes[:100])
	}
	if strings.Trim(out, "._-") == "" {
		out = "load"
	}
	return out + ".slload"
}
