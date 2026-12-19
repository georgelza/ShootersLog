////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.21.0
//   File                  :   derive_test.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   What each hole reads from its session: slices, explicit links, and holes unlinked on purpose.
//
//   Functions/Types:
//       func TestTargetsReadTheirOwnSliceOfOneSession()
//       func TestUnlinkedHoleReadsNoShot()
//       func TestImpactShotNamesTheFileAndShot()
//       func TestEnergyAndPower()
//       func TestDeriveSpinSupersonicAndFlightTime()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"math"
	"testing"

	"logbook/internal/model"
)

// One chronograph session can hold several strings of shots: the five holes of target 1 on a page
// are the first five records, the five of target 2 the next five. Each target names its first shot,
// and the holes follow from there.
func TestTargetsReadTheirOwnSliceOfOneSession(t *testing.T) {
	shots := make([]model.ChronoShot, 0, 10)
	for i := 0; i < 10; i++ {
		shots = append(shots, model.ChronoShot{N: i + 1, Velocity: float64(800 + i)})
	}
	target := func(id string, first int) model.Target {
		impacts := make([]model.Impact, 0, 5)
		for n := 1; n <= 5; n++ {
			impacts = append(impacts, model.Impact{N: n})
		}
		return model.Target{ID: id, Label: id, Dataset: "ds", First: first, Impacts: impacts}
	}
	doc := &model.Document{}
	doc.Entry.Datasets = []model.Dataset{{ID: "ds", Shots: shots}}
	doc.Entry.Places = []model.ShotPlace{{
		ID:      "P-1",
		Targets: []model.Target{target("T-1", 1), target("T-2", 6)},
	}}

	got := derive(doc)["P-1"]
	for _, c := range []struct {
		target int
		hole   int
		shot   int
		speed  float64
	}{
		{0, 1, 1, 800}, {0, 5, 5, 804}, // target 1: records 1–5
		{1, 1, 6, 805}, {1, 5, 10, 809}, // target 2: records 6–10
	} {
		view, ok := got[doc.Entry.Places[0].Targets[c.target].ID]
		if !ok {
			t.Fatalf("no view for target %d", c.target)
		}
		sv := view.Speeds[c.hole-1]
		if sv.Shot != c.shot {
			t.Errorf("target %d hole %d reads shot %d, want %d", c.target, c.hole, sv.Shot, c.shot)
		}
		if sv.Velocity == nil || *sv.Velocity != c.speed {
			t.Errorf("target %d hole %d speed = %v, want %v", c.target, c.hole, sv.Velocity, c.speed)
		}
	}
}

// A hole can be unlinked from the session on purpose: it then has no shot, no time and no speed, and
// must not fall back to the target's firstShot range.
func TestUnlinkedHoleReadsNoShot(t *testing.T) {
	shots := []model.ChronoShot{{N: 1, Velocity: 800}, {N: 2, Velocity: 801}, {N: 3, Velocity: 802}}
	doc := &model.Document{}
	doc.Entry.Datasets = []model.Dataset{{ID: "ds", Shots: shots}}
	doc.Entry.Places = []model.ShotPlace{{
		ID: "P-1",
		Targets: []model.Target{{
			ID: "T-1", Dataset: "ds", First: 1,
			Impacts: []model.Impact{{N: 1}, {N: 2, DatasetShot: -1}, {N: 3, DatasetShot: 3}},
		}},
	}}

	view := derive(doc)["P-1"]["T-1"]
	if view.Speeds[0].Shot != 1 {
		t.Errorf("hole 1 should follow the range: %+v", view.Speeds[0])
	}
	if view.Speeds[1].Shot != 0 || view.Speeds[1].Velocity != nil || view.Speeds[1].Time != nil {
		t.Errorf("hole 2 was unlinked and must read nothing: %+v", view.Speeds[1])
	}
	if view.Speeds[2].Shot != 3 {
		t.Errorf("hole 3 was linked to shot 3: %+v", view.Speeds[2])
	}
	if view.Session.Count != 2 {
		t.Errorf("an unlinked hole must not count in the session: %d", view.Session.Count)
	}
}

// The measurement list names the chronograph file each target reads and, for every hole, the shot
// in that file it is associated with: its own datasetShot, the target's firstShot range, or nothing
// when the hole is unlinked.
func TestImpactShotNamesTheFileAndShot(t *testing.T) {
	doc := &model.Document{}
	doc.Entry.Datasets = []model.Dataset{{
		ID:   "ds",
		File: "chrono/Rifle_session_2026-12-12.xlsx",
		Shots: []model.ChronoShot{
			{N: 1, Velocity: 800}, {N: 2, Velocity: 801}, {N: 3, Velocity: 802},
		},
	}}
	tgt := model.Target{ID: "T-1", Dataset: "ds", First: 2}

	ds, sh, n := impactShot(doc, tgt, model.Impact{N: 1})
	if ds == nil || ds.File != "chrono/Rifle_session_2026-12-12.xlsx" {
		t.Fatalf("hole 1 should know its chronograph file: %+v", ds)
	}
	if sh == nil || n != 2 || sh.Velocity != 801 {
		t.Errorf("hole 1 follows firstShot: shot %d %+v", n, sh)
	}
	if _, sh, n = impactShot(doc, tgt, model.Impact{N: 3, DatasetShot: 3}); n != 3 || sh == nil {
		t.Errorf("an explicit datasetShot wins: shot %d %+v", n, sh)
	}
	if _, sh, n = impactShot(doc, tgt, model.Impact{N: 2, DatasetShot: -1}); sh != nil || n != 0 {
		t.Errorf("an unlinked hole reads no shot: shot %d %+v", n, sh)
	}
	if ds, _, _ = impactShot(doc, model.Target{ID: "T-9"}, model.Impact{N: 1}); ds != nil {
		t.Errorf("a target without a session has no file")
	}
}

// A hole/shot can name its own chronograph session; a target can mix records from several files
// (e.g. a paper target with one hole linked to another session), and the same shot number in two
// different files is independent.
func TestImpactReadsItsOwnDataset(t *testing.T) {
	doc := &model.Document{}
	doc.Entry.Datasets = []model.Dataset{
		{ID: "A", File: "chrono/a.xlsx", Shots: []model.ChronoShot{{N: 1, Velocity: 800}, {N: 2, Velocity: 810}}},
		{ID: "B", File: "chrono/b.xlsx", Shots: []model.ChronoShot{{N: 1, Velocity: 900}, {N: 2, Velocity: 910}}},
	}
	tgt := model.Target{
		ID: "T-1", Dataset: "A", First: 1,
		Impacts: []model.Impact{
			{N: 1, Dataset: "A", DatasetShot: 1},
			{N: 2, Dataset: "B", DatasetShot: 1},
		},
	}
	doc.Entry.Places = []model.ShotPlace{{
		ID: "P-1", Targets: []model.Target{tgt},
	}}
	sv := derive(doc)["P-1"]["T-1"].Speeds
	if sv[0].Shot != 1 || sv[0].Velocity == nil || *sv[0].Velocity != 800 {
		t.Errorf("hole 1 should read shot 1 of A: %+v", sv[0])
	}
	if sv[1].Shot != 1 || sv[1].Velocity == nil || *sv[1].Velocity != 900 {
		t.Errorf("hole 2 should read shot 1 of B: %+v", sv[1])
	}
	ds, sh, n := impactShot(doc, tgt, tgt.Impacts[1])
	if ds == nil || ds.ID != "B" || sh == nil || n != 1 || sh.Velocity != 900 {
		t.Errorf("impactShot should follow the hole's own dataset: %+v %+v %d", ds, sh, n)
	}
	g, sess := stats(doc, doc.Entry.Places[0], tgt)
	if g.Count != 2 || sess.Count != 2 || sess.Average == nil || *sess.Average != 850 {
		t.Errorf("stats should average both files' shots: group=%+v session=%+v", g, sess)
	}
}

// Energy and power factor come from the chronograph file when it carries them, and otherwise from
// the velocity and the target's bullet mass: E = ½mv² and PF = grains × fps / 1000.
func TestEnergyAndPower(t *testing.T) {
	v := 800.0
	massGr := 150.0
	e, pf := energyAndPower(nil, &v, massGr)
	if e == nil || math.Abs(*e-0.5*massGr*6.479891e-5*v*v) > 1e-6 {
		t.Errorf("energy = %v", e)
	}
	if pf == nil || math.Abs(*pf-massGr*(v/0.3048)/1000) > 1e-6 {
		t.Errorf("power factor = %v", pf)
	}

	// the file's own figures win
	fe, fp := 3000.0, 380.0
	e, pf = energyAndPower(&model.ChronoShot{EnergyJ: &fe, PowerFact: &fp}, &v, massGr)
	if e == nil || *e != fe || pf == nil || *pf != fp {
		t.Errorf("file figures should win: %v %v", e, pf)
	}

	// no mass and no file figures: nothing to show
	if e, pf = energyAndPower(nil, &v, 0); e != nil || pf != nil {
		t.Errorf("no mass should give nil: %v %v", e, pf)
	}
}

// A target with a load's twist, BC and the page's distance derives muzzle spin, the supersonic
// boundary and flight time; the fallback without a BC still gives constant-speed flight time.
func TestDeriveSpinSupersonicAndFlightTime(t *testing.T) {
	v := 807.5
	doc := &model.Document{}
	doc.Entry.Places = []model.ShotPlace{{
		ID: "P-1", DistanceM: 100,
		Targets: []model.Target{
			{
				ID:      "T-1",
				Load:    &model.LoadRef{G7BC: fptr(0.442), TwistLengthMm: fptr(203.2)},
				Impacts: []model.Impact{{N: 1, Velocity: &v}},
			},
			{
				ID: "T-2", Load: &model.LoadRef{TwistLengthMm: fptr(203.2)},
				Impacts: []model.Impact{{N: 1, Velocity: &v}},
			},
		},
	}}
	got := derive(doc)["P-1"]
	sv := got["T-1"].Speeds[0]
	if sv.SpinRpm == nil || math.Abs(*sv.SpinRpm-807.5*60/(203.2/1000)) > 1e-6 {
		t.Errorf("spin rpm = %v", sv.SpinRpm)
	}
	if sv.SupersonicDistanceM == nil || *sv.SupersonicDistanceM <= 0 || sv.SupersonicTimeS == nil || *sv.SupersonicTimeS <= 0 {
		t.Errorf("supersonic fields = %v / %v", sv.SupersonicDistanceM, sv.SupersonicTimeS)
	}
	if sv.TimeToTargetS == nil || *sv.TimeToTargetS <= 100/807.5 {
		t.Errorf("time to target = %v", sv.TimeToTargetS)
	}
	fallback := got["T-2"].Speeds[0]
	if fallback.SupersonicDistanceM != nil {
		t.Errorf("no BC must not give a supersonic distance: %v", fallback.SupersonicDistanceM)
	}
	if fallback.TimeToTargetS == nil || math.Abs(*fallback.TimeToTargetS-100/807.5) > 1e-9 {
		t.Errorf("constant-speed time to target = %v", fallback.TimeToTargetS)
	}
}
