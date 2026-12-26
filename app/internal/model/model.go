////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   model
//   Version               :   0.22.7.1
//   File                  :   model.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   The document: one entry, its pages, their targets, their impacts and the sessions — the on-disk contract of
//   logbook.json.
//
//   Functions/Types:
//       type Clock type
//       type Point struct
//       type Impact struct
//       type Reference struct
//       type Placement struct
//       type Label struct
//       type LoadRef struct
//       func (LoadRef) PowderName()
//       type Rifle struct
//       type RifleShotUsage struct
//       type Gun struct
//       type LoadRifle struct
//       type ShootersLogLoad struct
//       type Target struct
//       type ShotPlace struct
//       type Crop struct
//       type ChronoShot struct
//       type Summary struct
//       type Dataset struct
//       type Location struct
//       type Conditions struct
//       type Entry struct
//       type Document struct
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

// Package model is the document: one entry, its pages, their targets, their impacts and the
// chronograph datasets that made them. The json tags are the on-disk contract (logbook.json).
package model

import (
	"encoding/json"
	"strings"
	"time"
)

const (
	Author    = "George Leonard"
	Email     = "georgelza@gmail.com"
	Version   = "0.22.7.1"
	Copyright = "Copyright 2026, - G Leonard"
)

// Clock is a wall-clock time of day as a chronograph writes it ("07:50:55"), with no date and no zone.
type Clock string

// Point is a position in the stored image's pixels.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Impact is one hole, in its target's frame: millimetres, x right (windage), y up (elevation),
// origin at that target's point of aim. On a steel page the rows are the shots fired and only
// Hit is meaningful: x/y stay zero because there is no paper geometry to measure.
type Impact struct {
	N   int     `json:"n"`    // 1..m within its target: tagging order = firing order
	Xmm float64 `json:"x_mm"` // measured from this target's aim point
	Ymm float64 `json:"y_mm"`
	// Hit is a steel-page result: true = the shot struck the plate, false = miss. Unused on paper.
	Hit bool `json:"hit,omitempty"`
	// DatasetShot: 1-based shot this hole reads; 0 = follow the target's firstShot range; -1 = this
	// hole deliberately reads no shot (unlinked in the shot table, so it has no time or velocity).
	DatasetShot int `json:"datasetShot,omitempty"`
	// Dataset is the chronograph session this hole/shot reads when it differs from (or overrides)
	// the target's default session; empty on an implicit paper hole means the target's dataset.
	Dataset  string   `json:"dataset,omitempty"`
	Velocity *float64 `json:"velocity_mps,omitempty"` // only when typed in
	Time     *Clock   `json:"time,omitempty"`         // only when typed in
	Ignored  bool     `json:"ignored,omitempty"`
	Remark   string   `json:"remark,omitempty"`
}

// Reference is the two points that give the photo its scale, and what they are apart on paper.
type Reference struct {
	From     Point   `json:"from"`
	To       Point   `json:"to"`
	LengthMm float64 `json:"length_mm"`
	Preset   string  `json:"preset,omitempty"`
}

// Placement is a position in fractions of the image, so it survives a crop or a resize.
type Placement struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Scale float64 `json:"scale,omitempty"`
}

// Label is free text placed on the page.
type Label struct {
	Text   string    `json:"text"`
	At     Placement `json:"at"`
	Colour string    `json:"colour,omitempty"`
}

// PowderData is a propellant record snapshotted from a ChamberSim .csrload propellant block or
// from ChamberSim's data/propellants library. The JSON keys are the library's own (pcd = bulk
// density kg/m³, pc = material density, Qex = energy content kJ/kg, ...).
type PowderData struct {
	MName               string   `json:"mname,omitempty"`
	PName               string   `json:"pname,omitempty"`
	BulkDensityKgM3     *float64 `json:"pcd,omitempty"`
	MaterialDensityKgM3 *float64 `json:"pc,omitempty"`
	EnergyKJkg          *float64 `json:"Qex,omitempty"`
	Ba                  *float64 `json:"Ba,omitempty"`
	K                   *float64 `json:"k,omitempty"`
	A0                  *float64 `json:"a0,omitempty"`
	A1                  *float64 `json:"a1,omitempty"`
	Z1                  *float64 `json:"z1,omitempty"`
	Z2                  *float64 `json:"z2,omitempty"`
	Eta                 *float64 `json:"eta,omitempty"`
	Pt                  *float64 `json:"pt,omitempty"`
	Tcc                 *float64 `json:"tcc,omitempty"`
	Tch                 *float64 `json:"tch,omitempty"`
	Qlty                *float64 `json:"Qlty,omitempty"`
	CDate               string   `json:"cdate,omitempty"`
	Origin              string   `json:"origin,omitempty"`
	Descr               string   `json:"descr,omitempty"`
	Source              string   `json:"source,omitempty"` // where this snapshot came from
}

// LoadRef is a pointer to a load that lives somewhere else — or nowhere.
type LoadRef struct {
	Source      string `json:"source"` // chambersim | grt | quickload | manual | other | ""
	Path        string `json:"path,omitempty"`
	Name        string `json:"name,omitempty"`
	Title       string `json:"title,omitempty"`
	BulletMake  string `json:"bulletMake,omitempty"`
	BulletModel string `json:"bulletModel,omitempty"`
	// Propellant is the powder as a load file wrote it ("Vihtavuori N555"); the card edits
	// PowderMake and PowderModel separately, like bullet make/model. An old record that only has
	// Propellant still reads as a powder name.
	Propellant  string      `json:"propellant,omitempty"`
	PowderMake  string      `json:"powderMake,omitempty"`
	PowderModel string      `json:"powderModel,omitempty"`
	Powder      *PowderData `json:"powder,omitempty"` // library / load-file snapshot (bulk density etc.)
	COALMm      *float64    `json:"coal_mm,omitempty"`
	// HeadspaceMm is measured with a headspace comparator, or the same way with an ogive comparator
	// (the "ogive" reading): whichever comparator was on the case, it is one length.
	HeadspaceMm         *float64 `json:"headspace_mm,omitempty"`
	NeckTensionMm       *float64 `json:"neckTension_mm,omitempty"`
	NeckWallThicknessMm *float64 `json:"neckWallThickness_mm,omitempty"`
	BrassMake           string   `json:"brassMake,omitempty"`
	BrassLot            string   `json:"brassLot,omitempty"`
	PrimerMake          string   `json:"primerMake,omitempty"`
	PrimerModel         string   `json:"primerModel,omitempty"`
	PrimerLot           string   `json:"primerLot,omitempty"`
	BulletLot           string   `json:"bulletLot,omitempty"`
	PowderLot           string   `json:"powderLot,omitempty"`
	// BulletLengthMm is the projectile's overall length and G1BC/G7BC are its ballistic
	// coefficients, as a ChamberSim load file carries them (`glen`, `g1bc`, `g7bc`).
	BulletLengthMm *float64 `json:"bulletLength_mm,omitempty"`
	G1BC           *float64 `json:"g1BC,omitempty"`
	G7BC           *float64 `json:"g7BC,omitempty"`
	// The rest of what a ChamberSim load file tells us about the cartridge, bullet and barrel.
	// The card does not show all of it, but it travels with the record.
	CaseLengthMm     *float64 `json:"caseLength_mm,omitempty"`     // caliber/caselen
	BarrelLengthMm   *float64 `json:"barrelLength_mm,omitempty"`   // gun/xe
	TwistLengthMm    *float64 `json:"twistLength_mm,omitempty"`    // gun/twistlen
	SeatingDepthMm   *float64 `json:"seatingDepth_mm,omitempty"`   // projectile/gdepth
	BulletTailMm     *float64 `json:"bulletTail_mm,omitempty"`     // projectile/gtailh
	BulletTailDiaAMm *float64 `json:"bulletTailDiaA_mm,omitempty"` // projectile/gTailDiaA
	BulletTailDiaBMm *float64 `json:"bulletTailDiaB_mm,omitempty"` // projectile/gTailDiaB
	BulletTailType   *float64 `json:"bulletTailType,omitempty"`    // projectile/gTailType
	BulletUBCS       string   `json:"bulletUBCS,omitempty"`        // projectile/gUBCS
	BulletMaterial   string   `json:"bulletMaterial,omitempty"`    // projectile/gmaterial
	// CaseVolumeMl is the case's usable volume (grains of water is the other unit the reloader
	// thinks in); ShoulderMm is the cartridge's shoulder datum, which decides headspace.
	CaseVolumeMl *float64 `json:"caseVolume_ml,omitempty"`
	ShoulderMm   *float64 `json:"shoulder_mm,omitempty"`
	ChargeGr     *float64 `json:"charge_gr,omitempty"`
	MassGr       *float64 `json:"projectileMass_gr,omitempty"`
	Model        string   `json:"model,omitempty"`
	Note         string   `json:"note,omitempty"`
	// PowderFillPct is the estimated powder fill percentage, rounded to two decimals, stored so
	// an exported logbook.json keeps the value the Load card showed. Nil when not computable.
	PowderFillPct *float64 `json:"powderFill_percent,omitempty"`
}

// PowderName is the powder's make and model together, or the Propellant string an older record
// (or a load file) carries when the split fields are still empty.
func (l *LoadRef) PowderName() string {
	if l == nil {
		return ""
	}
	if l.PowderMake != "" || l.PowderModel != "" {
		return strings.TrimSpace(l.PowderMake + " " + l.PowderModel)
	}
	return l.Propellant
}

// LoadRifle is the rifle snapshot carried by a .slload file: the shooting-relevant part of the
// linked rifle profile (no photos, serial numbers or licence details). A load can be used on more
// than one rifle; this records what the load was built for while the load fields stay portable.
type LoadRifle struct {
	ID                   string   `json:"id,omitempty"`
	Name                 string   `json:"name,omitempty"`
	Make                 string   `json:"make,omitempty"`
	Model                string   `json:"model,omitempty"`
	Caliber              string   `json:"caliber,omitempty"`
	BulletDiameterMm     *float64 `json:"bulletDiameter_mm,omitempty"`
	ActionMake           string   `json:"actionMake,omitempty"`
	ActionModel          string   `json:"actionModel,omitempty"`
	BarrelMake           string   `json:"barrelMake,omitempty"`
	BarrelLengthMm       *float64 `json:"barrelLength_mm,omitempty"`
	BarrelGrooves        *int     `json:"barrelGrooves,omitempty"`
	BarrelTwistDirection string   `json:"barrelTwistDirection,omitempty"`
	TwistLengthMm        *float64 `json:"twistLength_mm,omitempty"`
	BarrelContour        string   `json:"barrelContour,omitempty"`
	ChassisMake          string   `json:"chassisMake,omitempty"`
	ChassisModel         string   `json:"chassisModel,omitempty"`
	ZeroRangeM           *float64 `json:"zeroRange_m,omitempty"`
	ZeroRangeUnit        string   `json:"zeroRangeUnit,omitempty"`
	Notes                string   `json:"notes,omitempty"`
}

// UnmarshalJSON accepts the earlier twistRate_mm key used in older .slload files as
// twistLength_mm (barrel length and twist belong to the rifle section).
func (r *LoadRifle) UnmarshalJSON(b []byte) error {
	type plain LoadRifle
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	if p.TwistLengthMm == nil {
		var legacy struct {
			TwistRateMm *float64 `json:"twistRate_mm"`
		}
		if json.Unmarshal(b, &legacy) == nil && legacy.TwistRateMm != nil {
			p.TwistLengthMm = legacy.TwistRateMm
		}
	}
	*r = LoadRifle(p)
	return nil
}

// ShootersLogLoad is the .slload document: a reusable load definition saved from a target's Load
// card. Format names the file type, Rifle is the linked rifle snapshot when there was one, and Load
// is the complete LoadRef (bullet, powder, charge, COAL, headspace, brass, primer, lots, ...).
type ShootersLogLoad struct {
	Format           string     `json:"format"`
	Version          int        `json:"version"`
	SavedAt          string     `json:"saved_at,omitempty"`
	Title            string     `json:"title,omitempty"`
	Caliber          string     `json:"caliber,omitempty"`
	BulletDiameterMm *float64   `json:"bulletDiameter_mm,omitempty"`
	Gun              Gun        `json:"gun,omitempty"`
	Rifle            *LoadRifle `json:"rifle,omitempty"`
	Load             LoadRef    `json:"load"`
}

// Rifle is one firearm in the logbook's rifle library (rifles.json, next to config.json and
// index.json). Lengths are kept in millimetres internally; the dialog shows the settings' default
// unit and each quantity can be overridden per rifle in Units. Only the basics (name, calibre,
// bullet diameter, barrel/twist) are copied into an entry when a rifle is picked; the rest stays
// reachable through the entry's gun id.
type Rifle struct {
	ID                   string   `json:"id"`
	Dir                  string   `json:"dir,omitempty"` // folder under rifles/ holding rifle.json and photos/
	Name                 string   `json:"name"`
	Make                 string   `json:"make,omitempty"`
	Model                string   `json:"model,omitempty"`
	Caliber              string   `json:"caliber,omitempty"`
	BulletDiameterMm     *float64 `json:"bulletDiameter_mm,omitempty"`
	ZeroRangeM           *float64 `json:"zeroRange_m,omitempty"`   // distance the rifle is zeroed at, metres
	ZeroRangeUnit        string   `json:"zeroRangeUnit,omitempty"` // "m" or "yd" (how it is entered/shown)
	ActionMake           string   `json:"actionMake,omitempty"`
	ActionModel          string   `json:"actionModel,omitempty"`
	PicatinnyRailMake    string   `json:"picatinnyRailMake,omitempty"`
	PicatinnyAngleMoa    *float64 `json:"picatinnyAngle_moa,omitempty"`
	ActionSerialNumber   string   `json:"actionSerialNumber,omitempty"`
	BarrelMake           string   `json:"barrelMake,omitempty"`
	BarrelLengthMm       *float64 `json:"barrelLength_mm,omitempty"`
	BarrelGrooves        *int     `json:"barrelGrooves,omitempty"`
	BarrelTwistDirection string   `json:"barrelTwistDirection,omitempty"`
	TwistRateMm          *float64 `json:"twistRate_mm,omitempty"`
	BarrelContour        string   `json:"barrelContour,omitempty"`
	ChassisMake          string   `json:"chassisMake,omitempty"`
	ChassisModel         string   `json:"chassisModel,omitempty"`
	BarrelSerialNumber   string   `json:"barrelSerialNumber,omitempty"`
	TriggerMake          string   `json:"triggerMake,omitempty"`
	TriggerModel         string   `json:"triggerModel,omitempty"`
	TriggerWeight        string   `json:"triggerWeight,omitempty"`
	ScopeMake            string   `json:"scopeMake,omitempty"`
	ScopeModel           string   `json:"scopeModel,omitempty"`
	ScopeReticle         string   `json:"scopeReticle,omitempty"`
	ScopeTubeDiamMm      *float64 `json:"scopeTubeDiam_mm,omitempty"`
	ScopeHeightMm        *float64 `json:"scopeHeight_mm,omitempty"`
	ScopeUnits           string   `json:"scopeUnits,omitempty"` // "moa" or "mrad"
	ScopeMountMake       string   `json:"scopeMountMake,omitempty"`
	ScopeMountModel      string   `json:"scopeMountModel,omitempty"`
	ScopeMountHeightMm   *float64 `json:"scopeMountHeight_mm,omitempty"`
	ScopeMountTubeDiamMm *float64 `json:"scopeMountTubeDiam_mm,omitempty"`
	ScopeMountCantMoa    *float64 `json:"scopeMountCant_moa,omitempty"`
	SuppressorMake       string   `json:"suppressorMake,omitempty"`
	SuppressorModel      string   `json:"suppressorModel,omitempty"`
	BrakeMake            string   `json:"brakeMake,omitempty"`
	BrakeModel           string   `json:"brakeModel,omitempty"`
	GunLicenseNumber     string   `json:"gunLicenseNumber,omitempty"`
	GunLicenseIssueDate  string   `json:"gunLicenseIssueDate,omitempty"`
	GunLicenseExpiryDate string   `json:"gunLicenseExpiryDate,omitempty"`
	Photo                string   `json:"photo,omitempty"`
	Photos               []string `json:"photos,omitempty"`
	Notes                string   `json:"notes,omitempty"`
	// Cached shooting history: updated only when the Report tab asks for it (Update adds entries
	// not yet reflected; Count (reset) clears and rescans all). ShotUsage is one row per entry that
	// used this rifle, with the holes recorded on its targets.
	ShotCount          int               `json:"shotCount,omitempty"`
	ShotCountUpdatedAt string            `json:"shotCountUpdatedAt,omitempty"`
	ShotUsage          []RifleShotUsage  `json:"shotUsage,omitempty"`
	CreatedAt          string            `json:"created_at,omitempty"`
	ModifiedAt         string            `json:"modified_at,omitempty"`
	Units              map[string]string `json:"units,omitempty"`
}

// RifleShotUsage is one entry in a rifle's cached shoot history.
type RifleShotUsage struct {
	EntryID  string `json:"entryId,omitempty"`
	Dir      string `json:"dir,omitempty"`
	Date     string `json:"date,omitempty"`
	Location string `json:"location,omitempty"`
	Shots    int    `json:"shots"`
}

// Gun names the firearm a target was shot with.
type Gun struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
}

// Target is one set of impacts around one point of aim, from one firearm, bullet and load.
type Target struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Aim      Point    `json:"aim"`
	Gun      Gun      `json:"gun"`
	Caliber  string   `json:"caliber"`
	BulletMm float64  `json:"bulletDiameter_mm"`
	Load     *LoadRef `json:"load,omitempty"`
	// Visual is a steel plate's optional reference picture, stored in the entry's photos/ folder
	// (photos/<name>) and never used for geometry, overlay or the report.
	Visual      string    `json:"visual,omitempty"`
	Impacts     []Impact  `json:"impacts"`
	Dataset     string    `json:"dataset"`
	First       int       `json:"firstShot"`
	Manual      *Summary  `json:"summaryManual,omitempty"`
	Panel       Placement `json:"panel"`
	PanelChrono Placement `json:"panelChrono,omitempty"`
	// Number is where this target's number is drawn on the picture (a fraction of it), so a sheet of
	// several targets says which one is which. Absent: the number sits beside the point of aim.
	// HideNumber removes the number from the page (the placement is kept so it can be shown again).
	Number     *Placement `json:"number,omitempty"`
	HideNumber bool       `json:"hideNumber,omitempty"`
	// Units are this target's own unit choices, a deviation from the defaults in config.json: one
	// target's calibre may be written in millimetres, another's in inches, on the same page.
	Units map[string]string `json:"units,omitempty"`
	// Overlay overrides the rows one overlay card shows for this target, keyed "group" or "chrono";
	// a missing key uses the config.json default. The value is the list of row ids in display order.
	Overlay map[string][]string `json:"overlay,omitempty"`
	// OverlayShow says whether each overlay card is shown on the page for this target, keyed
	// "group" or "chrono"; a missing key keeps the card shown, so older records keep both cards.
	OverlayShow map[string]bool `json:"overlayShow,omitempty"`
	Style       string          `json:"panelStyle,omitempty"`
	Outputs     []string        `json:"outputs,omitempty"`
	Ignored     bool            `json:"ignored,omitempty"`
	Remark      string          `json:"remark,omitempty"`
}

// PlacePaper is a target page with a paper photograph (the historical kind), and PlaceSteel a
// steel/plate page with no photo or geometry: its target rows are shots with hit/miss results.
const (
	PlacePaper = "paper"
	PlaceSteel = "steel"
)

// IsSteel says whether this is a steel/plate target page rather than a paper target page.
func (p ShotPlace) IsSteel() bool { return p.Kind == PlaceSteel }

// ShotPlace is one target page: paper at one distance, or steel plates at one distance.
type ShotPlace struct {
	ID          string  `json:"id"`
	Label       string  `json:"label"`
	DistanceM   float64 `json:"distance_m"`
	Kind        string  `json:"kind,omitempty"`        // paper or steel
	Photo       string  `json:"photo"`                 // the image we render, relative to the entry
	PhotoSource string  `json:"photoSource,omitempty"` // the original as uploaded (may be HEIC)
	PhotoName   string  `json:"photoOriginalName"`
	// Visual is the older page-level steel visualization, migrated onto the first plate (Target.Visual)
	// and cleared by Store.Ensure; kept only so old logbook.json files can still be read.
	Visual      string    `json:"visual,omitempty"`
	Crop        *Crop     `json:"crop,omitempty"`
	Reference   Reference `json:"reference"`
	PxPerMm     float64   `json:"pxPerMm"`
	RotationDeg float64   `json:"rotation_deg,omitempty"`
	Targets     []Target  `json:"targets"`
	Labels      []Label   `json:"labels,omitempty"`
	Guest       bool      `json:"guest,omitempty"`
	Remark      string    `json:"remark,omitempty"`
}

// Crop is a fraction of the image.
type Crop struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// ChronoShot is one row of a chronograph session, normalised to m/s and J.
type ChronoShot struct {
	N         int      `json:"n"`
	Time      *Clock   `json:"time,omitempty"`
	Velocity  float64  `json:"velocity_mps"`
	DeltaAvg  *float64 `json:"deltaAvg_mps,omitempty"`
	EnergyJ   *float64 `json:"energy_J,omitempty"`
	PowerFact *float64 `json:"powerFactor,omitempty"`
	Bore      string   `json:"bore,omitempty"`
	Note      string   `json:"note,omitempty"`
}

// Summary is the session's own numbers, kept verbatim.
type Summary struct {
	Count      int               `json:"count"`
	AverageMps *float64          `json:"average_mps,omitempty"`
	SdMps      *float64          `json:"sd_mps,omitempty"`
	SpreadMps  *float64          `json:"spread_mps,omitempty"`
	AverageJ   *float64          `json:"averageEnergy_J,omitempty"`
	AveragePF  *float64          `json:"averagePowerFactor,omitempty"`
	WeightGr   *float64          `json:"projectileWeight_gr,omitempty"`
	SDConvent  string            `json:"sdConvention,omitempty"` // population | sample | manual | ""
	Note       string            `json:"note,omitempty"`
	Date       *time.Time        `json:"date,omitempty"`
	Units      map[string]string `json:"units,omitempty"` // the units these figures are in
}

// Dataset is one chronograph string as imported.
type Dataset struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Format string `json:"format"`
	File   string `json:"file"` // the file the shots were read from
	// Files lists every file this session was imported from — a Garmin session saved as CSV, XLSX
	// and FIT is one dataset with three files, not three datasets.
	Files      []string     `json:"files,omitempty"`
	Series     string       `json:"series,omitempty"`
	ImportedAt time.Time    `json:"importedAt"`
	TZOffset   *int         `json:"tzOffsetMin,omitempty"`
	OffsetFrom string       `json:"offsetFrom,omitempty"`
	Summary    Summary      `json:"summary"`
	Shots      []ChronoShot `json:"shots"`
}

// Location is the entry's one place.
type Location struct {
	Name      string   `json:"name"`
	Latitude  *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`
	AltitudeM *float64 `json:"altitude_m,omitempty"`
}

// WeatherSource records the environmental meter and model/version used to fill Conditions, and
// the reading/file it came from. It is written to logbook.json when a Kestrel/Calypso/VORTEX
// reading is applied; the version is the one in effect on the entry/reading date.
type WeatherSource struct {
	Device      string `json:"device,omitempty"`      // kestrel | calypso | vortex
	Model       string `json:"model,omitempty"`       // meter model from Settings history
	Version     string `json:"version,omitempty"`     // firmware/app version from Settings history
	VersionDate string `json:"versionDate,omitempty"` // yyyy-mm-dd change date of that version
	File        string `json:"file,omitempty"`        // kestrel/<file>, calypso/<file> or vortex/<file>
	ReadingTime string `json:"readingTime,omitempty"` // yyyy-mm-ddTHH:MM:SS of the applied reading
}

// Conditions are the day's weather and target geometry, all optional.
type Conditions struct {
	TemperatureC *float64 `json:"temperature_C,omitempty"`
	PressureHpa  *float64 `json:"airPressure_hpa,omitempty"`
	HumidityPct  *float64 `json:"humidity_percent,omitempty"`
	WindMps      *float64 `json:"wind_mps,omitempty"`
	WindDirDeg   *float64 `json:"windDirection_deg,omitempty"`
	// WindReference says what WindDirDeg is measured against: "compass" (from north) or
	// "shooting" (relative to the firing direction, 0 = from straight ahead).
	WindReference  string         `json:"windReference,omitempty"`
	ShootingDirDeg *float64       `json:"shootingDirection_deg,omitempty"`
	InclinationDeg *float64       `json:"inclination_deg,omitempty"` // positive up, negative down
	ElevationDeg   *float64       `json:"elevation_deg,omitempty"`
	WeatherSource  *WeatherSource `json:"weatherSource,omitempty"`
}

// Entry is one shooter's session: one date, one location, one set of conditions.
type Entry struct {
	ID         string      `json:"id"`
	Folder     string      `json:"folder"`
	Date       string      `json:"date"` // yyyy-mm-dd
	Shooter    string      `json:"shooter"`
	Note       string      `json:"note,omitempty"`
	Location   Location    `json:"location"`
	Conditions Conditions  `json:"conditions"`
	Datasets   []Dataset   `json:"datasets"`
	Places     []ShotPlace `json:"shotPlaces"`
}

// Document is the file: format version, the app that wrote it, the entry.
type Document struct {
	Format int    `json:"format"`
	App    string `json:"app"`
	// CreatedAt is when the entry record was made; ModifiedAt is stamped on every save.
	CreatedAt  string `json:"created_at,omitempty"`
	ModifiedAt string `json:"modified_at,omitempty"`
	// Units records what this entry was measured in. config.json is the default at open time;
	// anything here is a deviation that belongs to the record, so reopening the entry shows the
	// units it was written with.
	Units map[string]string `json:"units,omitempty"`
	Entry Entry             `json:"entry"`
}
