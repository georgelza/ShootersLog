////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.21.0
//   File                  :   report_export_test.go
//   Created               :   18 Dec 2026
//   Revised               :   18 Dec 2026
//
//   RTF and Word report exports: the same report document, with headings, tables and embedded pictures.
//
//   Functions/Types:
//       func TestReportRTFAndDOCX()
//       func TestReportExportEmbedsPicture()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

package httpserver

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"io"
	"strings"
	"testing"

	"logbook/internal/config"
	"logbook/internal/store"
)

func TestReportRTFAndDOCX(t *testing.T) {
	root := t.TempDir()
	cfg := config.Default()
	s := store.New(root)
	s.Units = cfg
	if err := s.Ensure(); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	dir, _, err := s.Create("2026-12-12", "Matroosberg", "G Leonard")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	srv := &Server{Store: s, Config: cfg}

	rtf, err := srv.ReportRTF(dir)
	if err != nil {
		t.Fatalf("ReportRTF: %v", err)
	}
	for _, want := range []string{`{\rtf1`, "Shooterslog - Logbook", "Entry", "Conditions", `\trowd`} {
		if !bytes.Contains(rtf, []byte(want)) {
			t.Errorf("RTF missing %q", want)
		}
	}

	docx, err := srv.ReportDOCX(dir)
	if err != nil {
		t.Fatalf("ReportDOCX: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(docx), int64(len(docx)))
	if err != nil {
		t.Fatalf("DOCX is not a zip: %v", err)
	}
	found := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		found[f.Name] = string(b)
	}
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", "word/document.xml", "word/_rels/document.xml.rels"} {
		if _, ok := found[name]; !ok {
			t.Errorf("DOCX missing %s", name)
		}
	}
	if doc := found["word/document.xml"]; !strings.Contains(doc, "Shooterslog - Logbook") || !strings.Contains(doc, "<w:tbl>") {
		t.Error("DOCX document should contain the report heading and tables")
	}
}

func TestReportExportEmbedsPicture(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{200, 30, 30, 255})
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, img); err != nil {
		t.Fatal(err)
	}
	dataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngData.Bytes())
	src := `<!DOCTYPE html><html><body><div class="doc"><h2>Target &amp; result</h2>` +
		`<table><tr><th class="l">label</th><th>value</th></tr><tr><td class="l">group</td><td>12 mm — good</td></tr></table>` +
		`<img src="` + dataURI + `" alt="target"><div class="break"></div><h1>Measurements</h1></div></body></html>`
	page, err := parseReportHTML(src)
	if err != nil {
		t.Fatalf("parseReportHTML: %v", err)
	}
	rtf := string(renderRTF(page))
	for _, want := range []string{`\pict\pngblip`, `\trowd`, "Target & result", "12 mm", `\u8212?`, `\page`} {
		if !strings.Contains(rtf, want) {
			t.Errorf("RTF missing %q", want)
		}
	}

	docx, err := renderDOCX(page)
	if err != nil {
		t.Fatalf("renderDOCX: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(docx), int64(len(docx)))
	if err != nil {
		t.Fatalf("DOCX zip: %v", err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	if !names["word/media/image1.png"] {
		t.Errorf("DOCX should embed the picture, files: %v", names)
	}
}

// The rifle report is rendered by the page as a fragment wrapped in html/body for export; its
// inline divs, history table and data-URI photo must convert like the entry report.
func TestRifleReportHTMLExport(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.Set(0, 0, color.RGBA{40, 120, 200, 255})
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, img); err != nil {
		t.Fatal(err)
	}
	dataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngData.Bytes())
	doc := `<!DOCTYPE html><html><body>` +
		`<h1>Shooterslog - Logbook</h1><div class="rdoc-sub">Rifle report — Tika</div>` +
		`<div class="rdoc-summary"><b>Total shots: 12</b> · <b>Entries: 2</b></div>` +
		`<img class="rdoc-photo" alt="rifle photo" src="` + dataURI + `">` +
		`<h2>Rifle</h2><table><tr><td class="l">name</td><td class="l">Tika</td></tr></table>` +
		`<h2>Shoot history</h2><table><thead><tr><th class="l">date</th><th class="l">location</th><th>shots</th></tr></thead>` +
		`<tbody><tr><td class="l">12/12/2026</td><td class="l">Matroosberg</td><td>12</td></tr></tbody></table>` +
		`<div class="rdoc-note">counts updated 12/12/2026</div></body></html>`
	rtf, err := ReportHTMLToRTF(doc)
	if err != nil {
		t.Fatalf("ReportHTMLToRTF: %v", err)
	}
	rtfText := string(rtf)
	for _, want := range []string{`\pict\pngblip`, "Rifle report", "Total shots: 12", "Shoot history", "\xe2\x80\x94"} {
		if want == "\xe2\x80\x94" {
			// the em dash is escaped as a unicode RTF control word
			if !strings.Contains(rtfText, `\u8212?`) {
				t.Errorf("RTF missing the em dash unicode escape")
			}
			continue
		}
		if !strings.Contains(rtfText, want) {
			t.Errorf("RTF missing %q", want)
		}
	}
	docx, err := ReportHTMLToDOCX(doc)
	if err != nil {
		t.Fatalf("ReportHTMLToDOCX: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(docx), int64(len(docx)))
	if err != nil {
		t.Fatalf("DOCX zip: %v", err)
	}
	files := map[string]bool{}
	for _, f := range zr.File {
		files[f.Name] = true
	}
	if !files["word/media/image1.png"] || !files["word/document.xml"] {
		t.Errorf("rifle DOCX files: %v", files)
	}
}
