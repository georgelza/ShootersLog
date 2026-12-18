////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   httpserver
//   Version               :   0.21.0
//   File                  :   report_export.go
//   Created               :   18 Dec 2026
//   Revised               :   18 Dec 2026
//
//   The report for editors and word processors: the same HTML document that the report tab renders
//   becomes RTF (with embedded pictures and tables) or a Word .docx package. The PDF uses the
//   window's own print engine in the main package.
//
//   Functions/Types:
//       func (Server) ReportRTF()
//       func (Server) ReportDOCX()
//       func (Server) reportPage()
//       type reportPage / reportBlock / reportRow / reportCell / reportImage
//       func parseReportHTML()
//       func walkReportBlocks()
//       func tableRows()
//       func plainText()
//       func parseImage()
//       func imageSizeTwips()
//       func renderRTF()
//       func rtfText()
//       func renderRTFTable()
//       func tableWidths()
//       func renderDOCX()
//       func docxPara()
//       func docxRun()
//       func docxTable()
//       func docxImage()
//       func zipWrite()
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
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"strings"
	"unicode/utf16"
)

// ReportRTF converts the entry's printable report to Rich Text Format, with tables and the
// embedded overlay pictures.
func (s *Server) ReportRTF(dir string) ([]byte, error) {
	page, err := s.reportPage(dir)
	if err != nil {
		return nil, err
	}
	return renderRTF(page), nil
}

// ReportHTMLToRTF converts any report HTML document (for example the rifle report rendered by the
// page) to Rich Text Format.
func ReportHTMLToRTF(html string) ([]byte, error) {
	page, err := parseReportHTML(html)
	if err != nil {
		return nil, err
	}
	return renderRTF(page), nil
}

// ReportHTMLToDOCX converts any report HTML document (for example the rifle report rendered by the
// page) to a Word .docx package.
func ReportHTMLToDOCX(html string) ([]byte, error) {
	page, err := parseReportHTML(html)
	if err != nil {
		return nil, err
	}
	return renderDOCX(page)
}

// ReportDOCX converts the entry's printable report to a Word .docx package, with tables and the
// embedded overlay pictures.
func (s *Server) ReportDOCX(dir string) ([]byte, error) {
	page, err := s.reportPage(dir)
	if err != nil {
		return nil, err
	}
	return renderDOCX(page)
}

func (s *Server) reportPage(dir string) (*reportPage, error) {
	html, err := s.ReportHTML(dir)
	if err != nil {
		return nil, err
	}
	return parseReportHTML(html)
}

type reportPage struct {
	Blocks []reportBlock
}

type reportBlock struct {
	Kind  string // heading, para, table, image, break
	Level int
	Text  string
	Rows  []reportRow
	Img   *reportImage
}

type reportRow struct {
	Cells []reportCell
}

type reportCell struct {
	Text   string
	Header bool
	Left   bool
}

type reportImage struct {
	Data   []byte
	Mime   string
	Ext    string
	Width  int
	Height int
}

type htmlNode struct {
	Name     string
	Attr     map[string]string
	Children []*htmlNode
	Text     string
}

func parseReportHTML(src string) (*reportPage, error) {
	dec := xml.NewDecoder(strings.NewReader(src))
	dec.Strict = false
	dec.AutoClose = xml.HTMLAutoClose
	dec.Entity = xml.HTMLEntity
	var root *htmlNode
	var stack []*htmlNode
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("report export: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &htmlNode{Name: strings.ToLower(t.Name.Local), Attr: map[string]string{}}
			for _, a := range t.Attr {
				n.Attr[strings.ToLower(a.Name.Local)] = a.Value
			}
			if len(stack) == 0 {
				root = n
			} else {
				p := stack[len(stack)-1]
				p.Children = append(p.Children, n)
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) > 0 {
				n := stack[len(stack)-1]
				n.Text += string(t)
			}
		}
	}
	if root == nil {
		return nil, fmt.Errorf("report export: empty document")
	}
	body := findHTMLNode(root, "body")
	if body == nil {
		return nil, fmt.Errorf("report export: no body")
	}
	page := &reportPage{}
	walkReportBlocks(body, page)
	return page, nil
}

func findHTMLNode(n *htmlNode, name string) *htmlNode {
	if n.Name == name {
		return n
	}
	for _, ch := range n.Children {
		if got := findHTMLNode(ch, name); got != nil {
			return got
		}
	}
	return nil
}

func walkReportBlocks(n *htmlNode, page *reportPage) {
	for _, ch := range n.Children {
		switch ch.Name {
		case "h1", "h2", "h3":
			level := int(ch.Name[1] - '0')
			if text := cleanText(plainText(ch)); text != "" {
				page.Blocks = append(page.Blocks, reportBlock{Kind: "heading", Level: level, Text: text})
			}
		case "p":
			if text := cleanText(plainText(ch)); text != "" {
				page.Blocks = append(page.Blocks, reportBlock{Kind: "para", Text: text})
			}
		case "table":
			if rows := tableRows(ch); len(rows) > 0 {
				page.Blocks = append(page.Blocks, reportBlock{Kind: "table", Rows: rows})
			}
		case "img":
			if img := parseImage(ch); img != nil {
				page.Blocks = append(page.Blocks, reportBlock{Kind: "image", Img: img})
			}
		case "div":
			if hasClass(ch, "break") {
				if len(page.Blocks) > 0 {
					page.Blocks = append(page.Blocks, reportBlock{Kind: "break"})
				}
				continue
			}
			if hasBlockChildren(ch) {
				walkReportBlocks(ch, page)
				continue
			}
			if text := cleanText(plainText(ch)); text != "" {
				page.Blocks = append(page.Blocks, reportBlock{Kind: "para", Text: text})
			}
		case "style", "script", "head":
			continue
		default:
			if len(ch.Children) > 0 {
				walkReportBlocks(ch, page)
			}
		}
	}
}

func tableRows(table *htmlNode) []reportRow {
	var rows []reportRow
	var visit func(*htmlNode)
	visit = func(n *htmlNode) {
		for _, ch := range n.Children {
			switch ch.Name {
			case "tr":
				row := reportRow{}
				for _, cell := range ch.Children {
					if cell.Name != "td" && cell.Name != "th" {
						continue
					}
					row.Cells = append(row.Cells, reportCell{
						Text:   cleanText(plainText(cell)),
						Header: cell.Name == "th",
						Left:   hasClass(cell, "l"),
					})
				}
				if len(row.Cells) > 0 {
					rows = append(rows, row)
				}
			case "thead", "tbody", "tfoot":
				visit(ch)
			}
		}
	}
	visit(table)
	return rows
}

func plainText(n *htmlNode) string {
	var b strings.Builder
	var walk func(*htmlNode)
	walk = func(x *htmlNode) {
		if x.Name == "style" || x.Name == "script" {
			return
		}
		b.WriteString(x.Text)
		for _, ch := range x.Children {
			if ch.Name == "br" {
				b.WriteString("\n")
				continue
			}
			walk(ch)
		}
	}
	walk(n)
	return b.String()
}

// cleanText collapses runs of spaces on each line while keeping deliberate line breaks.
func cleanText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = strings.Join(strings.Fields(line), " ")
	}
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

func hasBlockChildren(n *htmlNode) bool {
	for _, ch := range n.Children {
		switch ch.Name {
		case "h1", "h2", "h3", "h4", "p", "table", "div", "ul", "ol", "img", "hr":
			return true
		}
	}
	return false
}

func hasClass(n *htmlNode, class string) bool {
	for _, c := range strings.Fields(n.Attr["class"]) {
		if c == class {
			return true
		}
	}
	return false
}

func parseImage(n *htmlNode) *reportImage {
	src := n.Attr["src"]
	if !strings.HasPrefix(src, "data:") {
		return nil
	}
	comma := strings.IndexByte(src, ',')
	if comma < 0 {
		return nil
	}
	header := src[5:comma]
	parts := strings.Split(header, ";")
	mime := strings.ToLower(strings.TrimSpace(parts[0]))
	base64Encoded := false
	for _, p := range parts[1:] {
		if strings.EqualFold(strings.TrimSpace(p), "base64") {
			base64Encoded = true
		}
	}
	if !base64Encoded {
		return nil
	}
	data, err := base64.StdEncoding.DecodeString(src[comma+1:])
	if err != nil {
		return nil
	}
	var ext string
	switch mime {
	case "image/jpeg", "image/jpg":
		mime, ext = "image/jpeg", "jpeg"
	case "image/png":
		ext = "png"
	default:
		return nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil
	}
	return &reportImage{Data: data, Mime: mime, Ext: ext, Width: cfg.Width, Height: cfg.Height}
}

const (
	reportTableWidth = 9000 // twips between 1 inch margins on A4 (11906 - 2880)
	reportImageMaxW  = reportTableWidth
	reportImageMaxH  = 6800
)

// imageSizeTwips scales a picture into the printable width and a page-friendly height, keeping the
// aspect ratio; 96 dpi pixels become 15 twips each before the cap.
func imageSizeTwips(img *reportImage) (int, int) {
	w, h := img.Width*15, img.Height*15
	if w > reportImageMaxW {
		h = h * reportImageMaxW / w
		w = reportImageMaxW
	}
	if h > reportImageMaxH {
		w = w * reportImageMaxH / h
		h = reportImageMaxH
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return w, h
}

// ---------- RTF ----------

func renderRTF(page *reportPage) []byte {
	var b strings.Builder
	b.WriteString(`{\rtf1\ansi\ansicpg1252\deff0` +
		`{\fonttbl{\f0\fnil\fcharset0 Helvetica;}{\f1\fnil\fcharset0 Helvetica-Bold;}}` +
		`{\colortbl;\red0\green0\blue0;\red85\green85\blue85;}` +
		`\paperw11906\paperh16838\margl1440\margr1440\margt1440\margb1440` + "\n")
	for _, blk := range page.Blocks {
		switch blk.Kind {
		case "heading":
			switch blk.Level {
			case 1:
				b.WriteString(`\pard\sa120\sb120\f1\fs36 `)
			case 2:
				b.WriteString(`\pard\sa100\sb240\f1\fs30 `)
			default:
				b.WriteString(`\pard\sa60\sb180\f1\fs26 `)
			}
			b.WriteString(rtfText(blk.Text) + `\par` + "\n")
		case "para":
			b.WriteString(`\pard\sa80\f0\fs22 ` + rtfText(blk.Text) + `\par` + "\n")
		case "break":
			b.WriteString(`\page `)
		case "image":
			if blk.Img == nil {
				continue
			}
			w, h := imageSizeTwips(blk.Img)
			kind := "pngblip"
			if blk.Img.Ext == "jpeg" {
				kind = "jpegblip"
			}
			fmt.Fprintf(&b, `\pard\qc\sa120 {\pict\%s\picw%d\pich%d\picwgoal%d\pichgoal%d `,
				kind, blk.Img.Width, blk.Img.Height, w, h)
			b.WriteString(hex.EncodeToString(blk.Img.Data))
			b.WriteString("}\\par\n")
		case "table":
			renderRTFTable(&b, blk.Rows)
		}
	}
	b.WriteString("}")
	return []byte(b.String())
}

func rtfText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\\', '{', '}':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\line `)
		case '\t':
			b.WriteString(`\tab `)
		default:
			if r < 0x20 {
				continue
			}
			if r < 0x80 {
				b.WriteRune(r)
				continue
			}
			for _, u := range utf16.Encode([]rune{r}) {
				n := int(u)
				if n > 32767 {
					n -= 65536
				}
				fmt.Fprintf(&b, `\u%d?`, n)
			}
		}
	}
	return b.String()
}

func renderRTFTable(b *strings.Builder, rows []reportRow) {
	for _, row := range rows {
		widths := tableWidths(len(row.Cells))
		b.WriteString(`\trowd\trgaph80\trleft0` +
			`\trbrdrt\brdrs\brdrw10\trbrdrl\brdrs\brdrw10\trbrdrb\brdrs\brdrw10` +
			`\trbrdrr\brdrs\brdrw10\trbrdrh\brdrs\brdrw10\trbrdrv\brdrs\brdrw10`)
		pos := 0
		for _, w := range widths {
			pos += w
			fmt.Fprintf(b, `\cellx%d`, pos)
		}
		b.WriteString("\n")
		for _, cell := range row.Cells {
			align := `\qr`
			if cell.Left {
				align = `\ql`
			}
			font := `\f0`
			if cell.Header {
				font = `\f1`
			}
			fmt.Fprintf(b, `\pard\intbl%s\fs18%s %s\cell`, align, font, rtfText(cell.Text))
		}
		b.WriteString(`\row` + "\n")
	}
	b.WriteString(`\pard\sa120\par` + "\n")
}

func tableWidths(n int) []int {
	if n <= 0 {
		return nil
	}
	out := make([]int, n)
	switch n {
	case 2:
		out[0] = reportTableWidth * 35 / 100
		out[1] = reportTableWidth - out[0]
		return out
	case 3:
		out[0] = reportTableWidth * 34 / 100
		out[1] = reportTableWidth * 33 / 100
		out[2] = reportTableWidth - out[0] - out[1]
		return out
	}
	base := reportTableWidth / n
	for i := range out {
		out[i] = base
	}
	out[n-1] += reportTableWidth - base*n
	return out
}

// ---------- DOCX ----------

type docxImage struct {
	img  *reportImage
	name string
	rel  string
	id   int
}

func renderDOCX(page *reportPage) ([]byte, error) {
	var body strings.Builder
	var images []docxImage
	nextImage := 0
	for _, blk := range page.Blocks {
		switch blk.Kind {
		case "heading":
			size, before, after := 26, 160, 80
			switch blk.Level {
			case 1:
				size, before, after = 40, 120, 120
			case 2:
				size, before, after = 30, 260, 100
			}
			body.WriteString(docxPara(blk.Text, true, size, "", before, after))
		case "para":
			body.WriteString(docxPara(blk.Text, false, 22, "", 0, 80))
		case "break":
			body.WriteString(`<w:p><w:r><w:br w:type="page"/></w:r></w:p>`)
		case "table":
			body.WriteString(docxTable(blk.Rows))
		case "image":
			if blk.Img == nil {
				continue
			}
			nextImage++
			name := fmt.Sprintf("image%d.%s", nextImage, blk.Img.Ext)
			rel := fmt.Sprintf("rId%d", nextImage)
			img := docxImage{img: blk.Img, name: name, rel: rel, id: nextImage}
			images = append(images, img)
			body.WriteString(docxImageXML(img))
		}
	}

	var doc strings.Builder
	doc.WriteString(xml.Header)
	doc.WriteString(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"` +
		` xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"` +
		` xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"` +
		` xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"` +
		` xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"><w:body>`)
	doc.WriteString(body.String())
	doc.WriteString(`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/>` +
		`<w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="720" w:footer="720" w:gutter="0"/>` +
		`</w:sectPr></w:body></w:document>`)

	contentTypes := xml.Header + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Default Extension="jpeg" ContentType="image/jpeg"/>` +
		`<Default Extension="png" ContentType="image/png"/>` +
		`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
		`</Types>`

	rootRels := xml.Header + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>` +
		`</Relationships>`

	var rels strings.Builder
	rels.WriteString(xml.Header)
	rels.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for _, im := range images {
		fmt.Fprintf(&rels, `<Relationship Id="%s" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/%s"/>`,
			im.rel, im.name)
	}
	rels.WriteString(`</Relationships>`)

	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	if err := zipWrite(zw, "[Content_Types].xml", []byte(contentTypes)); err != nil {
		return nil, err
	}
	if err := zipWrite(zw, "_rels/.rels", []byte(rootRels)); err != nil {
		return nil, err
	}
	if err := zipWrite(zw, "word/document.xml", []byte(doc.String())); err != nil {
		return nil, err
	}
	if err := zipWrite(zw, "word/_rels/document.xml.rels", []byte(rels.String())); err != nil {
		return nil, err
	}
	for _, im := range images {
		if err := zipWrite(zw, "word/media/"+im.name, im.img.Data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func docxPara(text string, bold bool, size int, align string, before, after int) string {
	var b strings.Builder
	b.WriteString(`<w:p><w:pPr>`)
	fmt.Fprintf(&b, `<w:spacing w:before="%d" w:after="%d"/>`, before, after)
	if align != "" {
		fmt.Fprintf(&b, `<w:jc w:val="%s"/>`, align)
	}
	b.WriteString(`</w:pPr>`)
	b.WriteString(docxRun(text, bold, size))
	b.WriteString(`</w:p>`)
	return b.String()
}

func docxRun(text string, bold bool, size int) string {
	if text == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<w:r><w:rPr><w:rFonts w:ascii="Arial" w:hAnsi="Arial"/>`)
	if bold {
		b.WriteString(`<w:b/><w:bCs/>`)
	}
	fmt.Fprintf(&b, `<w:sz w:val="%d"/><w:szCs w:val="%d"/></w:rPr>`, size, size)
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if i > 0 {
			b.WriteString(`<w:br/>`)
		}
		fmt.Fprintf(&b, `<w:t xml:space="preserve">%s</w:t>`, xmlEscape(line))
	}
	b.WriteString(`</w:r>`)
	return b.String()
}

func docxTable(rows []reportRow) string {
	var b strings.Builder
	maxCols := 0
	for _, row := range rows {
		if len(row.Cells) > maxCols {
			maxCols = len(row.Cells)
		}
	}
	if maxCols == 0 {
		return ""
	}
	widths := tableWidths(maxCols)
	b.WriteString(`<w:tbl><w:tblPr>`)
	fmt.Fprintf(&b, `<w:tblW w:w="%d" w:type="dxa"/>`, reportTableWidth)
	b.WriteString(`<w:tblBorders>`)
	for _, side := range []string{"top", "left", "bottom", "right", "insideH", "insideV"} {
		fmt.Fprintf(&b, `<w:%s w:val="single" w:sz="4" w:space="0" w:color="BBBBBB"/>`, side)
	}
	b.WriteString(`</w:tblBorders><w:tblCellMar>` +
		`<w:top w:w="40" w:type="dxa"/><w:left w:w="80" w:type="dxa"/>` +
		`<w:bottom w:w="40" w:type="dxa"/><w:right w:w="80" w:type="dxa"/>` +
		`</w:tblCellMar></w:tblPr><w:tblGrid>`)
	for _, w := range widths {
		fmt.Fprintf(&b, `<w:gridCol w:w="%d"/>`, w)
	}
	b.WriteString(`</w:tblGrid>`)
	for _, row := range rows {
		b.WriteString(`<w:tr>`)
		rowWidths := widths
		if len(row.Cells) != len(rowWidths) {
			rowWidths = tableWidths(len(row.Cells))
		}
		for i, cell := range row.Cells {
			w := 0
			if i < len(rowWidths) {
				w = rowWidths[i]
			}
			align := "right"
			if cell.Left {
				align = "left"
			}
			b.WriteString(`<w:tc><w:tcPr>`)
			fmt.Fprintf(&b, `<w:tcW w:w="%d" w:type="dxa"/>`, w)
			if cell.Header {
				b.WriteString(`<w:shd w:val="clear" w:color="auto" w:fill="EEEEEE"/>`)
			}
			b.WriteString(`</w:tcPr><w:p><w:pPr><w:spacing w:before="0" w:after="0"/>`)
			fmt.Fprintf(&b, `<w:jc w:val="%s"/></w:pPr>`, align)
			b.WriteString(docxRun(cell.Text, cell.Header, 18))
			b.WriteString(`</w:p></w:tc>`)
		}
		b.WriteString(`</w:tr>`)
	}
	b.WriteString(`</w:tbl><w:p><w:pPr><w:spacing w:before="0" w:after="80"/></w:pPr></w:p>`)
	return b.String()
}

func docxImageXML(im docxImage) string {
	w, h := imageSizeTwips(im.img)
	cx, cy := w*635, h*635 // twips to EMU
	var b strings.Builder
	b.WriteString(`<w:p><w:pPr><w:jc w:val="center"/><w:spacing w:before="60" w:after="120"/></w:pPr><w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0">`)
	fmt.Fprintf(&b, `<wp:extent cx="%d" cy="%d"/><wp:docPr id="%d" name="Picture %d"/>`, cx, cy, im.id, im.id)
	b.WriteString(`<wp:cNvGraphicFramePr><a:graphicFrameLocks noChangeAspect="1"/></wp:cNvGraphicFramePr>` +
		`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic>` +
		`<pic:nvPicPr>`)
	fmt.Fprintf(&b, `<pic:cNvPr id="%d" name="%s"/><pic:cNvPicPr/></pic:nvPicPr>`, im.id, xmlEscape(im.name))
	fmt.Fprintf(&b, `<pic:blipFill><a:blip r:embed="%s"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>`, im.rel)
	fmt.Fprintf(&b, `<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm>`+
		`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`, cx, cy)
	return b.String()
}

func zipWrite(zw *zip.Writer, name string, data []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func xmlEscape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
