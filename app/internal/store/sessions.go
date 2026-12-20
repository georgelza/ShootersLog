////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   store
//   Version               :   0.21.0
//   File                  :   sessions.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   One chronograph session however many files it arrived in: folding, the file list, and repointing a page's
//   target.
//
//   Functions/Types:
//       func SessionKey()
//       func FoldSessions()
//       func richer()
//       func columns()
//       func addFile()
//       func RepointTargets()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package store

import (
	"fmt"

	"logbook/internal/model"
)

// SessionKey identifies the string of shots in a dataset, whatever file it was read from. The same
// Garmin session arrives as a CSV, an XLSX and a FIT file; those are three encodings of one session,
// so they share a key. Times are not part of it: a FIT carries UTC, the CSV local time, and the two
// differ by the zone.
func SessionKey(d model.Dataset) string {
	if len(d.Shots) == 0 {
		return ""
	}
	sum := 0.0
	for _, s := range d.Shots {
		sum += s.Velocity
	}
	first := d.Shots[0].Velocity
	last := d.Shots[len(d.Shots)-1].Velocity
	return fmt.Sprintf("%d|%.1f|%.1f|%.1f", len(d.Shots), first, last, sum/float64(len(d.Shots)))
}

// FoldSessions merges datasets that are the same session, keeping the one that carries the most
// readings and folding the other files into its Files list. It returns the datasets and the ids
// that disappeared, so every target can be pointed at the survivor.
func FoldSessions(datasets []model.Dataset) ([]model.Dataset, map[string]string) {
	out := make([]model.Dataset, 0, len(datasets))
	index := map[string]int{} // session key -> position in out
	renamed := map[string]string{}

	for _, d := range datasets {
		if len(d.Files) == 0 && d.File != "" {
			d.Files = []string{d.File}
		}
		key := SessionKey(d)
		if key == "" {
			out = append(out, d)
			continue
		}
		if i, ok := index[key]; ok {
			keep := out[i]
			files := keep.Files
			for _, f := range d.Files {
				files = addFile(files, f)
			}
			if richer(d, keep) {
				// the newcomer says more: it is the one the page reads, under the id the
				// existing targets already name
				old := d.ID
				d.ID = keep.ID
				d.Files = files
				out[i] = d
				renamed[old] = keep.ID
			} else {
				out[i].Files = files
				renamed[d.ID] = keep.ID
			}
			continue
		}
		index[key] = len(out)
		out = append(out, d)
	}
	return out, renamed
}

// richer says a carries more than b: more shots, then more columns.
func richer(a, b model.Dataset) bool {
	if len(a.Shots) != len(b.Shots) {
		return len(a.Shots) > len(b.Shots)
	}
	return columns(a) > columns(b)
}

// columns counts the optional readings a dataset carries (the FIT file has neither energy nor
// power factor).
func columns(d model.Dataset) int {
	n := 0
	for _, s := range d.Shots {
		if s.DeltaAvg != nil {
			n++
		}
		if s.EnergyJ != nil {
			n++
		}
		if s.PowerFact != nil {
			n++
		}
		if s.Time != nil {
			n++
		}
	}
	if d.Summary.SdMps != nil {
		n += 2
	}
	if d.Summary.SpreadMps != nil {
		n++
	}
	if d.Summary.AverageJ != nil {
		n++
	}
	return n
}

// addFile appends a path unless it is already listed.
func addFile(files []string, f string) []string {
	if f == "" {
		return files
	}
	for _, have := range files {
		if have == f {
			return files
		}
	}
	return append(files, f)
}

// RepointTargets moves every target from a folded-away dataset id to the one that survived.
func RepointTargets(doc *model.Document, renamed map[string]string) {
	if len(renamed) == 0 {
		return
	}
	for pi := range doc.Entry.Places {
		for ti := range doc.Entry.Places[pi].Targets {
			t := &doc.Entry.Places[pi].Targets[ti]
			if id, ok := renamed[t.Dataset]; ok {
				t.Dataset = id
			}
			for ii := range t.Impacts {
				if id, ok := renamed[t.Impacts[ii].Dataset]; ok {
					t.Impacts[ii].Dataset = id
				}
			}
		}
	}
}
