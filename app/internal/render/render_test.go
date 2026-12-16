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
