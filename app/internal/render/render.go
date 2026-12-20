////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   render
//   Version               :   0.21.0
//   File                  :   render.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   Drawing the overlay: the aim, the holes with their numbers, the group circle, the cards and each target's
//   number.
//
//   Functions/Types:
//       type Options struct
//       func Target()
//       func canvasOf()
//       func drawMarks()
//       func ordinalOf()
//       func drawNumber()
//       func drawCentredTTF()
//       func measureTTF()
//       func drawCards()
//       func cardHeight()
//       func drawGroupCard()
//       func drawChronoCard()
//       func GroupRows()
//       func ChronoRows()
//       func valOrDash()
//       func averageLine()
//       func val()
//       func valNoUnit()
//       func angle()
//       func loadFonts()
//       func drawTTF()
//       func drawScaled()
//       func drawText()
//       func fillCircle()
//       func strokeCircle()
//       func hline()
//       func vline()
//       func strokeRect()
//       func FileName()
//       func trimNumber()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

// Package render draws a target's overlay onto the page's photograph: the aim, the holes, the ES
// circle, the point of impact and the statistics card. Pure Go, no cgo, deterministic output.
package render

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"logbook/internal/config"
	"logbook/internal/groupmath"
	"logbook/internal/model"
)

const (
	Author    = "George Leonard"
	Email     = "georgelza@gmail.com"
	Version   = "0.21.0"
	Copyright = "Copyright 2026, - G Leonard"
)

var (
	aimColor    = color.RGBA{0x2f, 0x6f, 0xd0, 0xff}
	hitColor    = color.RGBA{0x3b, 0x82, 0xf6, 0xff}
	groupColor  = color.RGBA{0xd1, 0x24, 0x2f, 0xff}
	cardBG      = color.RGBA{0x18, 0x1c, 0x23, 0xdc}
	cardBorder  = color.RGBA{0x78, 0x84, 0x96, 0xb0}
	textColor   = color.RGBA{0xdd, 0xe3, 0xea, 0xff}
	mutedColor  = color.RGBA{0x8a, 0x94, 0xa0, 0xff}
	ignoredHi   = color.RGBA{0x8a, 0x94, 0xa0, 0xff}
	ignoredRing = color.RGBA{0x8a, 0x94, 0xa0, 0x70}
)

// Options says what the exported picture contains.
type Options struct {
	Card    bool        // the statistics boxes, at the target's stored placements
	Numbers bool        // the shot number beside each hole
	Footer  bool        // app name and entry date
	Chrono  ChronoExtra // averages of the per-shot flight values (time to target, Mach 1, spin)
}

// ChronoExtra is the average of the per-shot flight values the chronograph overlay can show.
type ChronoExtra struct {
	TimeToTargetS       *float64
	SupersonicDistanceM *float64
	SupersonicTimeS     *float64
	SpinRpm             *float64
}

// Target draws one target's overlay on the photograph and returns a new image.
func Target(photo image.Image, place model.ShotPlace, t model.Target, entry model.Entry,
	st groupmath.Stats, ss groupmath.Session, cfg *config.Config, opts Options) image.Image {

	img := canvasOf(photo)
	if place.PxPerMm <= 0 {
		return img // nothing can be placed without a scale
	}
	drawMarks(img, place, t, st, opts.Numbers)
	if opts.Card {
		drawCards(img, t, st, ss, cfg, opts.Chrono)
	}
	// the target's number is painted last so an overlay card cannot hide it
	drawTargetNumber(img, place, t)
	if opts.Footer {
		drawText(img, 10, img.Bounds().Dy()-8, "logbook · "+entry.Date, mutedColor)
	}
	return img
}

// canvasOf copies the photograph into a new RGBA image the marks can be drawn on.
func canvasOf(photo image.Image) *image.RGBA {
	b := photo.Bounds()
	img := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(img, img.Bounds(), photo, b.Min, draw.Src)
	return img
}

// drawMarks is one target's geometry on the page: the holes with their numbers, the point of impact,
// the extreme-spread circle and the aim.
func drawMarks(img *image.RGBA, place model.ShotPlace, t model.Target, st groupmath.Stats, numbers bool) {
	px := place.PxPerMm
	aim := image.Pt(int(t.Aim.X+0.5), int(t.Aim.Y+0.5))

	// the holes: a ring at 80 % of the bullet's true radius, the number beside it
	ringR := math.Max(3.0, (t.BulletMm/2)*px*0.8)
	for _, im := range t.Impacts {
		c := image.Pt(
			int(float64(aim.X)+im.Xmm*px+0.5),
			int(float64(aim.Y)-im.Ymm*px+0.5),
		)
		col, fill := hitColor, color.RGBA{0x3b, 0x82, 0xf6, 0x30}
		if im.Ignored {
			col, fill = ignoredHi, ignoredRing
		}
		fillCircle(img, c, ringR, fill)
		strokeCircle(img, c, ringR, col)
		if numbers {
			drawText(img, c.X+int(ringR)+4, c.Y-5, fmt.Sprint(im.N), col)
		}
	}

	// the point of impact: a small filled dot at the centroid
	if st.Count > 0 {
		c := image.Pt(
			int(float64(aim.X)+st.POIX*px+0.5),
			int(float64(aim.Y)-st.POIY*px+0.5),
		)
		fillCircle(img, c, 3.5, groupColor)
	}

	// the group: the extreme spread as a circle round the centroid
	if st.Count > 1 {
		c := image.Pt(
			int(float64(aim.X)+st.POIX*px+0.5),
			int(float64(aim.Y)-st.POIY*px+0.5),
		)
		strokeCircle(img, c, st.ESmm/2*px, groupColor)
	}

	// the aim: a thin crosshair with a small ring
	strokeCircle(img, aim, 6, aimColor)
	hline(img, aim.X-14, aim.X+14, aim.Y, aimColor)
	vline(img, aim.Y-14, aim.Y+14, aim.X, aimColor)

}

// drawTargetNumber paints the target's number (its 1-based ordinal on the page) where the user put
// it — or beside the aim until they do. A target whose number was removed is skipped; its placement
// is kept so it can be shown again.
func drawTargetNumber(img *image.RGBA, place model.ShotPlace, t model.Target) {
	if t.HideNumber {
		return
	}
	number := ordinalOf(place, t)
	if number <= 0 {
		return
	}
	aim := image.Pt(int(t.Aim.X+0.5), int(t.Aim.Y+0.5))
	x, y := float64(aim.X+24), float64(aim.Y-24)
	if t.Number != nil {
		x = t.Number.X * float64(img.Bounds().Dx())
		y = t.Number.Y * float64(img.Bounds().Dy())
	}
	drawNumber(img, int(x+0.5), int(y+0.5), number)
}

// ordinalOf is the target's place in its page's list: the number the sidebar shows beside it.
func ordinalOf(place model.ShotPlace, t model.Target) int {
	for i, other := range place.Targets {
		if other.ID == t.ID {
			return i + 1
		}
	}
	return 0
}

// drawNumber paints a target's number as a small dark badge with the digits in white, at (x, y) as
// the badge's centre.
func drawNumber(img *image.RGBA, x, y int, number int) {
	text := fmt.Sprint(number)
	size := int(math.Max(14, float64(img.Bounds().Dx())*0.011))
	radius := int(float64(size) * 0.95)

	fillCircle(img, image.Pt(x, y), float64(radius), color.RGBA{0x18, 0x1c, 0x23, 0xe0})
	strokeCircle(img, image.Pt(x, y), float64(radius), cardBorder)
	drawCentredTTF(img, x, y, text, size, color.RGBA{0xff, 0xff, 0xff, 0xff})
}

// drawCentredTTF draws text with its middle at (cx, cy).
func drawCentredTTF(img *image.RGBA, cx, cy int, text string, px int, c color.Color) {
	width := measureTTF(text, px)
	x := cx - width/2
	ascent := int(float64(px) * 0.72)
	drawTTF(img, x, cy-ascent/2, text, px, c, true)
}

// measureTTF is how wide text is at `px`, in pixels; the bitmap fallback measures its own scale.
func measureTTF(text string, px int) int {
	loadFonts()
	if !ttfParsed {
		return len(text) * px / 2
	}
	face, err := opentype.NewFace(ttfBold, &opentype.FaceOptions{Size: float64(px), DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return len(text) * px / 2
	}
	defer face.Close()
	return font.MeasureString(face, text).Ceil()
}

// overlaySelection resolves the row ids one overlay card shows: the target's own override from
// logbook.json when it has one, otherwise the config.json default.
func OverlaySelection(t model.Target, cfg *config.Config, which string) []string {
	if t.Overlay != nil {
		if ids, ok := t.Overlay[which]; ok {
			return ids
		}
	}
	if cfg != nil {
		if which == "group" {
			return cfg.Overlay.Group
		}
		return cfg.Overlay.Chrono
	}
	return nil
}

// overlayShown says whether a target's overlay card is shown; an older record without the map shows
// both cards.
func overlayShown(t model.Target, which string) bool {
	if t.OverlayShow != nil {
		if v, ok := t.OverlayShow[which]; ok {
			return v
		}
	}
	return true
}

func idSet(ids []string) map[string]bool {
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}

// drawCards paints a target's two blocks, each where the user put it; the chronograph card stacks
// under the group card until it is dragged somewhere else.
func drawCards(img *image.RGBA, t model.Target, st groupmath.Stats, ss groupmath.Session, cfg *config.Config, extra ChronoExtra) {
	gh := 0.0
	if overlayShown(t, "group") {
		gh = drawGroupCard(img, t, GroupRowsFor(cfg, st, OverlaySelection(t, cfg, "group")))
	}
	cy := t.PanelChrono.Y
	if cy == 0 && t.PanelChrono.X == 0 {
		cy = t.Panel.Y + (gh+8)/float64(img.Bounds().Dy())
	}
	if overlayShown(t, "chrono") {
		drawChronoCard(img, t, ChronoRowsFor(cfg, ss, OverlaySelection(t, cfg, "chrono"), extra), t.PanelChrono.X, cy)
	}
}

// Card geometry, as fractions of the card's width. The page draws its card with the same numbers,
// so the box on screen and the box in the PNG have the same proportions in the same place.
const (
	cardPadFrac   = 0.045 // padding on every side
	cardTitleFrac = 0.055 // the title's font size
	cardRowFrac   = 0.050 // a row's font size
	cardStepFrac  = 0.078 // the distance between rows
)

// cardHeight is what a card of this width needs for `rows` rows.
func cardHeight(w float64, rows int) float64 {
	pad := cardPadFrac * w
	return 2*pad + cardTitleFrac*w*1.3 + float64(rows)*cardStepFrac*w
}

// drawCardRows paints a card's rows. The value column starts after the widest label (but never
// before the usual 30%/32% split), so long labels like supersonic→transonic do not run into their
// value.
func drawCardRows(img *image.RGBA, r image.Rectangle, w float64, rows [][2]string, baseFrac float64) {
	pad := cardPadFrac * w
	fontPx := int(cardRowFrac * w)
	maxLabel := 0
	for _, row := range rows {
		if mw := measureTTF(row[0], fontPx); mw > maxLabel {
			maxLabel = mw
		}
	}
	valueOffset := baseFrac
	if len(rows) > 0 {
		if needed := (float64(maxLabel) + pad*1.2) / w; needed > valueOffset {
			valueOffset = math.Min(0.62, needed)
		}
	}
	startY := r.Min.Y + int(pad+cardTitleFrac*w*1.3)
	for i, row := range rows {
		yy := startY + int(float64(i)*cardStepFrac*w)
		drawTTF(img, r.Min.X+int(pad), yy, row[0], fontPx, mutedColor, false)
		drawTTF(img, r.Min.X+int(pad+valueOffset*w), yy, row[1], fontPx, textColor, false)
	}
}

// drawGroupCard paints the group box at the target's stored placement, and returns its height in px.
func drawGroupCard(img *image.RGBA, t model.Target, rows [][2]string) float64 {
	b := img.Bounds()
	w := math.Max(230, float64(b.Dx())*0.30)
	h := cardHeight(w, len(rows))
	x := t.Panel.X * float64(b.Dx())
	y := t.Panel.Y * float64(b.Dy())
	// the position is the user's: no clamping to the frame, or the card lands somewhere else
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	r := image.Rect(int(x), int(y), int(x+w), int(y+h))
	draw.Draw(img, r, &image.Uniform{cardBG}, image.Point{}, draw.Over)
	strokeRect(img, r, cardBorder)

	pad := cardPadFrac * w
	drawTTF(img, r.Min.X+int(pad), r.Min.Y+int(pad), t.Label, int(cardTitleFrac*w), textColor, true)
	drawCardRows(img, r, w, rows, 0.30)
	return h
}

// drawChronoCard paints the chronograph block at its own placement.
func drawChronoCard(img *image.RGBA, t model.Target, rows [][2]string, fx, fy float64) {
	b := img.Bounds()
	w := math.Max(230, float64(b.Dx())*0.30)
	h := cardHeight(w, len(rows))
	x, y := fx*float64(b.Dx()), fy*float64(b.Dy())
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	r := image.Rect(int(x), int(y), int(x+w), int(y+h))
	draw.Draw(img, r, &image.Uniform{cardBG}, image.Point{}, draw.Over)
	strokeRect(img, r, cardBorder)

	pad := cardPadFrac * w
	drawTTF(img, r.Min.X+int(pad), r.Min.Y+int(pad), "Chronograph", int(cardTitleFrac*w), textColor, true)
	drawCardRows(img, r, w, rows, 0.32)
}

// GroupRows is the statistics card's full content in canonical order.
func GroupRows(cfg *config.Config, st groupmath.Stats) [][2]string {
	return GroupRowsFor(cfg, st, []string{"holes", "es", "wh", "mr", "poi", "atz", "cep"})
}

// GroupRowsFor selects the group card's rows by id, in canonical display order. Unknown ids are
// ignored; an empty selection gives an empty card body.
func GroupRowsFor(cfg *config.Config, st groupmath.Stats, ids []string) [][2]string {
	selected := idSet(ids)
	defs := []struct {
		id, label string
		value     func() string
	}{
		{"holes", "shots", func() string { return fmt.Sprintf("%d", st.Count) }},
		{"es", "ES", func() string {
			return fmt.Sprintf("%s (%s)", val(cfg, "length", st.ESmm), angle(cfg, st.GroupMoa, st.GroupMil))
		}},
		{"wh", "W / H", func() string {
			return fmt.Sprintf("%s / %s", valNoUnit(cfg, "length", st.Wmm), val(cfg, "length", st.Hmm))
		}},
		{"mr", "MR", func() string { return val(cfg, "length", st.MRmm) }},
		{"poi", "POI", func() string {
			return fmt.Sprintf("%s / %s", valNoUnit(cfg, "length", st.POIX), val(cfg, "length", st.POIY))
		}},
		{"atz", "ATZ", func() string { return atzValue(cfg, st) }},
		{"cep", "CEP", func() string { return val(cfg, "length", st.CEPmm) }},
	}
	out := make([][2]string, 0, len(ids))
	for _, d := range defs {
		if selected[d.id] {
			out = append(out, [2]string{d.label, d.value()})
		}
	}
	return out
}

// ChronoRows is the chronograph card's full content in canonical order.
func ChronoRows(cfg *config.Config, ss groupmath.Session) [][2]string {
	return ChronoRowsFor(cfg, ss, []string{"shots", "average", "sd", "sdPop", "spread", "tof", "supersonic", "spin"})
}

// ChronoRowsFor selects the chronograph card's rows by id, in canonical display order.
func ChronoRowsFor(cfg *config.Config, ss groupmath.Session, ids []string, extras ...ChronoExtra) [][2]string {
	selected := idSet(ids)
	var extra ChronoExtra
	if len(extras) > 0 {
		extra = extras[0]
	}
	secs := func(v *float64) string {
		if v == nil {
			return "—"
		}
		return fmt.Sprintf("%.3f s", *v)
	}
	defs := []struct {
		id, label string
		value     func() string
	}{
		{"shots", "shots", func() string { return fmt.Sprintf("%d", ss.Count) }},
		{"average", "average", func() string { return valOrDash(cfg, "velocity", ss.Average) }},
		{"sd", "sd (n−1)", func() string { return valOrDash(cfg, "velocity", ss.SD) }},
		{"sdPop", "sd (n)", func() string { return valOrDash(cfg, "velocity", ss.SDPop) }},
		{"spread", "spread", func() string { return valOrDash(cfg, "velocity", ss.Spread) }},
		{"tof", "tof", func() string { return secs(extra.TimeToTargetS) }},
		{"supersonic", "s-t-s", func() string {
			if extra.SupersonicDistanceM == nil {
				return "—"
			}
			out := val(cfg, "distance", *extra.SupersonicDistanceM)
			if extra.SupersonicTimeS != nil {
				out += fmt.Sprintf(" (%.3f s)", *extra.SupersonicTimeS)
			}
			return out
		}},
		{"spin", "spin", func() string {
			if extra.SpinRpm == nil {
				return "—"
			}
			return fmt.Sprintf("%.0f rpm", math.Round(*extra.SpinRpm))
		}},
	}
	out := make([][2]string, 0, len(ids))
	for _, d := range defs {
		if selected[d.id] {
			out = append(out, [2]string{d.label, d.value()})
		}
	}
	return out
}

// atzValue is the adjustment-to-zero line the Group card shows: the direction and magnitude in the
// chosen atz unit.
func atzValue(cfg *config.Config, st groupmath.Stats) string {
	u := cfg.UnitFor("atz")
	var up, right float64
	switch u.ID {
	case "mil":
		up, right = st.ATZUpMil, st.ATZRightMil
	case "in":
		up, right = st.ATZUpIn, st.ATZRightIn
	case "cm":
		up, right = st.ATZUpCm, st.ATZRightCm
	default:
		up, right = st.ATZUpMoa, st.ATZRightMoa
	}
	ud, rd := "D", "L"
	if up > 0 {
		ud = "U"
	}
	if right > 0 {
		rd = "R"
	}
	return fmt.Sprintf("%s %.2f · %s %.2f %s", ud, math.Abs(up), rd, math.Abs(right), u.ID)
}

func valOrDash(cfg *config.Config, quantity string, v *float64) string {
	if v == nil {
		return "—"
	}
	return val(cfg, quantity, *v)
}

func averageLine(cfg *config.Config, ss groupmath.Session) string {
	if ss.Average == nil {
		return "—"
	}
	if ss.SD == nil {
		return val(cfg, "velocity", *ss.Average)
	}
	return fmt.Sprintf("%s / %s", val(cfg, "velocity", *ss.Average), val(cfg, "velocity", *ss.SD))
}

// val formats a base value in the configured unit, with the unit's id.
func val(cfg *config.Config, quantity string, base float64) string {
	u := cfg.UnitFor(quantity)
	return fmt.Sprintf("%.*f %s", u.Decimals, config.Convert(base, u), u.ID)
}

func valNoUnit(cfg *config.Config, quantity string, base float64) string {
	u := cfg.UnitFor(quantity)
	return fmt.Sprintf("%.*f", u.Decimals, config.Convert(base, u))
}

func angle(cfg *config.Config, moa, mil float64) string {
	u := cfg.UnitFor("angular")
	if u.ID == "mil" {
		return fmt.Sprintf("%.*f mil", u.Decimals, mil)
	}
	return fmt.Sprintf("%.*f moa", u.Decimals, moa)
}

// ---- primitives ----

var (
	ttfOnce   sync.Once
	ttfReg    *opentype.Font
	ttfBold   *opentype.Font
	ttfParsed bool
)

func loadFonts() {
	ttfOnce.Do(func() {
		r, err1 := opentype.Parse(goregular.TTF)
		b, err2 := opentype.Parse(gobold.TTF)
		if err1 == nil && err2 == nil {
			ttfReg, ttfBold, ttfParsed = r, b, true
		}
	})
}

// drawTTF draws text with the embedded Go typeface at `px` pixels tall; the bitmap face is the
// fallback if the font cannot be parsed.
func drawTTF(dst *image.RGBA, x, y int, text string, px int, c color.Color, bold bool) {
	if text == "" || px <= 0 {
		return
	}
	loadFonts()
	if !ttfParsed {
		drawScaled(dst, x, y, text, px, c)
		return
	}
	f := ttfReg
	if bold {
		f = ttfBold
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: float64(px), DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		drawScaled(dst, x, y, text, px, c)
		return
	}
	defer face.Close()
	ascent := face.Metrics().Ascent.Ceil()
	d := &font.Drawer{Dst: dst, Src: &image.Uniform{c}, Face: face, Dot: fixed.P(x, y+ascent)}
	d.DrawString(text)
}

// drawScaled draws text at `size` pixels tall with the 13 px bitmap face, scaled. It is the
// fallback when the typeface is unavailable.
func drawScaled(dst *image.RGBA, x, y int, text string, size int, c color.Color) {
	if size <= 0 || text == "" {
		return
	}
	if size <= 13 {
		drawText(dst, x, y+size-3, text, c)
		return
	}
	face := basicfont.Face7x13
	width := font.MeasureString(face, text).Ceil()
	if width <= 0 {
		return
	}
	src := image.NewRGBA(image.Rect(0, 0, width+1, 14))
	d := &font.Drawer{Dst: src, Src: &image.Uniform{c}, Face: face, Dot: fixed.P(0, 11)}
	d.DrawString(text)

	scale := float64(size) / 13.0
	h := int(float64(src.Bounds().Dy()) * scale)
	w := int(float64(src.Bounds().Dx()) * scale)
	for dy := 0; dy < h; dy++ {
		sy := int(float64(dy) / scale)
		for dx := 0; dx < w; dx++ {
			sx := int(float64(dx) / scale)
			sc := src.RGBAAt(sx, sy)
			if sc.A == 0 {
				continue
			}
			dst.SetRGBA(x+dx, y+dy, sc)
		}
	}
}

func drawText(img *image.RGBA, x, y int, s string, c color.Color) {
	d := &font.Drawer{
		Dst:  img,
		Src:  &image.Uniform{c},
		Face: basicfont.Face7x13,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(strings.TrimRight(s, " "))
}

func fillCircle(img *image.RGBA, c image.Point, r float64, col color.Color) {
	if r <= 0 {
		return
	}
	ri := int(r + 0.5)
	for dy := -ri; dy <= ri; dy++ {
		for dx := -ri; dx <= ri; dx++ {
			if math.Hypot(float64(dx), float64(dy)) <= r {
				img.Set(c.X+dx, c.Y+dy, col)
			}
		}
	}
}

func strokeCircle(img *image.RGBA, c image.Point, r float64, col color.Color) {
	if r <= 0 {
		return
	}
	steps := int(math.Max(48, 2*math.Pi*r))
	for i := 0; i < steps; i++ {
		a := 2 * math.Pi * float64(i) / float64(steps)
		img.Set(c.X+int(math.Cos(a)*r+0.5), c.Y+int(math.Sin(a)*r+0.5), col)
	}
}

func hline(img *image.RGBA, x0, x1, y int, col color.Color) {
	for x := x0; x <= x1; x++ {
		img.Set(x, y, col)
	}
}

func vline(img *image.RGBA, y0, y1, x int, col color.Color) {
	for y := y0; y <= y1; y++ {
		img.Set(x, y, col)
	}
}

func strokeRect(img *image.RGBA, r image.Rectangle, col color.Color) {
	hline(img, r.Min.X, r.Max.X, r.Min.Y, col)
	hline(img, r.Min.X, r.Max.X, r.Max.Y-1, col)
	vline(img, r.Min.Y, r.Max.Y, r.Min.X, col)
	vline(img, r.Min.Y, r.Max.Y, r.Max.X-1, col)
}

// FileName is what the export is called in output_artefacts/: what the picture shows, and no
// characters a file system argues with.
func FileName(place model.ShotPlace, t model.Target, index int) string {
	clean := func(s string) string {
		var b strings.Builder
		for _, r := range s {
			switch {
			case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
				b.WriteRune(r)
			case r == '-' || r == '.':
				b.WriteRune(r)
			default:
				b.WriteRune('_')
			}
		}
		out := strings.Trim(b.String(), "_")
		for strings.Contains(out, "__") {
			out = strings.ReplaceAll(out, "__", "_")
		}
		return out
	}
	dist := fmt.Sprintf("%gm", place.DistanceM)
	if place.DistanceM == math.Trunc(place.DistanceM) {
		dist = fmt.Sprintf("%.0fm", place.DistanceM)
	}
	// the page's own name comes first: two pages at the same distance (page1 50 m, page2 50 m) must
	// not export to the same file, or the second would overwrite the first. A page with no name falls
	// back to its distance.
	page := clean(place.Label)
	if page == "" {
		page = clean(dist)
	}
	parts := []string{page, fmt.Sprintf("t%d", index+1), clean(t.Caliber)}
	if t.Load != nil {
		if powder := t.Load.PowderName(); powder != "" {
			parts = append(parts, clean(powder))
		}
		if t.Load.ChargeGr != nil {
			// grains as typed: no 72.5000002207978 from the kilogram round-trip
			parts = append(parts, trimNumber(*t.Load.ChargeGr))
		}
	}
	return strings.Join(parts, "_") + "_overlay.png"
}

// trimNumber writes a figure to two decimals without trailing zeros: 42.5 stays 42.5, 72.5000002
// becomes 72.5.
func trimNumber(v float64) string {
	s := fmt.Sprintf("%.2f", v)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return s
}
