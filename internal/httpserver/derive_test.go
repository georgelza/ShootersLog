package httpserver

import (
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
