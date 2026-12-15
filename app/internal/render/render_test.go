////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shotlog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShotLog_Logbook
//
//   Package               :   render
//   Version               :   0.21.0
//   File                  :   render_test.go
//   Created               :   14 Dec 2026
//   Revised               :   15 Dec 2026 @ 08:55
//
//   A page of several targets is one picture carrying every target's marks and its own number.
//
//   Functions/Types:
//       func blankPhoto()
//       func TestPageDrawsEveryTarget()
//       func TestPageDrawsEachTargetsNumber()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package render

import (
	"image"
	"image/color"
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

// A page of four targets is one picture: every target's aim and holes are drawn on it, not just the
// first one's. The report prints the page, so a missing group is a missing result.
func TestPageDrawsEveryTarget(t *testing.T) {
	place := model.ShotPlace{
		ID: "P", PxPerMm: 5, Targets: []model.Target{
			{ID: "T1", Label: "Target 1", BulletMm: 7.82, Aim: model.Point{X: 150, Y: 150},
				Impacts: []model.Impact{{N: 1, Xmm: 1, Ymm: 1}}},
			{ID: "T2", Label: "Target 2", BulletMm: 7.82, Aim: model.Point{X: 450, Y: 450},
				Impacts: []model.Impact{{N: 1, Xmm: 0, Ymm: 0}}},
		},
	}
	stats := map[string]groupmath.Stats{"T1": {Count: 1}, "T2": {Count: 1}}
	sessions := map[string]groupmath.Session{}

	marked := func(img image.Image, x, y int) bool { return img.At(x, y) != color.RGBA{0xff, 0xff, 0xff, 0xff} }

	page := Page(blankPhoto(), place, model.Entry{}, stats, sessions, config.Default(), Options{Numbers: true})
	if !marked(page, 160, 150) {
		t.Error("the first target's aim is not drawn on the page")
	}
	if !marked(page, 460, 450) {
		t.Error("the second target's aim is not drawn on the page — the report showed one target per sheet")
	}

	// a single target is still one target: its picture does not carry the other's marks
	one := Target(blankPhoto(), place, place.Targets[0], model.Entry{}, stats["T1"], groupmath.Session{}, config.Default(), Options{})
	if !marked(one, 160, 150) {
		t.Error("the target's own aim is not drawn")
	}
	if marked(one, 460, 450) {
		t.Error("a single target's picture should not contain another target's aim")
	}
}

// Every target carries its number on the page, so a sheet of several targets says which is which.
// Until the user places it, it sits beside the aim; once placed, its fraction of the picture is what
// the page, the export and the report use.
func TestPageDrawsEachTargetsNumber(t *testing.T) {
	place := model.ShotPlace{
		ID: "P", PxPerMm: 5, Targets: []model.Target{
			{ID: "T1", Label: "Target 1", BulletMm: 7.82, Aim: model.Point{X: 150, Y: 150}},
			{ID: "T2", Label: "Target 2", BulletMm: 7.82, Aim: model.Point{X: 450, Y: 450}},
		},
	}
	stats := map[string]groupmath.Stats{"T1": {}, "T2": {}}
	sessions := map[string]groupmath.Session{}

	// the badge is dark; the aim's crosshair alone would leave a white pixel a little further out
	dark := func(img image.Image, x, y int) bool {
		r, _, _, _ := img.At(x, y).RGBA()
		return r < 0x8080
	}
	// the badge is ~26 px across and the digit sits in its middle: check inside the badge, beside the
	// glyph, where the dark fill is
	img := Page(blankPhoto(), place, model.Entry{}, stats, sessions, config.Default(), Options{})
	if !dark(img, 150+24-8, 150-24) {
		t.Error("the first target's number is not beside its aim")
	}
	if !dark(img, 450+24-8, 450-24) {
		t.Error("the second target's number is not beside its aim")
	}

	// a placed number moves to its fraction of the picture
	place.Targets[1].Number = &model.Placement{X: 0.5, Y: 0.5}
	moved := Page(blankPhoto(), place, model.Entry{}, stats, sessions, config.Default(), Options{})
	if !dark(moved, 300-8, 300) {
		t.Error("a placed number is not at its fraction of the picture")
	}
	if dark(moved, 450+24-8, 450-24) {
		t.Error("a placed number should not stay beside the aim")
	}
}
