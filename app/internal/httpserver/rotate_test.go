////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.21.0
//   File                  :   rotate_test.go
//   Created               :   17 Dec 2026
//   Revised               :   17 Dec 2026
//
//   Rotating a page photo 90° left turns its points, holes and placements with it.
//
//   Functions/Types:
//       func TestRotateImageLeft()
//       func TestRotatePlaceLeft()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"image"
	"image/color"
	"testing"

	"logbook/internal/model"
)

func TestRotateImageLeft(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 3, 2))
	src.Set(0, 0, color.RGBA{255, 0, 0, 255}) // top-left -> new bottom-left
	src.Set(2, 0, color.RGBA{0, 255, 0, 255}) // top-right -> new top-left
	src.Set(0, 1, color.RGBA{0, 0, 255, 255}) // bottom-left -> new bottom-right
	dst := rotateImageLeft(src)
	if dst.Bounds().Dx() != 2 || dst.Bounds().Dy() != 3 {
		t.Fatalf("rotated bounds = %v, want 2x3", dst.Bounds())
	}
	if dst.At(0, 2) != (color.RGBA{255, 0, 0, 255}) {
		t.Errorf("old top-left should be new bottom-left: %v", dst.At(0, 2))
	}
	if dst.At(0, 0) != (color.RGBA{0, 255, 0, 255}) {
		t.Errorf("old top-right should be new top-left: %v", dst.At(0, 0))
	}
	if dst.At(1, 2) != (color.RGBA{0, 0, 255, 255}) {
		t.Errorf("old bottom-left should be new bottom-right: %v", dst.At(1, 2))
	}
}

func TestRotatePlaceLeft(t *testing.T) {
	tgt := model.Target{
		ID:      "T1",
		Aim:     model.Point{X: 30, Y: 40},
		Impacts: []model.Impact{{N: 1, Xmm: 2, Ymm: 3}},
		Number:  &model.Placement{X: 0.2, Y: 0.3},
		Panel:   model.Placement{X: 0.62, Y: 0.06, Scale: 1},
	}
	place := model.ShotPlace{
		ID:        "P1",
		Reference: model.Reference{From: model.Point{X: 10, Y: 20}, To: model.Point{X: 50, Y: 20}, LengthMm: 20},
		Targets:   []model.Target{tgt},
	}
	rotatePlaceLeft(&place, 100, 60)
	if place.Reference.From != (model.Point{X: 20, Y: 90}) || place.Reference.To != (model.Point{X: 20, Y: 50}) {
		t.Errorf("reference points = %+v / %+v", place.Reference.From, place.Reference.To)
	}
	got := place.Targets[0]
	if got.Aim != (model.Point{X: 40, Y: 70}) {
		t.Errorf("aim = %+v, want (40, 70)", got.Aim)
	}
	if got.Impacts[0].Xmm != -3 || got.Impacts[0].Ymm != 2 {
		t.Errorf("impact offsets = %v / %v, want -3 / 2", got.Impacts[0].Xmm, got.Impacts[0].Ymm)
	}
	if got.Number.X != 0.3 || got.Number.Y != 0.8 {
		t.Errorf("number placement = %+v, want (0.3, 0.8)", got.Number)
	}
	if got.Panel.X != 0.06 || got.Panel.Y != 0.38 {
		t.Errorf("panel placement = %+v, want (0.06, 0.38)", got.Panel)
	}
}
