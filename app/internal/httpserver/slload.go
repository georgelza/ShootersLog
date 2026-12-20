////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.21.0
//   File                  :   slload.go
//   Created               :   20 Dec 2026
//   Revised               :   20 Dec 2026 @ 14:30
//
//   Exporting a target's load as ShootersLog's own .slload definition (and writing a unique copy
//   into the logbook's loads/ library for the browser fallback).
//
//   Functions/Types:
//       func (Server) SLLoadForTarget()
//       func loadRefHasData()
//       func uniqueSLLoadPath()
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
	"strings"
	"time"

	"logbook/internal/loadfile"
	"logbook/internal/model"
)

// SLLoadForTarget builds the reusable .slload document from the selected target's Load card and
// its linked rifle profile (when the target has one in the rifle library).
func (s *Server) SLLoadForTarget(dir, placeID, targetID string) (*model.ShootersLogLoad, error) {
	doc, err := s.Store.Load(dir)
	if err != nil {
		return nil, err
	}
	var target *model.Target
	for pi := range doc.Entry.Places {
		if doc.Entry.Places[pi].ID != placeID {
			continue
		}
		for ti := range doc.Entry.Places[pi].Targets {
			if doc.Entry.Places[pi].Targets[ti].ID == targetID {
				target = &doc.Entry.Places[pi].Targets[ti]
				break
			}
		}
		break
	}
	if target == nil {
		return nil, fmt.Errorf("target not found")
	}
	if target.Load == nil || !loadRefHasData(target.Load) {
		return nil, fmt.Errorf("this target has no load to save")
	}
	var rifle *model.Rifle
	if target.Gun.ID != "" {
		if rifles, err := s.Store.LoadRifles(); err == nil {
			for i := range rifles {
				if rifles[i].ID == target.Gun.ID {
					rifle = &rifles[i]
					break
				}
			}
		}
	}
	out := loadfile.BuildSLLoad(*target, rifle, time.Now())
	return &out, nil
}

// loadRefHasData says whether the Load card holds anything worth saving.
func loadRefHasData(l *model.LoadRef) bool {
	if l == nil {
		return false
	}
	if strings.TrimSpace(l.Title) != "" || strings.TrimSpace(l.BulletMake) != "" ||
		strings.TrimSpace(l.BulletModel) != "" || strings.TrimSpace(l.PowderMake) != "" ||
		strings.TrimSpace(l.PowderModel) != "" || strings.TrimSpace(l.Propellant) != "" ||
		strings.TrimSpace(l.BrassMake) != "" || strings.TrimSpace(l.PrimerMake) != "" ||
		strings.TrimSpace(l.PrimerModel) != "" || strings.TrimSpace(l.Note) != "" {
		return true
	}
	for _, p := range []*float64{
		l.ChargeGr, l.MassGr, l.COALMm, l.HeadspaceMm, l.ShoulderMm, l.NeckTensionMm,
		l.NeckWallThicknessMm, l.CaseVolumeMl, l.CaseLengthMm, l.BulletLengthMm,
		l.G1BC, l.G7BC, l.BarrelLengthMm, l.TwistLengthMm, l.SeatingDepthMm,
		l.BulletTailMm, l.BulletTailDiaAMm, l.BulletTailDiaBMm, l.BulletTailType,
	} {
		if p != nil && *p != 0 {
			return true
		}
	}
	return l.Powder != nil
}

// uniqueSLLoadPath writes a new .slload into dir, adding a numeric suffix rather than replacing an
// existing definition.
func uniqueSLLoadPath(dir, name string) string {
	path := filepath.Join(dir, name)
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 1; i < 1000; i++ {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return path
		}
		path = filepath.Join(dir, fmt.Sprintf("%s_%d%s", base, i, ext))
	}
	return path
}
