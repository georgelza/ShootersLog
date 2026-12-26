////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   config
//   Version               :   0.22.7.1
//   File                  :   config.go
//   Created               :   14 Dec 2026
//   Revised               :   25 Dec 2026 @ 16:30
//
//   config.json: the logbook root, the chosen units, the load folders and the programs to launch.
//
//   Functions/Types:
//       type Unit struct
//       type Quantity struct
//       type Config struct
//       func (Config) Quantities()
//       func (Config) UnitFor()
//       func Default()
//       func Path()
//       func Load()
//       func (Config) Save()
//       func Ensure()
//       func Convert()
//       func ToBase()
//       func SaveText()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

// Package config is the logbook's settings file: where the entries live, which units are shown,
// where loads and the other programs are.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	Author    = "George Leonard"
	Email     = "georgelza@gmail.com"
	Version   = "0.22.7.1"
	Copyright = "Copyright 2026, - G Leonard"
)

// Unit is one choice for a quantity. Display = Base*Factor + Offset, so temperature (°F) and
// pressure (inHg) fit the same arithmetic as length and velocity.
type Unit struct {
	ID       string  `json:"id"`
	Label    string  `json:"label"`
	Factor   float64 `json:"factor"`
	Offset   float64 `json:"offset,omitempty"`
	Decimals int     `json:"decimals"`
}

// Quantity is a group of units and the one chosen.
type Quantity struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Choices []Unit `json:"choices"`
	Chosen  string `json:"chosen"`
}

// Program is an external reloading application: the folder it is installed in and the binary (or
// macOS .app bundle) inside it. Older config.json files held one command-line string; UnmarshalJSON
// accepts that form too and Load migrates it into Home and Binary.
type Program struct {
	Home   string `json:"home"`
	Binary string `json:"binary"`
	legacy string `json:"-"`
}

// UnmarshalJSON accepts both the two-field object and the old single command string.
func (p *Program) UnmarshalJSON(b []byte) error {
	trim := bytes.TrimSpace(b)
	if len(trim) == 0 || bytes.Equal(trim, []byte("null")) {
		*p = Program{}
		return nil
	}
	if trim[0] == '"' {
		var s string
		if err := json.Unmarshal(trim, &s); err != nil {
			return err
		}
		*p = Program{legacy: s}
		return nil
	}
	var obj struct {
		Home   string `json:"home"`
		Binary string `json:"binary"`
	}
	if err := json.Unmarshal(trim, &obj); err != nil {
		return err
	}
	*p = Program{Home: obj.Home, Binary: obj.Binary}
	return nil
}

// DeviceVersion is one model/version of an environmental meter and the date it took effect
// (yyyy-mm-dd). Settings keeps a history so an entry can record the version in effect on its date.
type DeviceVersion struct {
	Date    string `json:"date"`
	Model   string `json:"model"`
	Version string `json:"version"`
}

// Config is config.json.
type Config struct {
	Root    string `json:"root"`
	Shooter string `json:"shooter"`
	// Theme is the window's colours: "dark" (the default) or "light".
	Theme string `json:"theme"`
	// WelcomeSeen records that the first-run Getting Started dialog has been dismissed; it is
	// shown once on a new installation and can be reopened from Help ▸ Getting Started.
	WelcomeSeen bool `json:"welcomeSeen"`

	// Units are chosen by quantity id: length, velocity, energy, angular, atz, temperature,
	// pressure, wind, direction.
	Units map[string]string `json:"units"`

	Loads struct {
		Roots      []string `json:"roots"`
		Extensions []string `json:"extensions"`
		MaxDepth   int      `json:"maxDepth"`
	} `json:"loads"`

	Apps struct {
		ChamberSim Program `json:"chambersim"`
		GRT        Program `json:"grt"`
		GMP        Program `json:"gmp"`
		QuickLoad  Program `json:"quickload"`
	} `json:"apps"`

	// DataSources chooses where the load-data libraries come from. ChamberSim, GRTProjectiles,
	// GRTSQLite and GMPData are optional explicit folders/files; when blank they are found from the
	// program's Home/Binary folder (or GMP's standard user-data folder). Projectiles, Calibers and
	// Propellants choose the active source for each library: "auto" (first readable, ChamberSim, then
	// GRT, then GMP), "chambersim", "grt", "gmp" or "none" (manual fields).
	DataSources struct {
		ChamberSim     string `json:"chambersim"`
		GRTProjectiles string `json:"grtProjectiles"`
		GRTSQLite      string `json:"grtSQLite"`
		GMPData        string `json:"gmpData"`
		Projectiles    string `json:"projectiles"`
		Calibers       string `json:"calibers"`
		Propellants    string `json:"propellants"`
	} `json:"dataSources"`

	// Report is the paper the report prints on: "A4", "A3", "A5", "Letter", "Legal" or "Tabloid",
	// and "portrait" or "landscape".
	Report struct {
		PageSize    string `json:"pageSize"`
		Orientation string `json:"orientation"`
	} `json:"report"`

	// Overlay selects the rows each overlay card shows by default, as row ids in display order.
	// A target may override either card in the entry's logbook.json (target.overlay).
	Overlay struct {
		Group  []string `json:"group"`
		Chrono []string `json:"chrono"`
	} `json:"overlay"`

	ReferenceLengthMm float64 `json:"referenceLength_mm"`
	// ReferenceLengthUnit is how that default is shown in Settings: "mm" or "in". The value itself
	// is always stored in millimetres, so the scale never depends on the display choice.
	ReferenceLengthUnit  string  `json:"referenceLengthUnit"`
	ZoomStep             float64 `json:"zoomStep"`  // one wheel notch multiplies the view by this
	WheelZoom            bool    `json:"wheelZoom"` // the page's wheel-zoom tick box starts ticked
	StatisticsConvention string  `json:"statisticsConvention"`
	GroupBasis           string  `json:"groupBasis"`
	// DateFormat is how dates are shown: "dd/mm/yyyy" or "mm/dd/yyyy". TimeFormat is "24h" or "12h".
	DateFormat string `json:"dateFormat"`
	TimeFormat string `json:"timeFormat"`
	// EntrySort is the order of the Entry list: "date_desc" (newest first, the default),
	// "date_asc", or location_asc/location_desc followed by _date_desc/_date_asc.
	EntrySort string `json:"entrySort"`
	// Hints enables the guided hints in the New Entry dialog and after key steps (default true).
	Hints bool `json:"hints"`
	// Browser is the browser application used to open web links (the Entry map link, About
	// links): an application name or path such as "Safari", "Google Chrome",
	// "/Applications/Google Chrome.app", "chrome" or "firefox". Blank uses the platform default.
	Browser string `json:"browser"`
	// WeatherDevices records the model/version history of the environmental meters (Kestrel,
	// Calypso Mini All-in-One, VORTEX ACE), each change dated yyyy-mm-dd, so an applied weather
	// reading can store the version in effect on the entry date in logbook.json.
	WeatherDevices struct {
		Kestrel []DeviceVersion `json:"kestrel"`
		Calypso []DeviceVersion `json:"calypso"`
		Vortex  []DeviceVersion `json:"vortex"`
	} `json:"weatherDevices"`
	// LogLevel is the minimum level written to logs/logbook_<datetime>.log: "error", "info",
	// "debug" or "trace". Changing it in Settings applies immediately.
	LogLevel string `json:"logLevel"`
	Listen   string `json:"listen"`
}

// catalytic: the unit tables, in the order the right-hand cards show their unit pickers
// (Conditions -> Target Page -> Load -> Group/Chronograph), so Settings ▸ Units follows the nav bar.
var quantities = []Quantity{
	{ID: "altitude", Label: "Altitude — above sea level", Chosen: "m", Choices: []Unit{
		{"m", "metres", 1, 0, 2}, {"ft", "feet", 3.2808399, 0, 2}}},
	{ID: "temperature", Label: "Temperature", Chosen: "C", Choices: []Unit{
		{"C", "degrees Celsius", 1, 0, 1}, {"F", "degrees Fahrenheit", 1.8, 32, 1}}},
	{ID: "pressure", Label: "Air pressure", Chosen: "hPa", Choices: []Unit{
		{"hPa", "hectopascals", 1, 0, 1}, {"inHg", "inches of mercury", 0.02952998, 0, 2},
		{"psi", "pounds per square inch", 0.01450377, 0, 1}, {"bar", "bar", 0.001, 0, 3}}},
	{ID: "wind", Label: "Wind speed", Chosen: "m/s", Choices: []Unit{
		{"m/s", "metres per second", 1, 0, 1}, {"fps", "feet per second", 1 / 0.3048, 0, 1},
		{"km/h", "kilometres per hour", 3.6, 0, 1}, {"mph", "miles per hour", 2.236936, 0, 1},
		{"kn", "knots", 1.943844, 0, 1}}},
	{ID: "direction", Label: "Wind / shooting direction / inclination", Chosen: "deg", Choices: []Unit{
		{"deg", "degrees from the firing point", 1, 0, 0},
		{"compass", "compass point", 1, 0, 0}}},
	{ID: "distance", Label: "Distance", Chosen: "m", Choices: []Unit{
		{"m", "metres", 1, 0, 1}, {"yd", "yards", 1.0936133, 0, 0}, {"ft", "feet", 3.2808399, 0, 0}}},
	{ID: "length", Label: "Length — reference, bullet length, case headspace, neck tension, brass case length", Chosen: "mm", Choices: []Unit{
		{"mm", "millimetres", 1, 0, 2}, {"cm", "centimetres", 0.1, 0, 3},
		{"in", "inches", 1.0 / 25.4, 0, 3}, {"m", "metres", 0.001, 0, 4}}},
	{ID: "diameter", Label: "Bullet diameter", Chosen: "mm", Choices: []Unit{
		{"mm", "millimetres", 1, 0, 2}, {"in", "inches", 1.0 / 25.4, 0, 4}}},
	{ID: "mass", Label: "Bullet mass", Chosen: "gr", Choices: []Unit{
		{"gr", "grains", 1, 0, 1}, {"g", "grams", 1.0 / 15.4323584, 0, 3}}},
	{ID: "charge", Label: "Powder charge", Chosen: "gr", Choices: []Unit{
		{"gr", "grains", 1, 0, 2}, {"g", "grams", 1.0 / 15.4323584, 0, 4}}},
	{ID: "coal", Label: "Cartridge length (COAL)", Chosen: "mm", Choices: []Unit{
		{"mm", "millimetres", 1, 0, 2}, {"in", "inches", 1.0 / 25.4, 0, 4}}},
	{ID: "headspace", Label: "Headspace — ogive, neck wall thickness", Chosen: "mm", Choices: []Unit{
		{"mm", "millimetres", 1, 0, 3}, {"in", "inches", 1.0 / 25.4, 0, 4}}},
	{ID: "volume", Label: "Brass case volume", Chosen: "ml", Choices: []Unit{
		{"ml", "millilitres", 1, 0, 6}, {"cm³", "cubic centimetres", 1, 0, 6},
		{"gr", "grains of water", 15.4323584, 0, 6}}},
	{ID: "fillVolume", Label: "Powder fill", Chosen: "ml", Choices: []Unit{
		{"ml", "millilitres", 1, 0, 2}, {"gr", "grains of water", 15.4323584, 0, 4}}},
	{ID: "angular", Label: "Group and offsets in", Chosen: "moa", Choices: []Unit{
		{"moa", "minutes of angle", 1, 0, 3}, {"mil", "milliradians", 1, 0, 3}}},
	{ID: "atz", Label: "Adjustment to zero in", Chosen: "moa", Choices: []Unit{
		{"moa", "minutes of angle", 1, 0, 2}, {"mil", "milliradians", 1, 0, 2},
		{"in", "inches", 1, 0, 2}, {"cm", "centimetres", 1, 0, 2}}},
	{ID: "velocity", Label: "Velocity", Chosen: "m/s", Choices: []Unit{
		{"m/s", "metres per second", 1, 0, 1}, {"fps", "feet per second", 1 / 0.3048, 0, 1},
		{"km/h", "kilometres per hour", 3.6, 0, 1}, {"mph", "miles per hour", 2.236936, 0, 1}}},
	{ID: "energy", Label: "Energy", Chosen: "J", Choices: []Unit{
		{"J", "joules", 1, 0, 0}, {"ft·lb", "foot-pounds", 0.737562149, 0, 0}}},
}

// Quantities returns the tables with the configured choice applied.
func (c *Config) Quantities() []Quantity {
	out := make([]Quantity, len(quantities))
	for i, q := range quantities {
		out[i] = q
		out[i].Choices = append([]Unit(nil), q.Choices...)
		if id, ok := c.Units[q.ID]; ok && id != "" {
			out[i].Chosen = id
		}
	}
	return out
}

// UnitFor returns the chosen unit for a quantity, and the unit itself.
func (c *Config) UnitFor(quantity string) Unit {
	for _, q := range quantities {
		if q.ID != quantity {
			continue
		}
		id := q.Chosen
		if v, ok := c.Units[quantity]; ok && v != "" {
			id = v
		}
		for _, u := range q.Choices {
			if u.ID == id {
				return u
			}
		}
		return q.Choices[0]
	}
	return Unit{ID: "", Factor: 1}
}

// Default is the file written on first run.
var (
	defaultOverlayGroup  = []string{"es", "wh", "mr", "poi", "cep"}
	defaultOverlayChrono = []string{"shots", "average", "sd", "sdPop", "spread"}
)

func Default() *Config {
	c := &Config{
		Root:                 ".",
		Shooter:              "",
		Theme:                "dark",
		Units:                map[string]string{},
		ReferenceLengthMm:    20,
		ReferenceLengthUnit:  "mm",
		ZoomStep:             1.15,
		StatisticsConvention: "sample",
		GroupBasis:           "centre",
		DateFormat:           "dd/mm/yyyy",
		TimeFormat:           "24h",
		EntrySort:            "date_desc",
		Hints:                true,
		LogLevel:             "info",
		Listen:               "127.0.0.1:0",
	}
	for _, q := range quantities {
		c.Units[q.ID] = q.Chosen
	}
	c.Report.PageSize = "A4"
	c.Report.Orientation = "portrait"
	c.Overlay.Group = append([]string(nil), defaultOverlayGroup...)
	c.Overlay.Chrono = append([]string(nil), defaultOverlayChrono...)
	c.Loads.Extensions = []string{".csrload", ".grtload", ".dat", ".slload"}
	c.Loads.MaxDepth = 4
	c.DataSources.Projectiles = "auto"
	c.DataSources.Calibers = "auto"
	c.DataSources.Propellants = "auto"
	c.normalizeWeatherDevices()
	return c
}

// Path is the settings file inside a root.
func Path(root string) string { return filepath.Join(root, "config.json") }

// Load reads the file, filling anything absent from the defaults.
func Load(root string) (*Config, error) {
	c := Default()
	b, err := os.ReadFile(Path(root))
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	// A damaged file must not stop the program: fall back to the defaults, keep the file.
	if err := json.Unmarshal(b, c); err != nil {
		return Default(), nil
	}
	if c.Units == nil {
		c.Units = map[string]string{}
	}
	if c.Overlay.Group == nil {
		c.Overlay.Group = append([]string(nil), defaultOverlayGroup...)
	}
	if c.Overlay.Chrono == nil {
		c.Overlay.Chrono = append([]string(nil), defaultOverlayChrono...)
	}
	for _, q := range quantities {
		if _, ok := c.Units[q.ID]; !ok {
			c.Units[q.ID] = q.Chosen
		}
	}
	if c.Theme != "light" && c.Theme != "dark" {
		c.Theme = "dark"
	}
	switch c.Report.PageSize {
	case "A4", "A3", "A5", "Letter", "Legal", "Tabloid":
	default:
		c.Report.PageSize = "A4"
	}
	if c.Report.Orientation != "landscape" {
		c.Report.Orientation = "portrait"
	}
	if c.ReferenceLengthUnit != "in" {
		c.ReferenceLengthUnit = "mm"
	}
	if c.ReferenceLengthMm <= 0 {
		c.ReferenceLengthMm = 20
	}
	if c.ZoomStep < 1.01 || c.ZoomStep > 3 {
		c.ZoomStep = 1.15 // a wheel notch that doubles the view is not a zoom, it is a jump
	}
	if c.DateFormat != "mm/dd/yyyy" {
		c.DateFormat = "dd/mm/yyyy"
	}
	if c.TimeFormat != "12h" {
		c.TimeFormat = "24h"
	}
	c.Browser = strings.TrimSpace(c.Browser)
	c.normalizeWeatherDevices()
	c.normalizeEntrySort()
	c.normalizeWeatherDevices()
	c.normalizeEntrySort()
	c.normalizeLogLevel()
	c.ensureLoadExtensions()
	c.migrateApps(root)
	c.normalizeDataSources()
	return c, nil
}

// ensureLoadExtensions keeps QuickLOAD's .dat and ShootersLog's own .slload files visible to the
// Load picker even in an older config.json whose loads.extensions predates them.
func (c *Config) ensureLoadExtensions() {
	if len(c.Loads.Extensions) == 0 {
		return
	}
	for _, want := range []string{".dat", ".slload"} {
		found := false
		for _, e := range c.Loads.Extensions {
			if strings.EqualFold(strings.TrimSpace(e), want) {
				found = true
				break
			}
		}
		if !found {
			c.Loads.Extensions = append(c.Loads.Extensions, want)
		}
	}
}

// normalizeWeatherDevices trims the device model/version history and sorts each list by its
// change date (oldest first), dropping empty rows.
func (c *Config) normalizeWeatherDevices() {
	norm := func(in []DeviceVersion) []DeviceVersion {
		out := make([]DeviceVersion, 0, len(in))
		for _, v := range in {
			v.Date = strings.TrimSpace(v.Date)
			v.Model = strings.TrimSpace(v.Model)
			v.Version = strings.TrimSpace(v.Version)
			if v.Date == "" && v.Model == "" && v.Version == "" {
				continue
			}
			out = append(out, v)
		}
		sort.SliceStable(out, func(i, j int) bool {
			if out[i].Date != out[j].Date {
				return out[i].Date < out[j].Date
			}
			if out[i].Model != out[j].Model {
				return out[i].Model < out[j].Model
			}
			return out[i].Version < out[j].Version
		})
		return out
	}
	c.WeatherDevices.Kestrel = norm(c.WeatherDevices.Kestrel)
	c.WeatherDevices.Calypso = norm(c.WeatherDevices.Calypso)
	c.WeatherDevices.Vortex = norm(c.WeatherDevices.Vortex)
}

// normalizeEntrySort keeps the Entry-list ordering to one of the supported choices.
func (c *Config) normalizeEntrySort() {
	switch c.EntrySort {
	case "date_desc", "date_asc",
		"location_asc_date_desc", "location_asc_date_asc",
		"location_desc_date_desc", "location_desc_date_asc":
	default:
		c.EntrySort = "date_desc"
	}
}

func (c *Config) normalizeLogLevel() {
	switch c.LogLevel {
	case "error", "info", "debug", "trace":
	default:
		c.LogLevel = "info"
	}
}

// normalizeDataSources keeps the active-source choices valid and trims the explicit paths.
func (c *Config) normalizeDataSources() {
	c.DataSources.ChamberSim = strings.TrimSpace(c.DataSources.ChamberSim)
	c.DataSources.GRTProjectiles = strings.TrimSpace(c.DataSources.GRTProjectiles)
	c.DataSources.GRTSQLite = strings.TrimSpace(c.DataSources.GRTSQLite)
	c.DataSources.GMPData = strings.TrimSpace(c.DataSources.GMPData)
	norm := func(s string) string {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "chambersim":
			return "chambersim"
		case "grt":
			return "grt"
		case "gmp":
			return "gmp"
		case "none", "manual":
			return "none"
		default:
			return "auto"
		}
	}
	c.DataSources.Projectiles = norm(c.DataSources.Projectiles)
	c.DataSources.Calibers = norm(c.DataSources.Calibers)
	c.DataSources.Propellants = norm(c.DataSources.Propellants)
}

// migrateApps converts the old one-string program values into home folder + binary name.
func (c *Config) migrateApps(root string) {
	migrateProgram(&c.Apps.ChamberSim, root)
	migrateProgram(&c.Apps.GRT, root)
	migrateProgram(&c.Apps.GMP, root)
	migrateProgram(&c.Apps.QuickLoad, root)
}

// splitLegacyCommand splits a command line on spaces, honouring quotes.
func splitLegacyCommand(s string) []string {
	var out []string
	var cur strings.Builder
	quote := rune(0)
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
		case r == ' ' || r == '\t':
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// legacyProgramTarget picks the program path out of an old command line such as
// "open ../build/debug/App.app" or "C:\Tools\App.exe {load}".
func legacyProgramTarget(s string) string {
	tokens := splitLegacyCommand(strings.TrimSpace(s))
	if len(tokens) == 0 {
		return ""
	}
	first := strings.ToLower(filepath.Base(tokens[0]))
	start := 0
	switch first {
	case "open", "start", "xdg-open", "explorer":
		start = 1
	case "rundll32":
		start = 1
	}
	var fallback string
	for i := start; i < len(tokens); i++ {
		t := tokens[i]
		if t == "" || strings.HasPrefix(t, "-") || strings.EqualFold(t, "--args") {
			continue
		}
		if strings.Contains(t, "{load}") {
			continue
		}
		low := strings.ToLower(t)
		if strings.HasSuffix(low, ".app") || strings.HasSuffix(low, ".exe") ||
			strings.HasSuffix(low, ".appimage") || strings.HasSuffix(low, ".bat") ||
			strings.HasSuffix(low, ".cmd") {
			return t
		}
		if fallback == "" {
			fallback = t
		}
		// `open -a App` names the app right after -a; take it even without .app.
		if first == "open" && i > 0 && tokens[i-1] == "-a" {
			return t
		}
	}
	return fallback
}

// expandLegacyPath resolves ~ and a path relative to the logbook root for migration stat checks.
func expandLegacyPath(p, root string) string {
	if strings.HasPrefix(p, "~") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(p, "~"), string(os.PathSeparator)))
		}
	}
	if filepath.IsAbs(p) {
		return p
	}
	if root == "" {
		return p
	}
	return filepath.Join(root, p)
}

// migrateProgram turns Program.legacy into Home and Binary. The old value could be a full command
// (`open ../build/debug/ChamberSimReloaded.app`), a program path, or a folder such as `../grt_win`.
func migrateProgram(p *Program, root string) {
	if p.legacy == "" {
		return
	}
	raw := strings.TrimSpace(p.legacy)
	p.legacy = ""
	if raw == "" {
		return
	}
	target := legacyProgramTarget(raw)
	if target == "" {
		return
	}
	abs := expandLegacyPath(target, root)
	if info, err := os.Stat(abs); err == nil {
		if info.IsDir() {
			// a macOS .app is a directory bundle, not a folder holding the program
			if strings.HasSuffix(strings.ToLower(target), ".app") {
				dir := filepath.Dir(target)
				if dir == "." {
					dir = ""
				}
				p.Home = dir
				p.Binary = filepath.Base(target)
				return
			}
			p.Home = target
			return
		}
		dir := filepath.Dir(target)
		if dir == "." {
			dir = ""
		}
		p.Home = dir
		p.Binary = filepath.Base(target)
		return
	}
	// Not present right now: use the shape of the string to guess.
	low := strings.ToLower(target)
	hasSep := strings.ContainsAny(target, `/\`)
	if hasSep && (strings.HasSuffix(low, ".app") || strings.HasSuffix(low, ".exe") || strings.HasSuffix(low, ".appimage")) {
		dir := filepath.Dir(target)
		if dir == "." {
			dir = ""
		}
		p.Home = dir
		p.Binary = filepath.Base(target)
		return
	}
	if hasSep && filepath.Ext(target) == "" {
		// a folder such as ../grt_win, or a binary without an extension; a folder is the likely
		// legacy value for GRT and ChamberSim, and Binary can be filled in beside it later.
		p.Home = target
		return
	}
	if hasSep {
		dir := filepath.Dir(target)
		if dir == "." {
			dir = ""
		}
		p.Home = dir
		p.Binary = filepath.Base(target)
		return
	}
	p.Binary = target
}

// Save writes the file atomically, creating it on first run.
func (c *Config) Save(root string) error {
	// A legacy program value that arrived through the API (not Load) has nowhere to be written in
	// the two-field form; migrate it first so a save never silently drops it.
	c.normalizeEntrySort()
	c.normalizeLogLevel()
	c.ensureLoadExtensions()
	migrateProgram(&c.Apps.ChamberSim, root)
	migrateProgram(&c.Apps.GRT, root)
	migrateProgram(&c.Apps.GMP, root)
	migrateProgram(&c.Apps.QuickLoad, root)
	c.normalizeDataSources()
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := Path(root) + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, Path(root))
}

// Ensure writes a default config.json when there is none, and returns the loaded one.
func Ensure(root string) (*Config, error) {
	c, err := Load(root)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(Path(root)); errors.Is(err, os.ErrNotExist) {
		if err := c.Save(root); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// Convert turns a base (SI) value into the chosen unit.
func Convert(base float64, u Unit) float64 { return base*u.Factor + u.Offset }

// ToBase turns a value in the chosen unit back into SI.
func ToBase(v float64, u Unit) float64 {
	if u.Factor == 0 {
		return v
	}
	return (v - u.Offset) / u.Factor
}

// SaveText writes config.json from the text of an editor: an object of this shape, or nothing at all.
// A bad save must never replace settings that work.
func SaveText(root string, text []byte) error {
	trimmed := bytes.TrimSpace(text)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return errors.New("config.json must be a JSON object: { ... }")
	}
	var probe Config
	if err := json.Unmarshal(trimmed, &probe); err != nil {
		return fmt.Errorf("config.json: %w", err)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	if trimmed[len(trimmed)-1] != '\n' {
		text = append(trimmed, '\n')
	}
	tmp := Path(root) + ".tmp"
	if err := os.WriteFile(tmp, text, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, Path(root))
}
