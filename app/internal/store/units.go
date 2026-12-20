////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   store
//   Version               :   0.21.0
//   File                  :   units.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   The units codec: numbers on disk in the entry's units, SI in memory, and the walk that converts only what is a
//   measurement.
//
//   Functions/Types:
//       type unitSet map
//       func unitsOf()
//       func setFromUnitSet()
//       func mergedUnitSet()
//       func conv()
//       func objects()
//       func convert()
//       func mergedUnits()
//       func encodeJSON()
//       func decodeJSON()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package store

import (
	"encoding/json"
	"fmt"

	"logbook/internal/config"
	"logbook/internal/model"
)

// The document stores its numbers in the units recorded in its own "units" block, which the
// settings file decides (config.json). In memory everything stays SI, so the geometry and the
// statistics never depend on what the user chose to look at.
//
// The conversion is deliberately **path-based, not generic**: a walk over every number would also
// catch the pixel coordinates (reference.from.x, panel.x) and the label offsets, which are not
// lengths on paper. Each converted field is named here, once.

// unitSet is a quantity -> unit map. It is a map rather than a struct so that every quantity the
// settings know about (distance, diameter, mass, charge, coal, headspace, ...) travels with the
// document; a missing key falls back to config.json.
type unitSet = map[string]string

func unitsOf(cfg *config.Config) unitSet {
	if cfg == nil {
		cfg = config.Default()
	}
	out := unitSet{}
	for _, q := range cfg.Quantities() {
		out[q.ID] = q.Chosen
	}
	return out
}

func setFromUnitSet(u unitSet) *config.Config {
	c := config.Default()
	c.Units = map[string]string{}
	for k, v := range u {
		if v != "" {
			c.Units[k] = v
		}
	}
	return c
}

// mergedUnitSet overlays a summary's own unit names on the document's.
func mergedUnitSet(base *config.Config, own unitSet) unitSet {
	out := unitsOf(base)
	for k, v := range own {
		if v != "" {
			out[k] = v
		}
	}
	return out
}

// conv renames and converts one scalar inside `m`. scale bridges a field whose SI unit is not the
// quantity's base (distance is metres, the length base is millimetres).
func conv(m map[string]any, cfg *config.Config, toPlain bool, siKey, plainKey, quantity string, scale float64) {
	from, to := siKey, plainKey
	if !toPlain {
		from, to = plainKey, siKey
	}
	raw, ok := m[from]
	if !ok {
		return
	}
	num, ok := raw.(float64)
	if !ok {
		m[to] = raw
		delete(m, from)
		return
	}
	u := cfg.UnitFor(quantity)
	if toPlain {
		if scale != 0 {
			num *= scale
		}
		num = config.Convert(num, u)
	} else {
		num = config.ToBase(num, u)
		if scale != 0 {
			num /= scale
		}
	}
	m[to] = num
	delete(m, from)
}

func objects(v any) []map[string]any {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(list))
	for _, e := range list {
		if m, ok := e.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// convert walks the document along its known shape only.
func convert(m map[string]any, cfg *config.Config, toPlain bool) {
	entry, ok := m["entry"].(map[string]any)
	if !ok {
		return
	}
	if c, ok := entry["conditions"].(map[string]any); ok {
		conv(c, cfg, toPlain, "temperature_C", "temperature", "temperature", 0)
		conv(c, cfg, toPlain, "airPressure_hpa", "pressure", "pressure", 0)
		conv(c, cfg, toPlain, "wind_mps", "wind", "wind", 0)
	}
	for _, d := range objects(entry["datasets"]) {
		// a summary may name its own units; honour them when reading, so the figures and the label
		// beside them always agree
		sumCfg := cfg
		if raw, ok := d["summary"].(map[string]any); ok {
			if u, ok := raw["units"].(map[string]any); ok {
				own := unitSet{}
				for k, v := range u {
					if sv, ok := v.(string); ok && sv != "" {
						// the summary names its units by field; map them to quantities
						switch k {
						case "average", "sd", "spread":
							own["velocity"] = sv
						case "averageEnergy":
							own["energy"] = sv
						default:
							own[k] = sv
						}
					}
				}
				if len(own) > 0 {
					sumCfg = setFromUnitSet(mergedUnitSet(cfg, own))
				}
			}
		}
		for _, s := range objects(d["shots"]) {
			conv(s, cfg, toPlain, "velocity_mps", "velocity", "velocity", 0)
			conv(s, cfg, toPlain, "deltaAvg_mps", "deltaAvg", "velocity", 0)
			conv(s, cfg, toPlain, "energy_J", "energy", "energy", 0)
		}
		if sum, ok := d["summary"].(map[string]any); ok {
			conv(sum, sumCfg, toPlain, "average_mps", "average", "velocity", 0)
			conv(sum, sumCfg, toPlain, "sd_mps", "sd", "velocity", 0)
			conv(sum, sumCfg, toPlain, "spread_mps", "spread", "velocity", 0)
			conv(sum, sumCfg, toPlain, "averageEnergy_J", "averageEnergy", "energy", 0)
			if toPlain {
				sum["units"] = map[string]string{
					"average":          cfg.UnitFor("velocity").ID,
					"sd":               cfg.UnitFor("velocity").ID,
					"spread":           cfg.UnitFor("velocity").ID,
					"averageEnergy":    cfg.UnitFor("energy").ID,
					"projectileWeight": "gr",
				}
			}
		}
	}
	for _, p := range objects(entry["shotPlaces"]) {
		conv(p, cfg, toPlain, "distance_m", "distance", "distance", 0)
		if r, ok := p["reference"].(map[string]any); ok {
			conv(r, cfg, toPlain, "length_mm", "length", "length", 0)
		}
		for _, t := range objects(p["targets"]) {
			conv(t, cfg, toPlain, "bulletDiameter_mm", "bulletDiameter", "length", 0)
			if l, ok := t["load"].(map[string]any); ok {
				conv(l, cfg, toPlain, "coal_mm", "coal", "length", 0)
				conv(l, cfg, toPlain, "shoulder_mm", "shoulder", "length", 0)
				conv(l, cfg, toPlain, "caseVolume_ml", "caseVolume", "volume", 0)
			}
			for _, im := range objects(t["impacts"]) {
				conv(im, cfg, toPlain, "x_mm", "x", "length", 0)
				conv(im, cfg, toPlain, "y_mm", "y", "length", 0)
				conv(im, cfg, toPlain, "velocity_mps", "velocity", "velocity", 0)
			}
		}
	}
}

// encodeJSON marshals the document in the configured units, with a "units" block that says so.
// mergedUnits is config overlaid by the entry's own choices.
func mergedUnits(cfg *config.Config, own map[string]string) *config.Config {
	if cfg == nil {
		cfg = config.Default()
	}
	out := config.Default()
	out.Units = map[string]string{}
	for k, v := range cfg.Units {
		out.Units[k] = v
	}
	for k, v := range own {
		if v != "" {
			out.Units[k] = v
		}
	}
	return out
}

func encodeJSON(d *model.Document, cfg *config.Config) ([]byte, error) {
	b, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	use := mergedUnits(cfg, d.Units)
	convert(m, use, true)
	m["units"] = unitsOf(use)
	// empty collections are written as [], not null: a reader should never have to test for both
	if e, ok := m["entry"].(map[string]any); ok {
		for _, k := range []string{"datasets", "shotPlaces"} {
			if v, exists := e[k]; !exists || v == nil {
				e[k] = []any{}
			}
		}
	}
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// decodeJSON reads a document written in its own units and returns it in SI. The document's own
// unit block wins: a file written with fps is read as fps even if the settings have since changed.
func decodeJSON(b []byte, cfg *config.Config) (*model.Document, error) {
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("logbook.json: %w", err)
	}
	use := cfg
	if raw, ok := m["units"].(map[string]any); ok {
		u := unitSet{}
		for k, v := range raw {
			if sv, ok := v.(string); ok && sv != "" {
				u[k] = sv
			}
		}
		if len(u) > 0 {
			use = setFromUnitSet(mergedUnitSet(cfg, u))
		}
	}
	convert(m, use, false)
	back, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	var d model.Document
	if err := json.Unmarshal(back, &d); err != nil {
		return nil, fmt.Errorf("logbook.json: %w", err)
	}
	if raw, ok := m["units"].(map[string]any); ok {
		d.Units = map[string]string{}
		for k, v := range raw {
			if sv, ok := v.(string); ok {
				d.Units[k] = sv
			}
		}
	}
	return &d, nil
}
