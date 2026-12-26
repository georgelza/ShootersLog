////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.22.7.1
//   File                  :   report.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   The printable report: the heading with the logo, the entry, the conditions, each target's picture with its two
//   cards, and the measurements.
//
//   Functions/Types:
//       func (Server) handleReport()
//       func (Server) fieldUnit()
//       func unitsWith()
//       func (Server) unitsFor()
//       func optNum()
//       func impactShot()
//       func imVelocity()
//       func (Server) volumeU()
//       func (Server) lengthU()
//       func (Server) lengthNum()
//       func (Server) velocityU()
//       func (Server) velocityNumU()
//       func (Server) angleU()
//       func (Server) atzU()
//       func clock()
//       func (Server) dateText()
//       func (Server) clockText()
//       func yesNo()
//       func (Server) inlineOverlay()
//       func logoDataURI()
//       func shrinkTo()
//       func landscapeClass()
//       func isPicture()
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
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	xdraw "golang.org/x/image/draw"

	"logbook/internal/config"
	"logbook/internal/groupmath"
	"logbook/internal/logging"
	"logbook/internal/model"
	"logbook/internal/render"
)

// handleReport serves the printable page of one entry from ReportHTML.
func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	dir := strings.TrimPrefix(r.URL.Path, "/report/")
	body, err := s.ReportHTML(dir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	logging.Infof("report opened: %s", dir)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(body))
}

// ReportHTML renders one entry as a printable page. The first page carries what belongs to the
// day: the entry, the conditions, and for each page its settings, its targets, their loads and the
// overlay picture. The measurements — group, chronograph, shot table — start on a new page, so the
// pictures are not broken up by tables. Export (RTF, Word) converts this same document.
func (s *Server) ReportHTML(dir string) (string, error) {
	doc, err := s.Store.Load(dir)
	if err != nil {
		return "", err
	}
	units := s.unitsFor(doc)
	e := doc.Entry
	derived := derive(doc)
	trajCond := conditionsFor(e.Conditions)
	pageSize, orientation := "A4", "portrait"
	if s.Config != nil {
		if s.Config.Report.PageSize != "" {
			pageSize = s.Config.Report.PageSize
		}
		if s.Config.Report.Orientation == "landscape" {
			orientation = "landscape"
		}
	}

	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><head><meta charset="utf-8"><title>ShootersLog — ` +
		html.EscapeString(s.dateText(e.Date)+" "+e.Location.Name) + `</title><style>
.doc{font-family:system-ui,-apple-system,"Segoe UI",sans-serif;color:#1b1f26;background:#fff;padding:24px;font-size:13px}
.doc h1{font-size:20px;margin:0 0 2px} .doc h2{font-size:15px;margin:20px 0 6px;border-bottom:1px solid #bbb;padding-bottom:3px}
.doc .report-head{display:flex;align-items:center;justify-content:space-between;gap:16px;margin:0 0 6px}
.doc .report-head h1{margin:0}
.doc img.logo{width:68px;height:68px;border:0;margin:0}
.doc h3{font-size:13px;margin:14px 0 4px}
.doc table{border-collapse:collapse;width:100%;font-size:12px;margin-bottom:6px}
.doc th,.doc td{border:1px solid #bbb;padding:3px 6px;text-align:right} .doc th{background:#eee;font-weight:600}
.doc td.l,.doc th.l{text-align:left} .doc td.v{text-align:right}
.doc .chronofile{margin:2px 0 4px;font-size:12px} .doc .chronofile b{font-weight:600}
.doc .muted{color:#666;font-size:12px} .doc img{max-width:100%;margin:8px 0;border:1px solid #ccc}
@page{size:` + pageSize + ` ` + orientation + `;margin:12mm}
.doc .break{page-break-before:always;break-before:page}
/* every target is one sheet: its block (with the page heading on the first) is never split, and each
   target after the first starts a new sheet */
.doc .target-block{page-break-inside:avoid;break-inside:avoid}
.doc .target-block + .target-block{page-break-before:always;break-before:page}
@media print{
  .doc{padding:0}
  .doc th,.doc td{padding:2px 6px}
  .doc img{max-width:100%;max-height:12cm;page-break-inside:avoid;break-inside:avoid}
  /* on a landscape sheet the height is short: the load table and the picture share the row */
  .doc.landscape .target-block{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr);column-gap:8mm;align-items:start}
  .doc.landscape .target-block h3{grid-column:1 / -1}
  .doc.landscape .target-block table{margin-bottom:0}
  .doc.landscape .target-block img{max-height:10cm;margin:0;justify-self:center}
}
</style></head><body style="margin:0;background:#fff"><div class="doc` + landscapeClass(orientation) + `">`)
	b.WriteString(`<div class="report-head"><h1>ShootersLog</h1>`)
	if src := logoDataURI(); src != "" {
		fmt.Fprintf(&b, `<img class="logo" src="%s" alt="ShootersLog">`, src)
	}
	b.WriteString(`</div>`)

	// ---- the entry ----
	b.WriteString(`<h2>Entry</h2><table>`)
	row := func(label, value string) {
		fmt.Fprintf(&b, `<tr><td class="l">%s</td><td class="l">%s</td></tr>`, html.EscapeString(label), html.EscapeString(value))
	}
	row("date", s.dateText(e.Date))
	row("shooter", e.Shooter)
	row("location", e.Location.Name)
	if e.Location.Latitude != nil || e.Location.Longitude != nil {
		row("latitude / longitude", fmt.Sprintf("%s / %s", optNum(e.Location.Latitude), optNum(e.Location.Longitude)))
	}
	if e.Location.AltitudeM != nil {
		u := units.UnitFor("altitude")
		row("altitude (above sea level)", fmt.Sprintf("%.*f %s", u.Decimals, config.Convert(*e.Location.AltitudeM, u), u.ID))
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
	if ws := c.WeatherSource; ws != nil {
		names := map[string]string{"kestrel": "Kestrel", "calypso": "Calypso Mini All-in-One", "vortex": "VORTEX ACE Ballistic Weather Meter"}
		parts := []string{}
		if ws.Device != "" {
			if n := names[ws.Device]; n != "" {
				parts = append(parts, n)
			} else {
				parts = append(parts, ws.Device)
			}
		}
		if ws.Model != "" {
			parts = append(parts, ws.Model)
		}
		if ws.Version != "" {
			parts = append(parts, ws.Version)
		}
		if ws.VersionDate != "" {
			parts = append(parts, "from "+ws.VersionDate)
		}
		if ws.File != "" {
			parts = append(parts, ws.File)
		}
		if ws.ReadingTime != "" {
			parts = append(parts, "@ "+ws.ReadingTime)
		}
		if len(parts) > 0 {
			row("weather source", strings.Join(parts, " · "))
		}
	}
	b.WriteString(`</table>`)

	// ---- the pages and their targets: loads and pictures ----
	for _, place := range e.Places {
		// the page's heading and settings belong to its first target's sheet, so the two are one block
		// and cannot be split by a page break
		var head strings.Builder
		head.WriteString(`<div class="page-head">`)
		fmt.Fprintf(&head, `<h2>Target page — %s</h2>`, html.EscapeString(place.Label))
		head.WriteString(`<table><tr>`)
		fmt.Fprintf(&head, `<td class="l">distance</td><td>%s</td>`, s.lengthU(units, place.DistanceM, "distance"))
		if place.IsSteel() {
			fmt.Fprintf(&head, `<td class="l">kind</td><td>steel / plate</td>`)
			fmt.Fprintf(&head, `<td class="l">targets</td><td>%d</td>`, len(place.Targets))
			head.WriteString(`</tr></table></div>`)
		} else {
			fmt.Fprintf(&head, `<td class="l">reference</td><td>%s</td>`, s.lengthU(units, place.Reference.LengthMm, "length"))
			fmt.Fprintf(&head, `<td class="l">scale</td><td>%.3f px/mm</td>`, place.PxPerMm)
			fmt.Fprintf(&head, `<td class="l">targets</td><td>%d</td>`, len(place.Targets))
			head.WriteString(`</tr><tr>`)
			fmt.Fprintf(&head, `<td class="l">photo</td><td class="l" colspan="5">%s</td>`, html.EscapeString(place.Photo))
			head.WriteString(`</tr></table></div>`)
		}
		if len(place.Targets) == 0 {
			b.WriteString(`<div class="target-block">` + head.String() + `</div>`)
			continue
		}

		groups := map[string]groupmath.Stats{}
		sessions := map[string]groupmath.Session{}
		for i, t := range place.Targets {
			group, session := stats(doc, place, t)
			groups[t.ID] = group
			sessions[t.ID] = session
			b.WriteString(`<div class="target-block">`)
			if i == 0 {
				b.WriteString(head.String())
			}
			fmt.Fprintf(&b, `<h3>%s · %s</h3>`, html.EscapeString(t.Label), html.EscapeString(t.Caliber))
			b.WriteString(`<table>`)
			trow := func(label, value string) {
				if value == "" {
					return
				}
				fmt.Fprintf(&b, `<tr><td class="l">%s</td><td class="l">%s</td></tr>`, html.EscapeString(label), html.EscapeString(value))
			}
			// this target's own unit overrides, field by field (a deviation kept in the logbook),
			// over the entry's and config's defaults
			valU := func(v float64, u config.Unit) string {
				return fmt.Sprintf("%.*f %s", u.Decimals, config.Convert(v, u), u.ID)
			}
			trow("gun", t.Gun.Name)
			trow("calibre", t.Caliber)
			if t.BulletMm > 0 {
				trow("bullet diameter", valU(t.BulletMm, s.fieldUnit(units, t.Units, "diameter", "diameter")))
			}
			if t.Load != nil {
				trow("bullet", strings.TrimSpace(t.Load.BulletMake+" "+t.Load.BulletModel))
				if t.Load.MassGr != nil {
					trow("bullet mass", valU(*t.Load.MassGr, s.fieldUnit(units, t.Units, "mass", "mass")))
				}
				if t.Load.BulletLengthMm != nil {
					trow("bullet length", valU(*t.Load.BulletLengthMm, s.fieldUnit(units, t.Units, "bulletLength", "length")))
				}
				if t.Load.G1BC != nil {
					trow("G1 BC", strconv.FormatFloat(*t.Load.G1BC, 'f', -1, 64))
				}
				if t.Load.G7BC != nil {
					trow("G7 BC", strconv.FormatFloat(*t.Load.G7BC, 'f', -1, 64))
				}
				trow("powder", t.Load.PowderName())
				if t.Load.ChargeGr != nil {
					trow("powder charge", valU(*t.Load.ChargeGr, s.fieldUnit(units, t.Units, "charge", "charge")))
				}
				if t.Load.COALMm != nil {
					trow("COAL", valU(*t.Load.COALMm, s.fieldUnit(units, t.Units, "coal", "coal")))
				}
				if t.Load.HeadspaceMm != nil {
					trow("ogive", valU(*t.Load.HeadspaceMm, s.fieldUnit(units, t.Units, "headspace", "headspace")))
				}
				if t.Load.NeckTensionMm != nil {
					trow("neck tension", valU(*t.Load.NeckTensionMm, s.fieldUnit(units, t.Units, "neckTension", "length")))
				}
				if t.Load.NeckWallThicknessMm != nil {
					trow("neck wall thickness", valU(*t.Load.NeckWallThicknessMm, s.fieldUnit(units, t.Units, "neckWall", "headspace")))
				}
				if t.Load.CaseVolumeMl != nil {
					trow("brass case volume", valU(*t.Load.CaseVolumeMl, s.fieldUnit(units, t.Units, "volume", "volume")))
				}
				if t.Load.ShoulderMm != nil {
					trow("case headspace", valU(*t.Load.ShoulderMm, s.fieldUnit(units, t.Units, "shoulder", "length")))
				}
				trow("brass", t.Load.BrassMake)
				trow("brass lot", t.Load.BrassLot)
				trow("primer", strings.TrimSpace(t.Load.PrimerMake+" "+t.Load.PrimerModel))
				trow("primer lot", t.Load.PrimerLot)
				trow("bullet lot", t.Load.BulletLot)
				trow("powder lot", t.Load.PowderLot)
				trow("load source", t.Load.Source)
				trow("load file", t.Load.Path)
			}
			b.WriteString(`</table>`)

			// this target's own picture: the page's photograph with its marks and its two cards —
			// a page of four targets is printed once per target, each with its own group and chrono
			if !place.IsSteel() {
				if src := s.inlineOverlay(dir, doc, place, t, group, session, chronoExtraFor(derived, place.ID, t.ID)); src != "" {
					fmt.Fprintf(&b, `<img src="%s" alt="%s">`, src, html.EscapeString(place.Label+" · "+t.Label))
				}
			}
			b.WriteString(`</div>`)
		}
	}

	// ---- the measurements, on a new page ----
	b.WriteString(`<div class="break"></div><h1>Measurements</h1>`)
	for _, place := range e.Places {
		fmt.Fprintf(&b, `<h2>%s</h2>`, html.EscapeString(place.Label))
		for _, t := range place.Targets {
			group, session := stats(doc, place, t)
			extras := chronoExtraFor(derived, place.ID, t.ID)
			fmt.Fprintf(&b, `<h3>%s · %s</h3>`, html.EscapeString(t.Label), html.EscapeString(t.Caliber))

			// the measurement tables follow the same row selection as the overlay boxes and the
			// right-hand cards (config.json's overlay defaults, overridden per target in logbook.json);
			// the document itself always keeps every stored value. Steel has no paper geometry, so
			// its summary is shots / hits / misses / hit %, not a group table.
			type tableCell struct {
				id, label string
				value     func() string
			}
			if place.IsSteel() {
				shots, hits := 0, 0
				for _, im := range t.Impacts {
					if im.Ignored {
						continue
					}
					shots++
					if im.Hit {
						hits++
					}
				}
				pct := "—"
				if shots > 0 {
					pct = fmt.Sprintf("%.0f%%", math.Round(float64(hits)*100/float64(shots)))
				}
				fmt.Fprintf(&b, `<table><tr><th class="l">shots</th><th class="l">hits</th><th class="l">misses</th><th class="l">hit %%</th></tr>`+
					`<tr><td class="l">%d</td><td class="l">%d</td><td class="l">%d</td><td class="l">%s</td></tr></table>`,
					shots, hits, shots-hits, pct)
			} else {
				groupSel := map[string]bool{}
				for _, id := range render.OverlaySelection(t, s.Config, "group") {
					groupSel[id] = true
				}
				groupDefs := []tableCell{
					{"holes", "shots", func() string { return fmt.Sprintf("%d", group.Count) }},
					{"es", "ES", func() string {
						return fmt.Sprintf("%s (%s)", s.lengthU(units, group.ESmm, "length"), s.angleU(units, group.GroupMoa, group.GroupMil))
					}},
					{"wh", "W / H", func() string {
						return fmt.Sprintf("%s / %s", s.lengthU(units, group.Wmm, "length"), s.lengthU(units, group.Hmm, "length"))
					}},
					{"mr", "MR", func() string { return s.lengthU(units, group.MRmm, "length") }},
					{"poi", "POI", func() string {
						return fmt.Sprintf("%s / %s", s.lengthU(units, group.POIX, "length"), s.lengthU(units, group.POIY, "length"))
					}},
					{"atz", "ATZ", func() string {
						return fmt.Sprintf("U %s · R %s",
							s.atzU(units, group.ATZUpMoa, group.ATZUpMil, group.ATZUpIn, group.ATZUpCm),
							s.atzU(units, group.ATZRightMoa, group.ATZRightMil, group.ATZRightIn, group.ATZRightCm))
					}},
					{"cep", "CEP", func() string { return s.lengthU(units, group.CEPmm, "length") }},
				}
				head, row := `<tr>`, `<tr>`
				for _, d := range groupDefs {
					if !groupSel[d.id] {
						continue
					}
					head += `<th class="l">` + html.EscapeString(d.label) + `</th>`
					row += `<td class="l">` + html.EscapeString(d.value()) + `</td>`
				}
				if head != `<tr>` {
					b.WriteString(`<table>` + head + `</tr>` + row + `</tr></table>`)
				} else {
					b.WriteString(`<p class="muted">no Group values selected</p>`)
				}
			}

			chronoSel := map[string]bool{}
			for _, id := range render.OverlaySelection(t, s.Config, "chrono") {
				chronoSel[id] = true
			}
			secsOf := func(v *float64) string {
				if v == nil {
					return "—"
				}
				return fmt.Sprintf("%.3f s", *v)
			}
			chronoDefs := []tableCell{
				{"shots", "shots", func() string { return fmt.Sprintf("%d", session.Count) }},
				{"average", "average", func() string { return s.velocityU(units, session.Average) }},
				{"sd", "sd (n−1)", func() string { return s.velocityU(units, session.SD) }},
				{"sdPop", "sd (n)", func() string { return s.velocityU(units, session.SDPop) }},
				{"spread", "spread", func() string { return s.velocityU(units, session.Spread) }},
				{"tof", "tof", func() string { return secsOf(extras.TimeToTargetS) }},
				{"supersonic", "s-t-s", func() string {
					if extras.SupersonicDistanceM == nil {
						return "—"
					}
					out := s.lengthU(units, *extras.SupersonicDistanceM, "distance")
					if extras.SupersonicTimeS != nil {
						out += fmt.Sprintf(" (%.3f s)", *extras.SupersonicTimeS)
					}
					return out
				}},
				{"spin", "spin", func() string {
					if extras.SpinRpm == nil {
						return "—"
					}
					return fmt.Sprintf("%.0f rpm", math.Round(*extras.SpinRpm))
				}},
			}
			if session.Count > 0 {
				head, row := `<tr>`, `<tr>`
				for _, d := range chronoDefs {
					if !chronoSel[d.id] {
						continue
					}
					head += `<th class="l">` + html.EscapeString(d.label) + `</th>`
					row += `<td class="l">` + html.EscapeString(d.value()) + `</td>`
				}
				if head != `<tr>` {
					b.WriteString(`<table>` + head + `</tr>` + row + `</tr></table>`)
				} else {
					b.WriteString(`<p class="muted">no Chronograph values selected</p>`)
				}
			}

			if len(t.Impacts) > 0 {
				vu := units.UnitFor("velocity")
				lu := units.UnitFor("length")
				// the chronograph file(s) this target reads: its default session plus any session a
				// hole/shot was linked to from another file, once above the table
				seenFiles := map[string]bool{}
				var chronoNames []string
				addDatasetName := func(id string) {
					ds := datasetByID(doc, id)
					if ds == nil || seenFiles[ds.ID] {
						return
					}
					seenFiles[ds.ID] = true
					name := filepath.Base(ds.File)
					if name == "" || name == "." {
						if len(ds.Files) > 0 {
							name = filepath.Base(ds.Files[0])
						}
					}
					if name != "" && name != "." {
						chronoNames = append(chronoNames, name)
					}
				}
				addDatasetName(t.Dataset)
				for _, im := range t.Impacts {
					addDatasetName(impactDatasetID(t, im))
				}
				chronoFile := "—"
				if len(chronoNames) > 0 {
					chronoFile = strings.Join(chronoNames, ", ")
				}
				eu := units.UnitFor("energy")
				var massGr float64
				if t.Load != nil && t.Load.MassGr != nil {
					massGr = *t.Load.MassGr
				}
				fmt.Fprintf(&b, `<p class="chronofile">chrono file: <b>%s</b></p>`, html.EscapeString(chronoFile))
				if place.IsSteel() {
					fmt.Fprintf(&b, `<table><tr><th>#</th><th>shot</th><th>time</th><th>v [%s]</th><th>at target [%s]</th><th>energy [%s]</th><th>PF</th><th>hit</th><th>counted</th></tr>`,
						html.EscapeString(vu.ID), html.EscapeString(vu.ID), html.EscapeString(eu.ID))
				} else {
					fmt.Fprintf(&b, `<table><tr><th>#</th><th>shot</th><th>time</th><th>v [%s]</th><th>at target [%s]</th><th>energy [%s]</th><th>PF</th><th>x [%s]</th><th>y [%s]</th><th>counted</th></tr>`,
						html.EscapeString(vu.ID), html.EscapeString(vu.ID), html.EscapeString(eu.ID), html.EscapeString(lu.ID), html.EscapeString(lu.ID))
				}
				for _, im := range t.Impacts {
					shot := "—"
					_, sh, n := impactShot(doc, t, im)
					if n > 0 {
						shot = strconv.Itoa(n)
					}
					v := imVelocity(doc, t, im)
					e, pf := energyAndPower(sh, v, massGr)
					energy, power, atTarget := "—", "—", "—"
					if e != nil {
						energy = fmt.Sprintf("%.*f", eu.Decimals, config.Convert(*e, eu))
					}
					if pf != nil {
						power = fmt.Sprintf("%.0f", *pf)
					}
					if tv, _ := targetVelocity(t, place.DistanceM, v, trajCond); tv != nil {
						atTarget = fmt.Sprintf("%.*f", vu.Decimals, config.Convert(*tv, vu))
					}
					if place.IsSteel() {
						hit := "miss"
						if im.Hit {
							hit = "hit"
						}
						fmt.Fprintf(&b, `<tr><td>%d</td><td>%s</td><td>%s</td><td class="v">%s</td><td class="v">%s</td><td class="v">%s</td><td class="v">%s</td><td class="v">%s</td><td>%s</td></tr>`,
							im.N, shot, s.clockText(im.Time), s.velocityNumU(units, v), atTarget, energy, power, hit, yesNo(!im.Ignored))
					} else {
						fmt.Fprintf(&b, `<tr><td>%d</td><td>%s</td><td>%s</td><td class="v">%s</td><td class="v">%s</td><td class="v">%s</td><td class="v">%s</td><td class="v">%s</td><td class="v">%s</td><td>%s</td></tr>`,
							im.N, shot, s.clockText(im.Time), s.velocityNumU(units, v), atTarget, energy, power, s.lengthNum(units, im.Xmm, lu), s.lengthNum(units, im.Ymm, lu),
							yesNo(!im.Ignored))
					}
				}
				b.WriteString(`</table>`)
			}
		}
	}
	b.WriteString(`</div></body></html>`)
	return b.String(), nil
}

// fieldUnit resolves the unit for one load field: the target's own override for that field (or an
// old quantity-level override), else the entry/config default. Field-level keys keep e.g. neck
// tension's unit from changing shoulder's or bullet length's.
func (s *Server) fieldUnit(base *config.Config, own map[string]string, field, quantity string) config.Unit {
	id := ""
	if own != nil {
		id = own[field]
		if id == "" && quantity == "length" && field != quantity {
			id = own[quantity] // old shared length override
		}
	}
	if id == "" {
		return base.UnitFor(quantity)
	}
	merged := *base
	merged.Units = map[string]string{}
	for k, v := range base.Units {
		merged.Units[k] = v
	}
	merged.Units[quantity] = id
	return merged.UnitFor(quantity)
}

// unitsWith lays one target's own unit choices over the entry's: a target's load may be printed in
// units of its own (millimetres for one, inches for another on the same page).
func unitsWith(base *config.Config, own map[string]string) *config.Config {
	if len(own) == 0 {
		return base
	}
	out := config.Default()
	out.Units = map[string]string{}
	for k, v := range base.Units {
		out.Units[k] = v
	}
	for k, v := range own {
		if v != "" {
			out.Units[k] = v
		}
	}
	return out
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

// impactShot is the chronograph row one hole reads: the session the hole/shot belongs to, the shot
// in that session and the shot's 1-based number (the shot's own N, or its place in the file). The
// impact's own dataset wins, else the target's default; the hole's own datasetShot wins; otherwise
// the target's firstShot and the hole's order decide it. A hole unlinked in the shot table reads
// none, and a target with no session has none.
func impactShot(doc *model.Document, t model.Target, im model.Impact) (*model.Dataset, *model.ChronoShot, int) {
	if im.DatasetShot == -1 {
		return nil, nil, 0
	}
	ds := datasetByID(doc, impactDatasetID(t, im))
	if ds == nil {
		return nil, nil, 0
	}
	idx := -1
	switch {
	case im.DatasetShot > 0:
		idx = im.DatasetShot - 1
	case t.First > 0:
		idx = t.First + im.N - 2
	}
	if idx < 0 || idx >= len(ds.Shots) {
		return ds, nil, 0
	}
	sh := &ds.Shots[idx]
	n := sh.N
	if n <= 0 {
		n = idx + 1
	}
	return ds, sh, n
}

// imVelocity is the speed shown for one hole: its own, or the one its dataset shot carries.
func imVelocity(doc *model.Document, t model.Target, im model.Impact) *float64 {
	if im.Velocity != nil {
		return im.Velocity
	}
	_, sh, _ := impactShot(doc, t, im)
	if sh == nil {
		return nil
	}
	v := sh.Velocity
	return &v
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

// dateText shows an entry's stored yyyy-mm-dd date in Settings' date format.
func (s *Server) dateText(v string) string {
	format := "dd/mm/yyyy"
	if s.Config != nil && s.Config.DateFormat == "mm/dd/yyyy" {
		format = "mm/dd/yyyy"
	}
	if len(v) >= 10 && v[4] == '-' && v[7] == '-' {
		y, m, d := v[0:4], v[5:7], v[8:10]
		if format == "mm/dd/yyyy" {
			return m + "/" + d + "/" + y
		}
		return d + "/" + m + "/" + y
	}
	return v
}

// clockText shows a chronograph time in Settings' time format: 24h or 12h with AM/PM.
func (s *Server) clockText(c *model.Clock) string {
	if c == nil {
		return "—"
	}
	raw := string(*c)
	parts := strings.Split(raw, ":")
	if len(parts) < 2 {
		return raw
	}
	h, err := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err != nil || err2 != nil {
		return raw
	}
	sec := ""
	if len(parts) > 2 {
		sec = ":" + parts[2]
	}
	if s.Config != nil && s.Config.TimeFormat == "12h" {
		ap := "AM"
		if h >= 12 {
			ap = "PM"
		}
		h12 := h % 12
		if h12 == 0 {
			h12 = 12
		}
		return fmt.Sprintf("%d:%02d%s %s", h12, m, sec, ap)
	}
	return fmt.Sprintf("%02d:%02d%s", h, m, sec)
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

// inlineOverlay renders one target's picture — the page's photograph with that target's aim, holes
// and group, and its two cards — as a data URI: the report always shows the holes as they are, never
// as they looked when someone last pressed Export.
func (s *Server) inlineOverlay(dir string, doc *model.Document, place model.ShotPlace, t model.Target,
	group groupmath.Stats, session groupmath.Session, extra render.ChronoExtra) string {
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
	out := render.Target(img, place, t, doc.Entry, group, session, s.Config,
		render.Options{Card: true, Numbers: true, Chrono: extra})
	out = shrinkTo(out, reportMaxPx)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: 90}); err != nil {
		return ""
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// logoDataURI is the program's icon, embedded so the report keeps its mark when saved or printed.
func logoDataURI() string {
	data, err := webFS.ReadFile("web/logo.png")
	if err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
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

// landscapeClass marks the document so the print stylesheet can lay a target out for a landscape
// sheet (the load table beside the picture).
func landscapeClass(orientation string) string {
	if orientation == "landscape" {
		return " landscape"
	}
	return ""
}

// isPicture says whether a file name has a picture's extension.
func isPicture(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".heic":
		return true
	}
	return false
}
