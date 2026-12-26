////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.22.7.1
//   File                  :   entryorder.go
//   Created               :   24 Dec 2026
//   Revised               :   24 Dec 2026 @ 10:30
//
//   Sorting the Entry list by the entrySort setting: date newest/oldest first, or location A-Z/Z-A
//   followed by date newest/oldest first.
//
//   Functions/Types:
//       func sortEntrySummaries()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"sort"
	"strings"

	"logbook/internal/store"
)

// sortEntrySummaries orders entries in place for the configured entrySort mode:
//
//	date_desc (default), date_asc
//	location_asc_date_desc, location_asc_date_asc
//	location_desc_date_desc, location_desc_date_asc
//
// Location comparison is case-insensitive and trimmed; equal keys fall back to the entry directory
// so the order is stable.
func sortEntrySummaries(list []store.Summary, mode string) {
	byLocation := strings.HasPrefix(mode, "location_")
	locDesc := strings.HasPrefix(mode, "location_desc")
	dateAsc := mode == "date_asc" || strings.HasSuffix(mode, "_date_asc")
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if byLocation {
			la := strings.ToLower(strings.TrimSpace(a.Location))
			lb := strings.ToLower(strings.TrimSpace(b.Location))
			if la != lb {
				if locDesc {
					return la > lb
				}
				return la < lb
			}
		}
		if a.Date != b.Date {
			if dateAsc {
				return a.Date < b.Date
			}
			return a.Date > b.Date
		}
		return a.Dir < b.Dir
	})
}
