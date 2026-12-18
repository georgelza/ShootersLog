////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   render
//   Version               :   0.21.0
//   File                  :   render_test.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   Each target's picture carries its own marks and number and no other target's.
//
//   Functions/Types:
//       func blankPhoto()
//       func TestTargetPictureIsItsOwn()
//       func TestTargetNumberBesideTheAim()
//       func TestExportFileNameNamesThePage()
//       func ptr()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package render

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"logbook/internal/config"
	"logbook/internal/groupmath"
	"logbook/internal/model"
)

func blankPhoto() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 600, 600))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	return img
}

// A page of four targets is printed once per target: each picture carries its own target's marks and
// no other's, so four groups are four pictures, each with its own aim.
func TestTargetPictureIsItsOwn(t *testing.T) {
	place := model.ShotPlace{
		ID: "P", PxPerMm: 5, Targets: []model.Target{
			{ID: "T1", Label: "Target 1", BulletMm: 7.82, Aim: model.Point{X: 150, Y: 150},
				Impacts: []model.Impact{{N: 1, Xmm: 1, Ymm: 1}}},
			{ID: "T2", Label: "Target 2", BulletMm: 7.82, Aim: model.Point{X: 450, Y: 450},
				Impacts: []model.Impact{{N: 1, Xmm: 0, Ymm: 0}}},
		},
	}
	stats := groupmath.Stats{Count: 1}
	marked := func(img image.Image, x, y int) bool { return img.At(x, y) != color.RGBA{0xff, 0xff, 0xff, 0xff} }

	one := Target(blankPhoto(), place, place.Targets[0], model.Entry{}, stats, groupmath.Session{}, config.Default(), Options{})
	if !marked(one, 160, 150) {
		t.Error("the target's own aim is not drawn")
	}
	if marked(one, 460, 450) {
		t.Error("a target's picture should not contain another target's aim")
	}

	two := Target(blankPhoto(), place, place.Targets[1], model.Entry{}, stats, groupmath.Session{}, config.Default(), Options{})
	if !marked(two, 460, 450) {
		t.Error("the second target's aim is not drawn on its own picture")
	}
	if marked(two, 160, 150) {
		t.Error("the second target's picture should not contain the first target's aim")
	}
}

// Every target's picture carries its number beside the aim, so a sheet of several targets says which
// is which. Until the user places it, it sits beside the aim; once placed, its fraction of the picture
// is what the page, the export and the report use.
func TestTargetNumberBesideTheAim(t *testing.T) {
	place := model.ShotPlace{
		ID: "P", PxPerMm: 5, Targets: []model.Target{
			{ID: "T1", Label: "Target 1", BulletMm: 7.82, Aim: model.Point{X: 150, Y: 150}},
			{ID: "T2", Label: "Target 2", BulletMm: 7.82, Aim: model.Point{X: 450, Y: 450}},
		},
	}
	// the badge is dark; the aim's crosshair alone would leave a white pixel a little further out
	dark := func(img image.Image, x, y int) bool {
		r, _, _, _ := img.At(x, y).RGBA()
		return r < 0x8080
	}
	// the badge is ~26 px across and the digit sits in its middle: check inside the badge, beside the
	// glyph, where the dark fill is
	first := Target(blankPhoto(), place, place.Targets[0], model.Entry{}, groupmath.Stats{}, groupmath.Session{}, config.Default(), Options{})
	if !dark(first, 150+24-8, 150-24) {
		t.Error("the first target's number is not beside its aim")
	}
	second := Target(blankPhoto(), place, place.Targets[1], model.Entry{}, groupmath.Stats{}, groupmath.Session{}, config.Default(), Options{})
	if !dark(second, 450+24-8, 450-24) {
		t.Error("the second target's number is not beside its aim")
	}

	// a placed number moves to its fraction of the picture
	place.Targets[1].Number = &model.Placement{X: 0.5, Y: 0.5}
	moved := Target(blankPhoto(), place, place.Targets[1], model.Entry{}, groupmath.Stats{}, groupmath.Session{}, config.Default(), Options{})
	if !dark(moved, 300-8, 300) {
		t.Error("a placed number is not at its fraction of the picture")
	}
	if dark(moved, 450+24-8, 450-24) {
		t.Error("a placed number should not stay beside the aim")
	}
}

// Two pages at the same distance are two files: the page's name leads the export's file name, or
// the second page's export would overwrite the first.
func TestExportFileNameNamesThePage(t *testing.T) {
	tgt := model.Target{ID: "T1", Label: "Target 1", Caliber: "6.5CM",
		Load: &model.LoadRef{Propellant: "Vihtavuori N555", ChargeGr: ptr(42.5)}}
	p1 := model.ShotPlace{ID: "P1", Label: "page1 50 m", DistanceM: 50}
	p2 := model.ShotPlace{ID: "P2", Label: "page2 50 m", DistanceM: 50}
	none := model.ShotPlace{ID: "P3", Label: "", DistanceM: 25}

	n1 := FileName(p1, tgt, 0)
	n2 := FileName(p2, tgt, 0)
	if n1 == n2 {
		t.Fatalf("two pages at the same distance exported to the same name: %q", n1)
	}
	if n1 != "page1_50_m_t1_6.5CM_Vihtavuori_N555_42.5_overlay.png" {
		t.Errorf("file name = %q", n1)
	}
	if n := FileName(none, tgt, 0); n != "25m_t1_6.5CM_Vihtavuori_N555_42.5_overlay.png" {
		t.Errorf("a page with no name falls back to its distance, got %q", n)
	}
	if !strings.HasPrefix(FileName(p1, tgt, 9), "page1_50_m_t10_") {
		t.Errorf("the target's number stays in the name: %q", FileName(p1, tgt, 9))
	}
}

func ptr(v float64) *float64 { return &v }

// The overlay rows follow config.json's selection by default; a target's own logbook.json override
// replaces that card's list (including an empty list), while the other card keeps its default.
func TestOverlayRowsSelectionAndTargetOverride(t *testing.T) {
	cfg := config.Default()
	st := groupmath.Stats{Count: 3, ESmm: 10, Wmm: 5, Hmm: 6, MRmm: 2, POIX: 1, POIY: -1, CEPmm: 4, GroupMoa: 1, GroupMil: 0.3}
	rows := GroupRowsFor(cfg, st, []string{"cep", "es"})
	if len(rows) != 2 || rows[0][0] != "ES" || rows[1][0] != "CEP" {
		t.Errorf("selected group rows should keep canonical order: %v", rows)
	}
	ss := groupmath.Session{Count: 3}
	ss.Average, ss.SD, ss.SDPop, ss.Spread = ptr(800), ptr(2), ptr(1.6), ptr(4)
	tgt := model.Target{}
	if rows := ChronoRowsFor(cfg, ss, OverlaySelection(tgt, cfg, "chrono")); len(rows) != 5 || rows[0][0] != "shots" {
		t.Errorf("default chrono rows = %v", rows)
	}
	// config default changed for the group only
	cfg.Overlay.Group = []string{"mr"}
	if rows := GroupRowsFor(cfg, st, OverlaySelection(tgt, cfg, "group")); len(rows) != 1 || rows[0][0] != "MR" {
		t.Errorf("config group selection = %v", rows)
	}
	// target override replaces one card; the other still follows config
	tgt.Overlay = map[string][]string{"chrono": {"average", "sd"}}
	if rows := ChronoRowsFor(cfg, ss, OverlaySelection(tgt, cfg, "chrono")); len(rows) != 2 || rows[0][0] != "average" || rows[1][0] != "sd (n−1)" {
		t.Errorf("target chrono override = %v", rows)
	}
	if rows := GroupRowsFor(cfg, st, OverlaySelection(tgt, cfg, "group")); len(rows) != 1 {
		t.Errorf("group should still follow config: %v", rows)
	}
	// an explicit empty override shows no rows, not the default
	tgt.Overlay = map[string][]string{"group": {}}
	if rows := GroupRowsFor(cfg, st, OverlaySelection(tgt, cfg, "group")); len(rows) != 0 {
		t.Errorf("empty target group override = %v", rows)
	}
}

// The Group card lists ATZ, holes and the chronograph card lists the flight averages, and a target
// can hide one overlay box without hiding the other.
func TestOverlayAtzAndFlightRowsAndVisibility(t *testing.T) {
	cfg := config.Default()
	st := groupmath.Stats{Count: 4, ESmm: 10, Wmm: 5, Hmm: 6, MRmm: 2, POIX: 1, POIY: -1, CEPmm: 4,
		ATZUpMoa: 1.25, ATZRightMoa: -2.5}
	rows := GroupRowsFor(cfg, st, []string{"atz", "holes"})
	if len(rows) != 2 || rows[0][0] != "shots" || rows[1][0] != "ATZ" {
		t.Fatalf("group rows = %v", rows)
	}
	if !strings.Contains(rows[1][1], "1.25") || !strings.Contains(rows[1][1], "L 2.50 moa") {
		t.Errorf("ATZ value = %q", rows[1][1])
	}
	ss := groupmath.Session{Count: 3}
	tt, supD, supT, rpm := 0.123, 650.0, 0.9, 238434.0
	extra := ChronoExtra{TimeToTargetS: &tt, SupersonicDistanceM: &supD, SupersonicTimeS: &supT, SpinRpm: &rpm}
	rows = ChronoRowsFor(cfg, ss, []string{"spin", "tof", "supersonic"}, extra)
	if len(rows) != 3 || rows[0][0] != "tof" || rows[1][0] != "s-t-s" || rows[2][0] != "spin" {
		t.Fatalf("chrono flight rows = %v", rows)
	}
	if rows[0][1] != "0.123 s" || !strings.Contains(rows[2][1], "238434 rpm") {
		t.Errorf("chrono flight values = %v", rows)
	}
	tgt := model.Target{OverlayShow: map[string]bool{"chrono": false}}
	if !overlayShown(tgt, "group") || overlayShown(tgt, "chrono") {
		t.Errorf("visibility = group %v chrono %v", overlayShown(tgt, "group"), overlayShown(tgt, "chrono"))
	}
	if !overlayShown(model.Target{}, "group") || !overlayShown(model.Target{}, "chrono") {
		t.Error("an older target without overlayShow should show both boxes")
	}
}

// A target's number can be removed from the page; the placement is kept so showing it again puts it
// back in the same spot.
func TestTargetNumberCanBeHidden(t *testing.T) {
	place := model.ShotPlace{
		ID: "P", PxPerMm: 5,
		Targets: []model.Target{{
			ID: "T1", Label: "Target 1", BulletMm: 7.82, Aim: model.Point{X: 150, Y: 150},
			Number: &model.Placement{X: 0.5, Y: 0.5},
		}},
	}
	dark := func(img image.Image, x, y int) bool {
		r, _, _, _ := img.At(x, y).RGBA()
		return r < 0x8080
	}
	shown := Target(blankPhoto(), place, place.Targets[0], model.Entry{}, groupmath.Stats{}, groupmath.Session{}, config.Default(), Options{})
	if !dark(shown, 300-8, 300) {
		t.Error("the target number should be drawn at its stored placement")
	}
	place.Targets[0].HideNumber = true
	hidden := Target(blankPhoto(), place, place.Targets[0], model.Entry{}, groupmath.Stats{}, groupmath.Session{}, config.Default(), Options{})
	if dark(hidden, 300-8, 300) {
		t.Error("a hidden target number should not be drawn")
	}
	if place.Targets[0].Number == nil || place.Targets[0].Number.X != 0.5 {
		t.Error("hiding the number should keep its placement")
	}
}
