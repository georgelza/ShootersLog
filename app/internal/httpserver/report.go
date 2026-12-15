////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shotlog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShotLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.21.0
//   File                  :   report.go
//   Created               :   14 Dec 2026
//   Revised               :   15 Dec 2026 @ 08:55
//
//   The printable report: the entry, the conditions, each page's picture with every target's marks, and the
//   measurements.
//
//   Functions/Types:
//       func (Server) handleReport()
//       func overlayPlaced()
//       func (Server) unitsFor()
//       func optNum()
//       func imVelocity()
//       func (Server) volumeU()
//       func (Server) lengthU()
//       func (Server) lengthNum()
//       func (Server) velocityU()
//       func (Server) velocityNumU()
//       func (Server) angleU()
//       func (Server) atzU()
//       func clock()
//       func yesNo()
//       func (Server) inlineOverlay()
//       func shrinkTo()
//       func anyPlaced()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"image"
	"image/jpeg"
	"net/http"
	"os"
	"strings"

	xdraw "golang.org/x/image/draw"

	"logbook/internal/config"
	"logbook/internal/groupmath"
	"logbook/internal/model"
	"logbook/internal/render"
)

// handleReport renders one entry as a printable page. The first page carries what belongs to the
// day: the entry, the conditions, and for each page its settings, its targets, their loads and the
// overlay picture. The measurements — group, chronograph, shot table — start on a new page, so the
// pictures are not broken up by tables.
func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	dir := strings.TrimPrefix(r.URL.Path, "/report/")
	doc, err := s.Store.Load(dir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	units := s.unitsFor(doc)
	e := doc.Entry

	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><head><meta charset="utf-8"><title>Logbook — ` +
		html.EscapeString(e.Date+" "+e.Location.Name) + `</title><style>
body{font-family:system-ui,-apple-system,"Segoe UI",sans-serif;color:#1b1f26;background:#fff;margin:24px;font-size:13px}
h1{font-size:20px;margin:0 0 2px} h2{font-size:15px;margin:20px 0 6px;border-bottom:1px solid #bbb;padding-bottom:3px}
h3{font-size:13px;margin:14px 0 4px}
table{border-collapse:collapse;width:100%;font-size:12px;margin-bottom:6px}
th,td{border:1px solid #bbb;padding:3px 6px;text-align:right} th{background:#eee;font-weight:600}
td.l,th.l{text-align:left} td.v{text-align:right}
.muted{color:#666;font-size:12px} img{max-width:100%;margin:8px 0;border:1px solid #ccc}
.break{page-break-before:always;break-before:page}
table.cards{width:auto;margin:2px 0 8px} table.cards>tbody>tr>td{border:none;padding:0 12px 0 0;vertical-align:top}
table.cards table{width:auto;min-width:200px;margin:0}
@media print{ .noprint{display:none} body{margin:0} }
</style></head><body>`)
	b.WriteString(`<div class="noprint"><button onclick="window.print()">Print / Save as PDF</button></div>`)
	fmt.Fprintf(&b, `<h1>Logbook — %s</h1>`, html.EscapeString(e.Date))

	// ---- the entry ----
	b.WriteString(`<h2>Entry</h2><table>`)
	row := func(label, value string) {
		fmt.Fprintf(&b, `<tr><td class="l">%s</td><td class="l">%s</td></tr>`, html.EscapeString(label), html.EscapeString(value))
	}
	row("date", e.Date)
	row("shooter", e.Shooter)
	row("location", e.Location.Name)
	if e.Location.Latitude != nil || e.Location.Longitude != nil {
		row("latitude / longitude", fmt.Sprintf("%s / %s", optNum(e.Location.Latitude), optNum(e.Location.Longitude)))
	}
	if e.Note != "" {
		row("note", e.Note)
	}
	b.WriteString(`</table>`)

	// ---- the conditions: the same for the whole day ----
	c := e.Conditions
	b.WriteString(`<h2>Conditions</h2><table>`)
	cond := func(label string, v *float64, quantity string) {
		val := "—"
		if v != nil && quantity != "" {
			u := units.UnitFor(quantity)
			val = fmt.Sprintf("%.*f %s", u.Decimals, config.Convert(*v, u), u.ID)
		} else if v != nil {
			val = fmt.Sprintf("%g", *v)
		}
		fmt.Fprintf(&b, `<tr><td class="l">%s</td><td>%s</td></tr>`, html.EscapeString(label), html.EscapeString(val))
	}
	cond("temperature", c.TemperatureC, "temperature")
	cond("air pressure", c.PressureHpa, "pressure")
	cond("humidity %", c.HumidityPct, "")
	cond("wind", c.WindMps, "wind")
	cond("wind direction", c.WindDirDeg, "direction")
	if c.WindReference != "" {
		row("wind direction measured against", c.WindReference)
	}
	cond("shooting direction", c.ShootingDirDeg, "direction")
	cond("inclination (+ up / − down)", c.InclinationDeg, "direction")
	b.WriteString(`</table>`)

	// ---- the pages and their targets: loads and pictures ----
	for _, place := range e.Places {
		fmt.Fprintf(&b, `<h2>Target page — %s</h2>`, html.EscapeString(place.Label))
		b.WriteString(`<table><tr>`)
		fmt.Fprintf(&b, `<td class="l">distance</td><td>%s</td>`, s.lengthU(units, place.DistanceM, "distance"))
		fmt.Fprintf(&b, `<td class="l">reference</td><td>%s</td>`, s.lengthU(units, place.Reference.LengthMm, "length"))
		fmt.Fprintf(&b, `<td class="l">scale</td><td>%.3f px/mm</td>`, place.PxPerMm)
		fmt.Fprintf(&b, `<td class="l">targets</td><td>%d</td>`, len(place.Targets))
		b.WriteString(`</tr><tr>`)
		fmt.Fprintf(&b, `<td class="l">photo</td><td class="l" colspan="5">%s</td>`, html.EscapeString(place.Photo))
		b.WriteString(`</tr></table>`)

		groups := map[string]groupmath.Stats{}
		sessions := map[string]groupmath.Session{}
		for _, t := range place.Targets {
			group, session := stats(doc, place, t)
			groups[t.ID] = group
			sessions[t.ID] = session
			fmt.Fprintf(&b, `<h3>%s · %s</h3>`, html.EscapeString(t.Label), html.EscapeString(t.Caliber))
			b.WriteString(`<table>`)
			trow := func(label, value string) {
				if value == "" {
					return
				}
				fmt.Fprintf(&b, `<tr><td class="l">%s</td><td class="l">%s</td></tr>`, html.EscapeString(label), html.EscapeString(value))
			}
			trow("gun", t.Gun.Name)
			trow("calibre", t.Caliber)
			if t.BulletMm > 0 {
				trow("bullet diameter", s.lengthU(units, t.BulletMm, "diameter"))
			}
			if t.Load != nil {
				trow("bullet", strings.TrimSpace(t.Load.BulletMake+" "+t.Load.BulletModel))
				if t.Load.MassGr != nil {
					u := units.UnitFor("mass")
					trow("bullet mass", fmt.Sprintf("%.*f %s", u.Decimals, config.Convert(*t.Load.MassGr, u), u.ID))
				}
				trow("powder", t.Load.Propellant)
				if t.Load.ChargeGr != nil {
					u := units.UnitFor("charge")
					trow("charge", fmt.Sprintf("%.*f %s", u.Decimals, config.Convert(*t.Load.ChargeGr, u), u.ID))
				}
				if t.Load.COALMm != nil {
					trow("COAL", s.lengthU(units, *t.Load.COALMm, "coal"))
				}
				if t.Load.HeadspaceMm != nil {
					trow("headspace", s.lengthU(units, *t.Load.HeadspaceMm, "headspace"))
				}
				if t.Load.CaseVolumeMl != nil {
					trow("case volume", s.volumeU(units, *t.Load.CaseVolumeMl))
				}
				if t.Load.ShoulderMm != nil {
					trow("shoulder", s.lengthU(units, *t.Load.ShoulderMm, "length"))
				}
				trow("brass", t.Load.BrassMake)
				trow("brass lot", t.Load.BrassLot)
				trow("primer", strings.TrimSpace(t.Load.PrimerMake+" "+t.Load.PrimerModel))
				trow("bullet lot", t.Load.BulletLot)
				trow("powder lot", t.Load.PowderLot)
				trow("load source", t.Load.Source)
				trow("load file", t.Load.Path)
			}
			b.WriteString(`</table>`)
		}

		// One picture per page, with every target's marks on it: the sheet of paper is the page, and
		// the circles of all four targets on it are what the application shows and what was printed.
		if src := s.inlineOverlay(dir, doc, place, groups, sessions, anyPlaced(place)); src != "" {
			fmt.Fprintf(&b, `<img src="%s" alt="%s">`, src, html.EscapeString(place.Label))
		}

		// a target whose cards were never placed gets them printed under the picture, side by side
		for _, t := range place.Targets {
			if overlayPlaced(t) {
				continue
			}
			b.WriteString(`<table class="cards"><tr>`)
			for _, card := range []struct {
				title string
				rows  [][2]string
			}{
				{t.Label, render.GroupRows(units, groups[t.ID])},
				{"Chronograph", render.ChronoRows(units, sessions[t.ID])},
			} {
				fmt.Fprintf(&b, `<td><table><tr><th class="l" colspan="2">%s</th></tr>`, html.EscapeString(card.title))
				for _, row := range card.rows {
					fmt.Fprintf(&b, `<tr><td class="l">%s</td><td class="v">%s</td></tr>`,
						html.EscapeString(row[0]), html.EscapeString(row[1]))
				}
				b.WriteString(`</table></td>`)
			}
			b.WriteString(`</tr></table>`)
		}
	}

	// ---- the measurements, on a new page ----
	b.WriteString(`<div class="break"></div><h1>Measurements — ` + html.EscapeString(e.Date) + `</h1>`)
	for _, place := range e.Places {
		fmt.Fprintf(&b, `<h2>%s</h2>`, html.EscapeString(place.Label))
		for _, t := range place.Targets {
			group, session := stats(doc, place, t)
			fmt.Fprintf(&b, `<h3>%s · %s</h3>`, html.EscapeString(t.Label), html.EscapeString(t.Caliber))
			b.WriteString(`<table><tr><th class="l">holes</th><th class="l">ES</th><th class="l">W / H</th><th class="l">MR</th><th class="l">POI</th><th class="l">ATZ</th><th class="l">CEP</th></tr><tr>`)
			fmt.Fprintf(&b, `<td class="l">%d</td>`, group.Count)
			fmt.Fprintf(&b, `<td class="l">%s (%s)</td>`, s.lengthU(units, group.ESmm, "length"), s.angleU(units, group.GroupMoa, group.GroupMil))
			fmt.Fprintf(&b, `<td class="l">%s / %s</td>`, s.lengthU(units, group.Wmm, "length"), s.lengthU(units, group.Hmm, "length"))
			fmt.Fprintf(&b, `<td class="l">%s</td>`, s.lengthU(units, group.MRmm, "length"))
			fmt.Fprintf(&b, `<td class="l">%s / %s</td>`, s.lengthU(units, group.POIX, "length"), s.lengthU(units, group.POIY, "length"))
			fmt.Fprintf(&b, `<td class="l">U %s · R %s</td>`,
				s.atzU(units, group.ATZUpMoa, group.ATZUpMil, group.ATZUpIn, group.ATZUpCm),
				s.atzU(units, group.ATZRightMoa, group.ATZRightMil, group.ATZRightIn, group.ATZRightCm))
			fmt.Fprintf(&b, `<td class="l">%s</td>`, s.lengthU(units, group.CEPmm, "length"))
			b.WriteString(`</tr></table>`)

			if session.Count > 0 {
				b.WriteString(`<table><tr><th class="l">shots</th><th class="l">average</th><th class="l">SD (n−1)</th><th class="l">SD (n)</th><th class="l">spread</th></tr><tr>`)
				fmt.Fprintf(&b, `<td class="l">%d</td>`, session.Count)
				fmt.Fprintf(&b, `<td class="l">%s</td>`, s.velocityU(units, session.Average))
				fmt.Fprintf(&b, `<td class="l">%s</td>`, s.velocityU(units, session.SD))
				fmt.Fprintf(&b, `<td class="l">%s</td>`, s.velocityU(units, session.SDPop))
				fmt.Fprintf(&b, `<td class="l">%s</td>`, s.velocityU(units, session.Spread))
				b.WriteString(`</tr></table>`)
			}

			if len(t.Impacts) > 0 {
				vu := units.UnitFor("velocity")
				lu := units.UnitFor("length")
				fmt.Fprintf(&b, `<table><tr><th>#</th><th>time</th><th>v [%s]</th><th>x [%s]</th><th>y [%s]</th><th>counted</th></tr>`,
					html.EscapeString(vu.ID), html.EscapeString(lu.ID), html.EscapeString(lu.ID))
				for _, im := range t.Impacts {
					fmt.Fprintf(&b, `<tr><td>%d</td><td>%s</td><td class="v">%s</td><td class="v">%s</td><td class="v">%s</td><td>%s</td></tr>`,
						im.N, clock(im.Time), s.velocityNumU(units, imVelocity(doc, t, im)), s.lengthNum(units, im.Xmm, lu), s.lengthNum(units, im.Ymm, lu),
						yesNo(!im.Ignored))
				}
				b.WriteString(`</table>`)
			}
		}
	}
	b.WriteString(`</body></html>`)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(b.String()))
}

// overlayPlaced says whether the cards have been put on the page: the chronograph card is created
// the first time the overlay is shown, so its placement is what records the user's choice. Until
// then the report lays the two cards out itself, under the picture.
func overlayPlaced(t model.Target) bool {
	c := t.PanelChrono
	return c.X != 0 || c.Y != 0 || c.Scale != 0
}

// unitsFor is the config overlaid by the entry's own choices.
func (s *Server) unitsFor(doc *model.Document) *config.Config {
	merged := config.Default()
	merged.Units = map[string]string{}
	for k, v := range s.Config.Units {
		merged.Units[k] = v
	}
	for k, v := range doc.Units {
		if v != "" {
			merged.Units[k] = v
		}
	}
	return merged
}

func optNum(v *float64) string {
	if v == nil {
		return "—"
	}
	return fmt.Sprintf("%g", *v)
}

// imVelocity is the speed shown for one hole: its own, or the one its dataset shot carries.
func imVelocity(doc *model.Document, t model.Target, im model.Impact) *float64 {
	if im.Velocity != nil {
		return im.Velocity
	}
	var ds *model.Dataset
	for i := range doc.Entry.Datasets {
		if doc.Entry.Datasets[i].ID == t.Dataset {
			ds = &doc.Entry.Datasets[i]
		}
	}
	if ds == nil {
		return nil
	}
	if im.DatasetShot == -1 {
		return nil // deliberately unlinked: this hole reads no shot
	}
	idx := 0
	switch {
	case im.DatasetShot > 0:
		idx = im.DatasetShot - 1
	case t.First > 0:
		idx = t.First + im.N - 2
	default:
		return nil
	}
	if idx >= 0 && idx < len(ds.Shots) {
		v := ds.Shots[idx].Velocity
		return &v
	}
	return nil
}

// volumeU is the case volume in the unit the entry was measured in.
func (s *Server) volumeU(cfg *config.Config, ml float64) string {
	u := cfg.UnitFor("volume")
	return fmt.Sprintf("%.*f %s", u.Decimals, config.Convert(ml, u), u.ID)
}

func (s *Server) lengthU(cfg *config.Config, mm float64, quantity string) string {
	u := cfg.UnitFor(quantity)
	return fmt.Sprintf("%.*f %s", u.Decimals, config.Convert(mm, u), u.ID)
}

func (s *Server) lengthNum(cfg *config.Config, mm float64, u config.Unit) string {
	return fmt.Sprintf("%.*f", u.Decimals, config.Convert(mm, u))
}

func (s *Server) velocityU(cfg *config.Config, v *float64) string {
	if v == nil {
		return "—"
	}
	u := cfg.UnitFor("velocity")
	return fmt.Sprintf("%.*f %s", u.Decimals, config.Convert(*v, u), u.ID)
}

func (s *Server) velocityNumU(cfg *config.Config, v *float64) string {
	if v == nil {
		return "—"
	}
	u := cfg.UnitFor("velocity")
	return fmt.Sprintf("%.*f", u.Decimals, config.Convert(*v, u))
}

func (s *Server) angleU(cfg *config.Config, moa, mil float64) string {
	u := cfg.UnitFor("angular")
	if u.ID == "mil" {
		return fmt.Sprintf("%.*f mil", u.Decimals, mil)
	}
	return fmt.Sprintf("%.*f moa", u.Decimals, moa)
}

func (s *Server) atzU(cfg *config.Config, moa, mil, in, cm float64) string {
	u := cfg.UnitFor("atz")
	v := moa
	switch u.ID {
	case "mil":
		v = mil
	case "in":
		v = in
	case "cm":
		v = cm
	}
	return fmt.Sprintf("%.*f %s", u.Decimals, v, u.ID)
}

func clock(c *model.Clock) string {
	if c == nil {
		return "—"
	}
	return string(*c)
}

func yesNo(b bool) string {
	if b {
		return "✓"
	}
	return "—"
}

// reportMaxPx is how large an embedded picture is allowed to be. A 5712-pixel photograph encoded as
// PNG made a 120 MB report that the window's frame would not render; at this size the whole document
// is a couple of megabytes and prints at 200 dpi on A4.
const reportMaxPx = 1800

// inlineOverlay renders one page — every target's marks on it — as a data URI: the report always
// shows the holes as they are, never as they looked when someone last pressed Export.
func (s *Server) inlineOverlay(dir string, doc *model.Document, place model.ShotPlace,
	groups map[string]groupmath.Stats, sessions map[string]groupmath.Session, card bool) string {
	if place.Photo == "" {
		return ""
	}
	f, err := os.Open(s.Store.Abs(dir, place.Photo))
	if err != nil {
		return ""
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return ""
	}
	out := render.Page(img, place, doc.Entry, groups, sessions, s.Config, render.Options{Card: card, Numbers: true})
	out = shrinkTo(out, reportMaxPx)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: 90}); err != nil {
		return ""
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// shrinkTo scales a picture down so its longer side is at most maxPx; smaller ones are left alone.
func shrinkTo(img image.Image, maxPx int) image.Image {
	b := img.Bounds()
	long := b.Dx()
	if b.Dy() > long {
		long = b.Dy()
	}
	if long <= maxPx {
		return img
	}
	scale := float64(maxPx) / float64(long)
	w := int(float64(b.Dx())*scale + 0.5)
	h := int(float64(b.Dy())*scale + 0.5)
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(out, out.Bounds(), img, b, xdraw.Over, nil)
	return out
}

// anyPlaced says whether any target of the page has its cards on it; when none has, the report lays
// the cards out under the picture instead.
func anyPlaced(place model.ShotPlace) bool {
	for _, t := range place.Targets {
		if overlayPlaced(t) {
			return true
		}
	}
	return false
}
