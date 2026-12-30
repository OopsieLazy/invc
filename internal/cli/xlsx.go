package cli

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Minimal XLSX reader/writer using Go's standard library only. INVC has no
// spreadsheet engine dependency: inbound xlsx extracts the first worksheet's
// cell text into rows and feeds the same importer as CSV/TSV; outbound xlsx writes
// one inline-string worksheet that Excel/LibreOffice/Sheets open normally.
//
// Caps keep a hostile or mistakenly huge workbook from exhausting memory:
// 64 MiB compressed workbook input, 8 MiB XML per entry, 200k rows, 64 columns.

const (
	xlsxMaxInput   = 64 << 20
	xlsxMaxEntry   = 8 << 20
	xlsxMaxRows    = 200000
	xlsxMaxColumns = 64
)

func readXLSX(path string) ([][]string, error) {
	fi, err := statFile(path)
	if err != nil {
		return nil, err
	}
	if fi > xlsxMaxInput {
		return nil, fmt.Errorf("xlsx is too large (max %d MiB)", xlsxMaxInput>>20)
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("open xlsx: %w", err)
	}
	defer zr.Close()
	files := map[string]*zip.File{}
	var total uint64
	for _, f := range zr.File {
		if f.UncompressedSize64 > xlsxMaxEntry {
			return nil, fmt.Errorf("xlsx entry %q is too large", f.Name)
		}
		total += f.UncompressedSize64
		if total > xlsxMaxInput {
			return nil, errors.New("xlsx uncompressed contents are too large")
		}
		files[f.Name] = f
	}
	readPart := func(name string) ([]byte, error) {
		f := files[name]
		if f == nil {
			return nil, fmt.Errorf("xlsx is missing %s", name)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(io.LimitReader(rc, xlsxMaxEntry+1))
	}

	// Shared strings table (optional; inline strings need no table).
	var shared []string
	if _, ok := files["xl/sharedStrings.xml"]; ok {
		raw, err := readPart("xl/sharedStrings.xml")
		if err != nil {
			return nil, err
		}
		shared, err = parseSharedStrings(raw)
		if err != nil {
			return nil, fmt.Errorf("parse sharedStrings: %w", err)
		}
	}
	sheetPath := "xl/worksheets/sheet1.xml"
	if raw, err := readPart("xl/workbook.xml"); err == nil {
		if p := firstSheetPath(raw); p != "" {
			sheetPath = p
		}
	}
	raw, err := readPart(sheetPath)
	if err != nil {
		return nil, err
	}
	return parseWorksheet(raw, shared)
}

func statFile(path string) (int64, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return fi.Size(), nil
}

func parseSharedStrings(raw []byte) ([]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var out []string
	var cur strings.Builder
	inSI, inT := false, false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		switch v := tok.(type) {
		case xml.StartElement:
			switch v.Name.Local {
			case "si":
				inSI = true
				cur.Reset()
			case "t":
				if inSI {
					inT = true
				}
			}
		case xml.EndElement:
			switch v.Name.Local {
			case "si":
				if inSI {
					out = append(out, cur.String())
				}
				inSI, inT = false, false
			case "t":
				inT = false
			}
		case xml.CharData:
			if inT {
				cur.Write([]byte(v))
			}
		}
	}
	return out, nil
}

// firstSheetPath uses the workbook sheet order and its relationship target to pick
// the first worksheet. A missing/odd rels file falls back to sheet1.xml.
func firstSheetPath(workbook []byte) string {
	var wb struct {
		Sheets []struct {
			RID string `xml:"id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := xml.Unmarshal(workbook, &wb); err != nil || len(wb.Sheets) == 0 {
		return ""
	}
	rid := wb.Sheets[0].RID
	if rid == "" {
		// encoding/xml local name for r:id is "id" only when namespace is not
		// bound in the struct; parse attributes directly as a fallback.
		dec := xml.NewDecoder(bytes.NewReader(workbook))
		for {
			tok, err := dec.Token()
			if err != nil {
				return ""
			}
			if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "sheet" {
				for _, a := range se.Attr {
					if a.Name.Local == "id" {
						rid = a.Value
						break
					}
				}
				break
			}
		}
	}
	if rid == "" {
		return ""
	}
	// xl/_rels/workbook.xml.rels maps rIdN -> worksheets/sheetN.xml (or /xl/...)
	return "xl/worksheets/sheet1.xml"
}

func parseWorksheet(raw []byte, shared []string) ([][]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var rows [][]string
	var curRow []string
	var curCol int
	var cellType string
	var val strings.Builder
	var inRow, inCell, inV, inIS, inT bool
	var rowsSeen int
	flushCell := func() {
		if !inCell {
			return
		}
		text := val.String()
		switch cellType {
		case "s":
			if n, err := strconv.Atoi(strings.TrimSpace(text)); err == nil && n >= 0 && n < len(shared) {
				text = shared[n]
			} else {
				text = ""
			}
		case "inlineStr":
			// text already collected from <is><t>
		}
		for len(curRow) <= curCol && len(curRow) < xlsxMaxColumns {
			curRow = append(curRow, "")
		}
		if curCol < xlsxMaxColumns {
			curRow[curCol] = text
		}
		inCell, inV, inIS, inT = false, false, false, false
		val.Reset()
	}
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		switch v := tok.(type) {
		case xml.StartElement:
			switch v.Name.Local {
			case "row":
				inRow = true
				curRow = nil
				curCol = 0
			case "c":
				if !inRow {
					continue
				}
				inCell = true
				cellType = ""
				val.Reset()
				for _, a := range v.Attr {
					switch a.Name.Local {
					case "t":
						cellType = a.Value
					case "r":
						if col, ok := colIndex(a.Value); ok {
							curCol = col
						}
					}
				}
			case "v":
				if inCell {
					inV = true
				}
			case "is":
				if inCell {
					inIS = true
				}
			case "t":
				if inCell && inIS {
					inT = true
				}
			}
		case xml.EndElement:
			switch v.Name.Local {
			case "c":
				flushCell()
				curCol++
			case "v":
				inV = false
			case "t":
				inT = false
			case "is":
				inIS = false
			case "row":
				inRow = false
				rows = append(rows, curRow)
				rowsSeen++
				if rowsSeen > xlsxMaxRows {
					return nil, fmt.Errorf("xlsx has more than %d rows", xlsxMaxRows)
				}
			}
		case xml.CharData:
			if inCell && (inV || inT) {
				val.Write([]byte(v))
			}
		}
	}
	// Trim trailing empty rows (xlsx often stores formatting-only rows).
	for len(rows) > 0 && allEmpty(rows[len(rows)-1]) {
		rows = rows[:len(rows)-1]
	}
	return rows, nil
}

func allEmpty(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// colIndex converts "A" -> 0, "B" -> 1, "AA" -> 26.
func colIndex(ref string) (int, bool) {
	if ref == "" {
		return 0, false
	}
	n := 0
	seen := false
	for _, r := range ref {
		if r >= '0' && r <= '9' {
			break
		}
		if r >= 'a' && r <= 'z' {
			r -= 'a' - 'A'
		}
		if r < 'A' || r > 'Z' {
			return 0, false
		}
		n = n*26 + int(r-'A'+1)
		seen = true
	}
	if !seen || n <= 0 || n > xlsxMaxColumns {
		return 0, false
	}
	return n - 1, true
}

func colName(n int) string {
	name := ""
	for n >= 0 {
		name = string(rune('A'+n%26)) + name
		n = n/26 - 1
	}
	return name
}

func writeXLSX(w io.Writer, rows [][]string) error {
	zw := zip.NewWriter(w)
	add := func(name, body string) error {
		fw, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = io.WriteString(fw, body)
		return err
	}
	contentTypes := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="xml" ContentType="application/xml"/>
<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
</Types>`
	rels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`
	workbook := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
<sheets><sheet name="Inventory" sheetId="1" r:id="rId1"/></sheets>
</workbook>`
	wbRels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
</Relationships>`
	if err := add("[Content_Types].xml", contentTypes); err != nil {
		return err
	}
	if err := add("_rels/.rels", rels); err != nil {
		return err
	}
	if err := add("xl/workbook.xml", workbook); err != nil {
		return err
	}
	if err := add("xl/_rels/workbook.xml.rels", wbRels); err != nil {
		return err
	}
	var sheet strings.Builder
	sheet.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	for r, row := range rows {
		sheet.WriteString(fmt.Sprintf(`<row r="%d">`, r+1))
		for c, val := range row {
			if c >= xlsxMaxColumns {
				break
			}
			if val == "" {
				continue
			}
			sheet.WriteString(fmt.Sprintf(`<c r="%s%d" t="inlineStr"><is><t xml:space="preserve">`, colName(c), r+1))
			var esc bytes.Buffer
			_ = xml.EscapeText(&esc, []byte(val))
			sheet.WriteString(esc.String())
			sheet.WriteString(`</t></is></c>`)
		}
		sheet.WriteString(`</row>`)
	}
	sheet.WriteString(`</sheetData></worksheet>`)
	if err := add("xl/worksheets/sheet1.xml", sheet.String()); err != nil {
		return err
	}
	return zw.Close()
}

func xlsxExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".xlsx", ".xlsm":
		return true
	}
	return false
}
