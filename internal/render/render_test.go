/*
 * This file is part of ChamberSim Reloaded.
 *
 * Copyright (C) 2026 Schildkroet
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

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
