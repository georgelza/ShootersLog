////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.22.7.1
//   File                  :   entryorder_test.go
//   Created               :   24 Dec 2026
//   Revised               :   24 Dec 2026 @ 10:30
//
//   Entry list sorting by date and location.
//
//   Functions/Types:
//       func TestEntryOrderSorting()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"testing"

	"logbook/internal/store"
)

func TestEntryOrderSorting(t *testing.T) {
	mk := func(dir, date, location string) store.Summary {
		return store.Summary{Dir: dir, Date: date, Location: location}
	}
	base := []store.Summary{
		mk("a", "2026-12-20", "Bravo"),
		mk("b", "2026-12-18", "alpha"),
		mk("c", "2026-12-22", "Bravo"),
		mk("d", "2026-12-18", "Bravo"),
	}
	order := func(mode string) string {
		list := append([]store.Summary(nil), base...)
		sortEntrySummaries(list, mode)
		out := ""
		for _, s := range list {
			out += s.Dir
		}
		return out
	}
	cases := map[string]string{
		"":                        "cabd", // default newest date first, equal dates by dir
		"date_desc":               "cabd",
		"date_asc":                "bdac",
		"location_asc_date_desc":  "bcad", // alpha b; Bravo c(22), a(20), d(18)
		"location_asc_date_asc":   "bdac",
		"location_desc_date_desc": "cadb",
		"location_desc_date_asc":  "dacb",
	}
	for mode, want := range cases {
		if got := order(mode); got != want {
			t.Errorf("mode %q = %s, want %s", mode, got, want)
		}
	}
}
