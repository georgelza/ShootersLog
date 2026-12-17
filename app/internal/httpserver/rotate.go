////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.21.0
//   File                  :   rotate.go
//   Created               :   17 Dec 2026
//   Revised               :   17 Dec 2026
//
//   Rotating a target page's photograph 90° left and turning every stored point, hole and overlay
//   position with it, so the page, export and report stay aligned.
//
//   Functions/Types:
//       func rotateImageLeft()
//       func rotatePlaceLeft()
//       func (Server) handlePlaceRotate()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"logbook/internal/model"
)

// rotateImageLeft rotates an image 90° counter-clockwise: new width = old height, new height = old
// width, and old (x, y) becomes new (y, oldW - 1 - x).
func rotateImageLeft(src image.Image) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, h, w))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dst.Set(y, w-1-x, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

// rotatePlaceLeft turns a page's stored coordinates with the photo: pixel positions in the image,
// hole offsets in millimetres (x right, y up), and placement fractions.
func rotatePlaceLeft(place *model.ShotPlace, oldW, oldH float64) {
	rotPoint := func(p model.Point) model.Point { return model.Point{X: p.Y, Y: oldW - p.X} }
	if place.Reference.From.X != 0 || place.Reference.From.Y != 0 ||
		place.Reference.To.X != 0 || place.Reference.To.Y != 0 {
		place.Reference.From = rotPoint(place.Reference.From)
		place.Reference.To = rotPoint(place.Reference.To)
	}
	rotPlacement := func(p *model.Placement) {
		if p == nil || (p.X == 0 && p.Y == 0) {
			return
		}
		fx, fy := p.X, p.Y
		p.X, p.Y = fy, 1-fx
	}
	for i := range place.Targets {
		t := &place.Targets[i]
		if t.Aim.X != 0 || t.Aim.Y != 0 {
			t.Aim = rotPoint(t.Aim)
		}
		for j := range t.Impacts {
			im := &t.Impacts[j]
			// screen y is down while y_mm is up; rotating left maps (x, y) to (-y, x)
			im.Xmm, im.Ymm = -im.Ymm, im.Xmm
		}
		rotPlacement(t.Number)
		rotPlacement(&t.Panel)
		rotPlacement(&t.PanelChrono)
	}
	for i := range place.Labels {
		rotPlacement(&place.Labels[i].At)
	}
}

// handlePlaceRotate rotates the page's photograph 90° left and updates the entry's document.
func (s *Server) handlePlaceRotate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	dir := strings.TrimPrefix(r.URL.Path, "/api/place-rotate/")
	var req struct {
		Place     string `json:"place"`
		Direction string `json:"direction"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.Direction != "" && req.Direction != "left" {
		http.Error(w, "only left rotation is supported", http.StatusBadRequest)
		return
	}
	doc, err := s.Store.Load(dir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	var place *model.ShotPlace
	for i := range doc.Entry.Places {
		if doc.Entry.Places[i].ID == req.Place {
			place = &doc.Entry.Places[i]
			break
		}
	}
	if place == nil {
		http.Error(w, "target page not found", http.StatusNotFound)
		return
	}
	if place.Photo == "" {
		http.Error(w, "this target page has no photograph", http.StatusBadRequest)
		return
	}
	abs := s.Store.Abs(dir, place.Photo)
	f, err := os.Open(abs)
	if err != nil {
		http.Error(w, fmt.Sprintf("photo %q: %v", place.Photo, err), http.StatusBadRequest)
		return
	}
	img, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		http.Error(w, fmt.Sprintf("photo %q: %v", place.Photo, err), http.StatusBadRequest)
		return
	}
	oldW, oldH := float64(img.Bounds().Dx()), float64(img.Bounds().Dy())
	out := rotateImageLeft(img)

	ext := strings.ToLower(filepath.Ext(abs))
	tmp := abs + ".rotate.tmp"
	tf, err := os.Create(tmp)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var encErr error
	switch ext {
	case ".png":
		encErr = png.Encode(tf, out)
	default:
		encErr = jpeg.Encode(tf, out, &jpeg.Options{Quality: 92})
	}
	if closeErr := tf.Close(); encErr == nil {
		encErr = closeErr
	}
	if encErr != nil {
		_ = os.Remove(tmp)
		http.Error(w, encErr.Error(), http.StatusInternalServerError)
		return
	}
	if err := os.Rename(tmp, abs); err != nil {
		_ = os.Remove(tmp)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	rotatePlaceLeft(place, oldW, oldH)
	if err := s.Store.Save(dir, doc); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"document": doc, "derived": derive(doc)})
}
