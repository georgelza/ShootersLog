////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   chrono
//   Version               :   0.21.0
//   File                  :   garmin_xlsx.go
//   Created               :   14 Dec 2026
//   Revised               :   16 Dec 2026 @ 14:20
//
//   The Garmin Xero XLSX reader: one session per sheet, read without a spreadsheet library.
//
//   Functions/Types:
//       type xlsxSheet struct
//       type xlsxSST struct
//       type siText struct
//       func parseGarminXLSX()
//       func readZip()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package chrono

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"strings"

	"logbook/internal/model"
)

// parseGarminXLSX reads the Xero's workbook. The sheet stores every cell as a shared string
// ("2806.3", not 2806.3), so numbers are parsed out of text.

type xlsxSheet struct {
	Rows []struct {
		Cells []struct {
			Ref  string `xml:"r,attr"`
			Type string `xml:"t,attr"`
			V    string `xml:"v"`
		} `xml:"c"`
	} `xml:"sheetData>row"`
}

type xlsxSST struct {
	Items []string `xml:"si"`
}

// siText flattens a shared string item, which may hold several <t> runs.
type siText struct {
	Text []string `xml:"t"`
	Runs []struct {
		Text []string `xml:"t"`
	} `xml:"r"`
}

func parseGarminXLSX(data []byte, name string) ([]model.Dataset, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errf("xlsx: %v", err)
	}
	var sheetXML, sstXML []byte
	for _, f := range zr.File {
		switch {
		case strings.HasSuffix(f.Name, "xl/worksheets/sheet1.xml"):
			sheetXML, _ = readZip(f)
		case strings.HasSuffix(f.Name, "xl/sharedStrings.xml"):
			sstXML, _ = readZip(f)
		}
	}
	if sheetXML == nil {
		return nil, errf("xlsx: no sheet1.xml")
	}

	var shared []string
	if sstXML != nil {
		var raw struct {
			Items []siText `xml:"si"`
		}
		if err := xml.Unmarshal(sstXML, &raw); err == nil {
			for _, it := range raw.Items {
				var b strings.Builder
				b.WriteString(strings.Join(it.Text, ""))
				for _, r := range it.Runs {
					b.WriteString(strings.Join(r.Text, ""))
				}
				shared = append(shared, b.String())
			}
		}
	}

	var sh xlsxSheet
	if err := xml.Unmarshal(sheetXML, &sh); err != nil {
		return nil, errf("xlsx: %v", err)
	}

	// Grid of strings.
	var grid [][]string
	for _, row := range sh.Rows {
		var cells []string
		for _, c := range row.Cells {
			v := c.V
			if c.Type == "s" {
				if idx, ok := atof(v); ok && int(idx) < len(shared) && idx >= 0 {
					v = shared[int(idx)]
				}
			}
			cells = append(cells, strings.TrimSpace(v))
		}
		grid = append(grid, cells)
	}
	if len(grid) < 3 {
		return nil, errf("xlsx: too few rows")
	}

	ds := model.Dataset{Format: "garmin-xero/xlsx", Name: strings.Join(grid[0], " ")}
	if ds.Name == "" {
		ds.Name = strings.TrimSuffix(name, ".xlsx")
	}

	header := grid[1]
	col := map[string]int{}
	unit := "fps"
	for j, h := range header {
		k := strings.ToLower(strings.TrimSpace(h))
		col[k] = j
		if strings.Contains(k, "(m/s)") || strings.Contains(k, "(mps)") {
			unit = "mps"
		}
	}
	speedCol := -1
	for k, j := range col {
		if strings.HasPrefix(k, "speed") {
			speedCol = j
		}
	}

	for _, row := range grid[2:] {
		if len(row) == 0 {
			continue
		}
		if _, ok := atof(row[0]); !ok {
			readGarminSummary(&ds.Summary, row)
			continue
		}
		if speedCol < 0 || speedCol >= len(row) {
			continue
		}
		v, ok := atof(row[speedCol])
		if !ok {
			continue
		}
		if unit == "fps" {
			v *= FpsToMps
		}
		shot := model.ChronoShot{N: len(ds.Shots) + 1, Velocity: v}
		if j, ok := col["time"]; ok && j < len(row) {
			shot.Time = parseClock(row[j])
		}
		if j, ok := col["δ avg (fps)"]; ok && j < len(row) {
			if d, ok := atof(row[j]); ok {
				shot.DeltaAvg = f(d * FpsToMps)
			}
		}
		if j, ok := col["ke (ft-lb)"]; ok && j < len(row) {
			if e, ok := atof(row[j]); ok {
				shot.EnergyJ = f(e * FtLbToJ)
			}
		}
		if j, ok := col["power factor (kgr⋅ft/s)"]; ok && j < len(row) {
			if pf, ok := atof(row[j]); ok {
				shot.PowerFact = f(pf)
			}
		}
		if j, ok := col["clean bore"]; ok && j < len(row) && row[j] != "" {
			shot.Bore = "clean"
		}
		if j, ok := col["cold bore"]; ok && j < len(row) && row[j] != "" {
			shot.Bore = "cold"
		}
		if j, ok := col["shot notes"]; ok && j < len(row) {
			shot.Note = row[j]
		}
		ds.Shots = append(ds.Shots, shot)
	}

	ds.Summary.Count = len(ds.Shots)
	if ds.Summary.SDConvent == "" {
		ds.Summary.SDConvent = "population"
	}
	return []model.Dataset{ds}, nil
}

func readZip(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}
