////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   chrono
//   Version               :   0.21.0
//   File                  :   fit.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   The Garmin Xero FIT reader: the binary records, the sessions inside them, and the UTC times they carry.
//
//   Functions/Types:
//       type fitField struct
//       type fitDef struct
//       func parseFIT()
//       func fitUint()
//       func trimFITName()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package chrono

import (
	"encoding/binary"
	"time"

	"logbook/internal/model"
)

// parseFIT reads the Garmin Xero's FIT file. The Xero does not write the standard record messages:
// it writes Garmin's own 388 (one per shot: field 0 speed in mm/s, 253 timestamp, 1 shot number)
// and 387 (the session summary). The standard record/session shape is read too, for other devices.

const garminEpoch = 631065600 // 1989-12-31T00:00:00Z in Unix seconds

var baseSize = map[byte]int{
	0: 1, 1: 1, 2: 1, 3: 2, 4: 2, 5: 4, 6: 4, 7: 1, 8: 4, 9: 8, 10: 1, 11: 2, 12: 4, 13: 1, 14: 8, 15: 8, 16: 8,
}

type fitField struct {
	num, size, base byte
}

type fitDef struct {
	arch   byte
	global uint16
	fields []fitField
}

func parseFIT(data []byte, name string) ([]model.Dataset, error) {
	hdr := int(data[0])
	if hdr < 12 || hdr > len(data) {
		return nil, errf("fit: bad header size")
	}
	dataSize := int(binary.LittleEndian.Uint32(data[4:8]))
	end := hdr + dataSize
	if end > len(data) {
		end = len(data)
	}

	defs := map[byte]fitDef{}
	var shots []model.ChronoShot
	var summary model.Summary
	ds := model.Dataset{Format: "garmin-xero/fit", Name: trimFITName(name)}

	off := hdr
	for off < end {
		h := data[off]
		off++
		switch {
		case h&0x40 != 0: // definition
			local := h & 0x0f
			dev := h&0x20 != 0
			off++ // reserved
			if off >= end {
				break
			}
			arch := data[off]
			off++
			if off+2 > end {
				break
			}
			g := binary.LittleEndian.Uint16(data[off : off+2])
			off += 2
			nf := int(data[off])
			off++
			fields := make([]fitField, 0, nf)
			for i := 0; i < nf && off+3 <= end; i++ {
				fields = append(fields, fitField{data[off], data[off+1], data[off+2]})
				off += 3
			}
			if dev && off < end {
				nd := int(data[off])
				off += 1 + 3*nd
			}
			defs[local] = fitDef{arch: arch, global: g, fields: fields}

		default: // data message (bit 7 set = compressed timestamp)
			local := h & 0x0f
			if h&0x80 != 0 {
				local = (h >> 5) & 0x03
			}
			def, ok := defs[local]
			if !ok {
				return nil, errf("fit: data message for undefined local type %d", local)
			}
			vals := map[byte]uint64{}
			for _, fl := range def.fields {
				sz := int(fl.size)
				if off+sz > end {
					off = end
					break
				}
				vals[fl.num] = fitUint(data[off:off+sz], def.arch)
				off += sz
			}
			switch def.global {
			case 388: // Garmin: one shot
				v := float64(vals[0]) / 1000.0 // mm/s -> m/s
				s := model.ChronoShot{N: len(shots) + 1, Velocity: v}
				if ts, ok := vals[253]; ok && ts > 0 {
					c := model.Clock(time.Unix(int64(ts)+garminEpoch, 0).UTC().Format("15:04:05"))
					s.Time = &c
				}
				shots = append(shots, s)
			case 20: // standard record: field 9 speed, 73 enhanced speed
				var v float64
				ok := false
				if x, has := vals[73]; has && x > 0 {
					v, ok = float64(x)/1000.0, true
				} else if x, has := vals[9]; has && x > 0 {
					v, ok = float64(x)/1000.0, true
				}
				if ok {
					shots = append(shots, model.ChronoShot{N: len(shots) + 1, Velocity: v})
				}
			case 387: // Garmin: the session summary, in mm/s
				summary.Count = int(vals[3])
				if x, ok := vals[0]; ok {
					summary.SpreadMps = nil
					_ = x
				}
				if x, ok := vals[2]; ok {
					summary.AverageMps = f(float64(x) / 1000.0)
				}
				if x, ok := vals[6]; ok {
					summary.SdMps = f(float64(x) / 1000.0)
				}
				if x, ok := vals[5]; ok {
					summary.WeightGr = f(float64(x) / 10.0)
				}
				if min, ok := vals[0]; ok {
					if max, ok2 := vals[1]; ok2 && max >= min {
						summary.SpreadMps = f(float64(max-min) / 1000.0)
					}
				}
				summary.SDConvent = "population"
			}
		}
	}

	ds.Shots = shots
	if summary.Count == 0 {
		summary.Count = len(shots)
	}
	if summary.SDConvent == "" {
		summary.SDConvent = "population"
	}
	ds.Summary = summary
	return []model.Dataset{ds}, nil
}

func fitUint(b []byte, arch byte) uint64 {
	var v uint64
	if arch == 0 {
		for i := len(b) - 1; i >= 0; i-- {
			v = v<<8 | uint64(b[i])
		}
		return v
	}
	for _, x := range b {
		v = v<<8 | uint64(x)
	}
	return v
}

func trimFITName(name string) string {
	if len(name) > 4 {
		return name[:len(name)-4]
	}
	return name
}
