////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   chrono
//   Version               :   0.22.7.1
//   File                  :   garmin_xlsx.go
//   Created               :   14 Dec 2026
//   Revised               :   25 Dec 2026 @ 15:07
//
//   The Garmin Xero XLSX reader: one session per sheet, read without a spreadsheet library.
//
//   Functions/Types:
//       type xlsxSheet struct
//       type xlsxSST struct
//       type siText struct
//       func parseGarminXLSX()
//       func xlsxColumn()
//       func garminHeaderRow()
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

	// Grid of strings, with every cell placed at its column from the cell reference (A, B, C...).
	// Some Xero exports omit row 1 entirely or leave it blank, so rows are found by their content
	// below rather than by their position in the sheet.
	var grid [][]string
	for _, row := range sh.Rows {
		var cells []string
		for k, c := range row.Cells {
			v := c.V
			if c.Type == "s" {
				if idx, ok := atof(v); ok && int(idx) < len(shared) && idx >= 0 {
					v = shared[int(idx)]
				}
			}
			j := xlsxColumn(c.Ref)
			if j < 0 {
				j = k
			}
			for len(cells) <= j {
				cells = append(cells, "")
			}
			cells[j] = strings.TrimSpace(v)
		}
		grid = append(grid, cells)
	}
	if len(grid) < 2 {
		return nil, errf("xlsx: too few rows")
	}

	// The header row is the one carrying "#" and "Speed (...)"; it is usually row 2 but can be
	// row 1 when the export has no title row at all.
	headerRow := garminHeaderRow(grid)
	if headerRow < 0 {
		return nil, errf("xlsx: no shot header row")
	}

	// A title row above the header names the session; a blank title (or none at all) falls back
	// to the file name.
	ds := model.Dataset{Format: "garmin-xero/xlsx"}
	for i := 0; i < headerRow; i++ {
		var title []string
		for _, c := range grid[i] {
			if c != "" {
				title = append(title, c)
			}
		}
		if len(title) > 0 {
			ds.Name = strings.Join(title, " ")
			break
		}
	}
	if ds.Name == "" {
		ds.Name = strings.TrimSuffix(name, ".xlsx")
	}

	header := grid[headerRow]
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

	for _, row := range grid[headerRow+1:] {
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

// xlsxColumn turns a cell reference such as "B12" into its zero-based column (1); -1 when the
// reference is empty or unreadable.
func xlsxColumn(ref string) int {
	col := 0
	seen := false
	for _, r := range strings.ToUpper(strings.TrimSpace(ref)) {
		if r < 'A' || r > 'Z' {
			break
		}
		col = col*26 + int(r-'A'+1)
		seen = true
	}
	if !seen {
		return -1
	}
	return col - 1
}

// garminHeaderRow finds the row with the Xero's shot-table headings ("#" and a "Speed (...)"
// column), wherever the export puts it.
func garminHeaderRow(grid [][]string) int {
	best := -1
	for i, row := range grid {
		hash, speed := false, false
		for _, c := range row {
			k := strings.ToLower(strings.TrimSpace(c))
			if k == "#" {
				hash = true
			}
			if strings.HasPrefix(k, "speed") {
				speed = true
			}
		}
		if hash && speed {
			return i
		}
		if speed && best < 0 {
			best = i
		}
	}
	return best
}

func readZip(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}
