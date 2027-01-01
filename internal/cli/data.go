package cli

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"invc/internal/store"
)

var csvHeader = []string{"name", "bin", "qty", "min", "value", "pkg", "part", "supplier", "source", "link", "notes", "cost", "dept", "sec"}

func (a *App) cmdTemplate() error {
	a.println(strings.Join(csvHeader, ","))
	a.println("Resistor 10k 1/4W,1101,50,10,10kΩ,0805,RC0805FR-0710KL,,,,,0.05,1,1")
	return nil
}

func headerIndex(header []string) map[string]int {
	idx := map[string]int{}
	for i, h := range header {
		h = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))
		switch h {
		case "cid", "id":
			idx["cid"] = i
		case "name", "item", "item name", "description", "part name", "component":
			idx["name"] = i
		case "bin", "bin number", "bin no", "location", "location code":
			idx["bin"] = i
		case "dept", "department":
			idx["dept"] = i
		case "sec", "section":
			idx["sec"] = i
		case "qty", "quantity", "count", "on hand", "stock":
			idx["qty"] = i
		case "min", "minimum", "min qty", "reorder", "reorder point":
			idx["min"] = i
		case "value", "rating":
			idx["value"] = i
		case "pkg", "package", "footprint":
			idx["pkg"] = i
		case "part", "part number", "part no", "sku", "mpn":
			idx["part"] = i
		case "supplier", "vendor":
			idx["supplier"] = i
		case "source", "where":
			idx["source"] = i
		case "link", "url":
			idx["link"] = i
		case "notes", "note", "comments":
			idx["notes"] = i
		case "cost", "unit cost", "price", "cost_cents":
			if h == "cost_cents" {
				idx["cost_cents"] = i
			} else {
				idx["cost"] = i
			}
		}
	}
	return idx
}

func cell(row []string, idx map[string]int, key string) string {
	i, ok := idx[key]
	if !ok || i < 0 || i >= len(row) {
		return ""
	}
	return csvUnguard(strings.TrimSpace(row[i]))
}

// csvGuard prevents spreadsheet formula injection when an exported text cell
// begins with a formula trigger. A literal leading apostrophe is doubled so the
// export/import round-trip remains lossless (csvUnguard reverses both forms).
func csvGuard(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r', '\'':
		return "'" + s
	}
	return s
}

func csvUnguard(s string) string {
	if strings.HasPrefix(s, "''") {
		return s[1:]
	}
	if strings.HasPrefix(s, "'") && len(s) > 1 {
		switch s[1] {
		case '=', '+', '-', '@', '\t', '\r':
			return s[1:]
		}
	}
	return s
}

func (a *App) cmdImport(args []string) error {
	if len(args) >= 1 && strings.EqualFold(args[0], "legacy") {
		return a.cmdImportLegacy(args[1:])
	}
	if len(args) != 1 {
		return errors.New("usage: import <file.csv|tsv|xlsx|xlsm> | import paste | import legacy <file.json> [confirm]")
	}
	path := args[0]
	var header []string
	var rows [][]string
	source := filepath.Base(path)
	if strings.EqualFold(path, "paste") {
		data, err := io.ReadAll(io.LimitReader(a.In, 64<<20+1))
		if err != nil {
			return err
		}
		if len(data) > 64<<20 {
			return errors.New("pasted data is too large (max 64 MiB)")
		}
		comma := ','
		if bytes.IndexByte(data, '\t') >= 0 {
			comma = '\t'
		}
		r := csv.NewReader(bufio.NewReader(bytes.NewReader(data)))
		r.Comma = comma
		r.FieldsPerRecord = -1
		r.LazyQuotes = true
		all, err := r.ReadAll()
		if err != nil {
			return fmt.Errorf("read pasted rows: %w", err)
		}
		if len(all) == 0 {
			return errors.New("nothing pasted")
		}
		header, rows = all[0], all[1:]
		source = "paste"
	} else if xlsxExt(path) {
		all, err := readXLSX(path)
		if err != nil {
			return err
		}
		if len(all) == 0 {
			return errors.New("xlsx sheet is empty")
		}
		header, rows = all[0], all[1:]
	} else {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		comma := ','
		if strings.EqualFold(filepath.Ext(path), ".tsv") || strings.EqualFold(filepath.Ext(path), ".tab") {
			comma = '\t'
		}
		r := csv.NewReader(bufio.NewReaderSize(f, 1<<20))
		r.Comma = comma
		r.FieldsPerRecord = -1
		r.LazyQuotes = true
		header, err = r.Read()
		if err != nil {
			return fmt.Errorf("read header: %w", err)
		}
		for {
			row, err := r.Read()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return fmt.Errorf("row %d: %w", len(rows)+2, err)
			}
			rows = append(rows, row)
		}
	}
	return a.importTable(header, rows, source)
}

func (a *App) importTable(header []string, rows [][]string, source string) error {
	idx := headerIndex(header)
	if _, ok := idx["name"]; !ok {
		return errors.New("no name column found (template shows the expected headers)")
	}
	existing, err := allItems(a, store.ItemQuery{Limit: store.MaxLimit})
	if err != nil {
		return err
	}
	reserved := map[int]bool{}
	for _, it := range existing {
		reserved[it.Bin] = true
	}
	var items []store.Item
	for i, row := range rows {
		line := i + 2
		name := cell(row, idx, "name")
		if name == "" {
			continue
		}
		it := store.Item{
			Name: name, Value: cell(row, idx, "value"), Pkg: cell(row, idx, "pkg"),
			Part: cell(row, idx, "part"), Supplier: cell(row, idx, "supplier"),
			Source: cell(row, idx, "source"), Link: cell(row, idx, "link"),
			Notes: cell(row, idx, "notes"),
		}
		if v := cell(row, idx, "qty"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return fmt.Errorf("row %d: qty %q is not a non-negative whole number", line, v)
			}
			it.Qty = n
		}
		if v := cell(row, idx, "min"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return fmt.Errorf("row %d: min %q is not a non-negative whole number", line, v)
			}
			it.Min = n
		}
		if v := cell(row, idx, "cost"); v != "" {
			c, err := parseCostCents(v)
			if err != nil {
				return fmt.Errorf("row %d: cost %q: %w", line, v, err)
			}
			it.CostCents = c
		} else if v := cell(row, idx, "cost_cents"); v != "" {
			c, err := strconv.ParseInt(v, 10, 64)
			if err != nil || c < 0 {
				return fmt.Errorf("row %d: cost_cents %q is not a non-negative whole number", line, v)
			}
			it.CostCents = c
		}
		classDept, classSec := -1, -1
		if v := cell(row, idx, "dept"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > 9 {
				return fmt.Errorf("row %d: dept %q must be a digit 0-9", line, v)
			}
			classDept = n
			it.ClassDept = &classDept
		}
		if v := cell(row, idx, "sec"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > 9 {
				return fmt.Errorf("row %d: sec %q must be a digit 0-9", line, v)
			}
			classSec = n
			it.ClassSec = &classSec
		}
		if v := cell(row, idx, "bin"); v != "" {
			b, ok := parseBin(v)
			if !ok {
				return fmt.Errorf("row %d: bin %q must be a 1-4 digit number", line, v)
			}
			it.Bin = b
		} else {
			dept, sec := classify(name)
			if classDept >= 0 {
				dept = classDept
			}
			if classSec >= 0 {
				sec = classSec
			}
			base := dept*1000 + sec*100
			b := base + 1
			for b < base+100 && reserved[b] {
				b++
			}
			if b >= base+100 {
				return fmt.Errorf("row %d: section %d%d is full", line, dept, sec)
			}
			it.Bin = b
		}
		reserved[it.Bin] = true
		items = append(items, it)
	}
	if len(items) == 0 {
		a.println("no rows to import")
		return nil
	}
	n, err := a.St.BulkAdd(a.ctx(), items, source)
	if err != nil {
		return err
	}
	a.printf("imported %d item%s as one undoable step — `undo` removes them all; `doctor` finds duplicates\n",
		n, plural(n))
	return nil
}
func (a *App) cmdExport(args []string) error {
	asXLSX := len(args) > 0 && args[0] != "-" && xlsxExt(args[0])
	var w io.Writer = a.Out
	var file *os.File
	if len(args) > 0 && args[0] != "-" {
		f, err := os.Create(args[0])
		if err != nil {
			return err
		}
		defer f.Close()
		file = f
		w = f
	} else if len(args) > 0 {
		w = a.Out
	}
	if len(args) > 1 {
		return errors.New("usage: export [file.csv|file.xlsx|-]")
	}
	items, err := allItems(a, store.ItemQuery{Sort: "bin", Limit: store.MaxLimit})
	if err != nil {
		return err
	}
	header := append([]string{"cid"}, csvHeader...)
	if asXLSX {
		rows := [][]string{header}
		for _, it := range items {
			rows = append(rows, []string{
				cidStr(it.CID), csvGuard(it.Name), strconv.Itoa(it.Bin), strconv.Itoa(it.Qty),
				strconv.Itoa(it.Min), csvGuard(it.Value), csvGuard(it.Pkg), csvGuard(it.Part),
				csvGuard(it.Supplier), csvGuard(it.Source), csvGuard(it.Link), csvGuard(it.Notes),
				formatCostCents(it.CostCents), strconv.Itoa(it.Dept()), strconv.Itoa(it.Section()),
			})
		}
		if err := writeXLSX(w, rows); err != nil {
			return err
		}
		if file != nil {
			a.printf("exported %d items to %s (xlsx)\n", len(items), args[0])
		}
		return nil
	}
	cw := csv.NewWriter(w)
	if err := cw.Write(header); err != nil {
		return err
	}
	for _, it := range items {
		rec := []string{
			cidStr(it.CID), csvGuard(it.Name), strconv.Itoa(it.Bin), strconv.Itoa(it.Qty),
			strconv.Itoa(it.Min), csvGuard(it.Value), csvGuard(it.Pkg), csvGuard(it.Part),
			csvGuard(it.Supplier), csvGuard(it.Source), csvGuard(it.Link), csvGuard(it.Notes),
			formatCostCents(it.CostCents), strconv.Itoa(it.Dept()), strconv.Itoa(it.Section()),
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return err
	}
	if file != nil {
		a.printf("exported %d items to %s\n", len(items), args[0])
	}
	return nil
}

func (a *App) cmdBackup(args []string) error {
	if len(args) > 1 {
		return errors.New("usage: backup [file.db]")
	}
	dest := ""
	if len(args) == 1 {
		dest = args[0]
	} else {
		live := a.St.Path()
		if strings.HasPrefix(live, "http://") || strings.HasPrefix(live, "https://") {
			return errors.New("backup must be run on the station holding the database (or pass an explicit path there)")
		}
		dir := filepath.Dir(live)
		base := strings.TrimSuffix(filepath.Base(live), filepath.Ext(live))
		stamp := time.Now().Format("20060102-150405")
		dest = filepath.Join(dir, base+"-backup-"+stamp+".db")
		for i := 1; ; i++ {
			if _, err := os.Stat(dest); errors.Is(err, os.ErrNotExist) {
				break
			}
			dest = filepath.Join(dir, fmt.Sprintf("%s-backup-%s-%d.db", base, stamp, i))
		}
	}
	if err := a.St.Backup(a.ctx(), dest); err != nil {
		return err
	}
	a.printf("backup written to %s (integrity-checked consistent copy; safe while the inventory is in use)\n", dest)
	return nil
}

func (a *App) cmdSet(args []string) error {
	if len(args) >= 2 {
		switch strings.ToLower(args[0]) {
		case "dept", "department":
			n, err := strconv.Atoi(args[1])
			if err != nil || n < 0 || n > 9 {
				return errors.New("department must be 0-9")
			}
			label := strings.TrimSpace(strings.Join(args[2:], " "))
			if label == "" {
				return errors.New("usage: set dept <0-9> <label>")
			}
			if err := a.St.SetDept(a.ctx(), n, label); err != nil {
				return err
			}
			a.printf("department %d renamed to %s\n", n, label)
			return nil
		case "section", "shelf":
			code := args[1]
			if len(code) != 2 || !allDigits(code) {
				return errors.New("section code must be two digits, e.g. 15")
			}
			label := strings.TrimSpace(strings.Join(args[2:], " "))
			if label == "-" {
				label = ""
			}
			if err := a.St.SetSection(a.ctx(), code, label); err != nil {
				return err
			}
			if label == "" {
				a.printf("section %s cleared\n", code)
			} else {
				a.printf("section %s renamed to %s\n", code, label)
			}
			return nil
		}
	}
	return errors.New("usage: set dept <0-9> <label>  |  set section <code> <label|->")
}

// â”€â”€ labels â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

func (a *App) cmdLabels(args []string) error {
	outPath := ""
	byID := false
	barcode := "qr"
	labelW, labelH := "62mm", "29mm"
	var rest []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-o" || arg == "--out":
			if i+1 >= len(args) {
				return errors.New("-o needs a file path")
			}
			outPath = args[i+1]
			i++
		case strings.HasPrefix(arg, "--out="):
			outPath = strings.TrimPrefix(arg, "--out=")
		case arg == "--items" || arg == "--by-id":
			byID = true
		case arg == "--code128":
			barcode = "code128"
		case arg == "--both":
			barcode = "both"
		case arg == "--barcode" && i+1 < len(args):
			barcode = strings.ToLower(args[i+1])
			i++
		case strings.HasPrefix(arg, "--barcode="):
			barcode = strings.ToLower(strings.TrimPrefix(arg, "--barcode="))
		case arg == "--size" && i+1 < len(args):
			w, h, err := parseLabelSize(args[i+1])
			if err != nil {
				return err
			}
			labelW, labelH = w, h
			i++
		default:
			rest = append(rest, arg)
		}
	}
	if barcode != "qr" && barcode != "code128" && barcode != "both" {
		return errors.New("--barcode must be qr, code128 or both")
	}
	scope := ""
	if len(rest) > 1 {
		return errors.New("usage: labels [scope] [--items] [--barcode qr|code128|both] [--size WxH] [-o file.html]")
	}
	if len(rest) == 1 {
		scope = rest[0]
	}

	var items []store.Item
	var err error
	binSet := map[int]bool{}
	q := store.ItemQuery{Sort: "bin", Limit: store.MaxLimit}
	if scope != "" {
		if scopeBin, ok := parseBin(scope); ok && len(strings.TrimPrefix(scope, "@")) == 4 {
			binSet[scopeBin] = true
			page, err := a.St.Items(a.ctx(), store.ItemQuery{Bin: &scopeBin, Limit: 200})
			if err != nil {
				return err
			}
			items = page.Rows
		} else {
			if err := applyScope(&q, scope); err != nil {
				return err
			}
			items, err = allItems(a, q)
			if err != nil {
				return err
			}
		}
	} else {
		items, err = allItems(a, q)
		if err != nil {
			return err
		}
	}
	byBin := map[int][]store.Item{}
	for _, it := range items {
		byBin[it.Bin] = append(byBin[it.Bin], it)
		binSet[it.Bin] = true
	}
	depts, _ := a.St.Depts(a.ctx())
	dlabel := map[int]string{}
	for _, d := range depts {
		dlabel[d.N] = d.Label
	}
	secs, _ := a.St.Sections(a.ctx(), -1)
	slabel := map[string]string{}
	for _, s := range secs {
		slabel[s.Code] = s.Label
	}

	var b strings.Builder
	b.WriteString("<!doctype html><html lang=\"en\"><head><meta charset=\"utf-8\">")
	b.WriteString("<title>INVC labels</title><style>")
	b.WriteString("@page{margin:8mm}body{font:11px/1.25 ui-monospace,Consolas,monospace;color:#111;background:#fff;margin:0}")
	b.WriteString("h1{font-size:15px;margin:0 0 8px}.grid{display:flex;flex-wrap:wrap;gap:3mm}")
	b.WriteString(".lbl{display:flex;gap:2mm;align-items:center;width:" + labelW + ";min-height:" + labelH + ";box-sizing:border-box;border:1px solid #111;padding:2mm;page-break-inside:avoid}")
	b.WriteString(".lbl svg{width:24mm;height:24mm;flex:none}.lbl svg.bc{width:44mm;height:12mm;flex:none}.bno{font-size:18px;font-weight:bold}.sec{font-size:9px;text-transform:uppercase}")
	b.WriteString(".contents{font-size:8px;color:#333;overflow:hidden;max-height:3.6em}</style></head><body>")

	if byID {
		if len(items) == 0 {
			a.println("no items to label")
			return nil
		}
		sort.Slice(items, func(i, j int) bool { return items[i].CID < items[j].CID })
		fmt.Fprintf(&b, "<h1>ITEM LABELS - %d label%s</h1><div class=\"grid\">", len(items), plural(len(items)))
		for _, it := range items {
			sec := slabel[fmt.Sprintf("%d%d", it.Dept(), it.Section())]
			if sec == "" {
				sec = dlabel[it.Dept()]
			}
			contents := fmt.Sprintf("bin %04d / qty %d / %s", it.Bin, it.Qty, it.Name)
			left := ""
			if barcode == "qr" || barcode == "both" {
				left += qrSVG(cidStr(it.CID))
			}
			bc := ""
			if barcode == "code128" || barcode == "both" {
				bc = code128SVG(cidStr(it.CID), 2, 30)
			}
			fmt.Fprintf(&b, "<div class=\"lbl\">%s<div><div class=\"bno\">%s</div><div class=\"sec\">%s</div><div class=\"contents\">%s</div>%s</div></div>",
				left, html.EscapeString(cidStr(it.CID)),
				html.EscapeString(sec), html.EscapeString(contents), bc)
		}
		b.WriteString("</div><p style=\"font-size:8px;margin-top:8px\">scan the QR as C-### with invc scan or the /scan page - INVC</p></body></html>")
		return a.writeLabels(b.String(), outPath, len(items), "item")
	}

	if len(binSet) == 0 {
		a.println("no bins to label")
		return nil
	}
	bins := make([]int, 0, len(binSet))
	for bin := range binSet {
		bins = append(bins, bin)
	}
	sort.Ints(bins)

	fmt.Fprintf(&b, "<h1>BIN LABELS - %d label%s</h1><div class=\"grid\">", len(bins), plural(len(bins)))
	for _, bin := range bins {
		contains := byBin[bin]
		sec := slabel[fmt.Sprintf("%d%d", bin/1000, (bin/100)%10)]
		if sec == "" {
			sec = dlabel[bin/1000]
		}
		names := make([]string, 0, len(contains))
		for _, it := range contains {
			names = append(names, it.Name)
		}
		payload := fmt.Sprintf("INV:%04d", bin)
		left := ""
		if barcode == "qr" || barcode == "both" {
			left += qrSVG(payload)
		}
		bc := ""
		if barcode == "code128" || barcode == "both" {
			bc = code128SVG(payload, 2, 30)
		}
		fmt.Fprintf(&b, "<div class=\"lbl\">%s<div><div class=\"bno\">%04d</div><div class=\"sec\">%s</div><div class=\"contents\">%s</div>%s</div></div>",
			left, bin, html.EscapeString(sec), html.EscapeString(strings.Join(names, " / ")), bc)
	}
	b.WriteString("</div><p style=\"font-size:8px;margin-top:8px\">scan with invc scan, the /scan page, or type the bin - INVC</p></body></html>")
	return a.writeLabels(b.String(), outPath, len(bins), "bin")
}

func parseLabelSize(s string) (string, string, error) {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(s)), "x")
	if len(parts) != 2 {
		return "", "", errors.New("--size must look like 62x29 (millimetres)")
	}
	var w, h float64
	if _, err := fmt.Sscanf(parts[0], "%f", &w); err != nil {
		return "", "", errors.New("--size width must be a number")
	}
	if _, err := fmt.Sscanf(parts[1], "%f", &h); err != nil {
		return "", "", errors.New("--size height must be a number")
	}
	if w < 30 || w > 150 || h < 18 || h > 120 {
		return "", "", errors.New("--size must be within 30-150mm wide and 18-120mm high")
	}
	return fmt.Sprintf("%.1fmm", w), fmt.Sprintf("%.1fmm", h), nil
}

func (a *App) writeLabels(htmlOut, outPath string, count int, kind string) error {
	if outPath == "" {
		_, err := io.WriteString(a.Out, htmlOut)
		return err
	}
	if err := os.WriteFile(outPath, []byte(htmlOut), 0o644); err != nil {
		return err
	}
	a.printf("wrote %d %s label%s to %s\n", count, kind, plural(count), outPath)
	return nil
}

func (a *App) cmdScan(args []string) error {
	action := "info"
	qty := 1
	actual := 0
	hasActual := false
	watch := false
	var positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--action" && i+1 < len(args):
			action = strings.ToLower(args[i+1])
			i++
		case strings.HasPrefix(arg, "--action="):
			action = strings.ToLower(strings.TrimPrefix(arg, "--action="))
		case arg == "--qty" && i+1 < len(args):
			n, err := strconv.Atoi(args[i+1])
			if err != nil || n <= 0 {
				return errors.New("--qty must be a positive number")
			}
			qty = n
			i++
		case strings.HasPrefix(arg, "--qty="):
			n, err := strconv.Atoi(strings.TrimPrefix(arg, "--qty="))
			if err != nil || n <= 0 {
				return errors.New("--qty must be a positive number")
			}
			qty = n
		case arg == "--watch" || arg == "-w":
			watch = true
		case arg == "--actual" && i+1 < len(args):
			n, err := strconv.Atoi(args[i+1])
			if err != nil || n < 0 {
				return errors.New("--actual must be a non-negative number")
			}
			actual, hasActual = n, true
			i++
		default:
			positional = append(positional, arg)
		}
	}
	if action != "info" && action != "take" && action != "stock" && action != "count" {
		return fmt.Errorf("unknown scan action %q (info, take, stock, count)", action)
	}
	code := strings.TrimSpace(strings.Join(positional, " "))
	if code == "" {
		if a.IsTTY && !watch {
			return errors.New("usage: scan <code>  (or pipe scan codes on stdin, or use --watch for a continuous scanner loop)")
		}
		sc := bufio.NewScanner(a.In)
		sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			if err := a.scanOne(line, action, qty, actual, hasActual); err != nil {
				a.printf("error: %v\n", err)
			}
		}
		return sc.Err()
	}
	return a.scanOne(code, action, qty, actual, hasActual)
}

func (a *App) scanOne(code, action string, qty, actual int, hasActual bool) error {
	res, err := resolveScanCode(a, code)
	if err != nil {
		return err
	}
	if res.Kind == "empty" {
		a.printf("%s\n", res.Message)
		return nil
	}
	var target *store.Item
	switch res.Kind {
	case "item":
		target = res.Item
		a.printItem(*target)
	case "bin":
		a.printf("bin %04d  (%d item%s)\n", res.Bin, len(res.Items), plural(len(res.Items)))
		a.printItems(res.Items)
		if len(res.Items) == 1 {
			target = &res.Items[0]
		}
	}
	if action == "info" {
		return nil
	}
	if target == nil {
		return fmt.Errorf("bin %04d holds %d items â€” take/stock/count needs a C-ID label or a single-item bin", res.Bin, len(res.Items))
	}
	if action == "count" {
		if !hasActual {
			return errors.New("count via scan needs --actual <quantity>")
		}
		out, err := a.St.RecordCount(a.ctx(), target.CID, actual, "scan")
		if err != nil {
			return err
		}
		a.printf("counted %s %s: %d (was %d)\n", cidStr(out.CID), out.Name, out.Qty, target.Qty)
		return nil
	}
	delta := qty
	if action == "take" {
		delta = -qty
	}
	out, err := a.St.AdjustQty(a.ctx(), target.CID, delta)
	if err != nil {
		return err
	}
	a.printf("%s %d: %s %s now qty %d\n", action, qty, cidStr(out.CID), out.Name, out.Qty)
	return nil
}
