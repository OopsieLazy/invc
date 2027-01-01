package cli

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"invc/internal/config"
	"invc/internal/store"
)

func allItems(a *App, q store.ItemQuery) ([]store.Item, error) {
	var out []store.Item
	for {
		page, err := a.St.Items(a.ctx(), q)
		if err != nil {
			return nil, err
		}
		out = append(out, page.Rows...)
		if page.NextCursor != "" && (q.Sort == "" || q.Sort == "bin") && !q.Approx && !q.Desc {
			// Continue shelf-order exports with keyset pages and skip re-counting;
			// deep OFFSET would rescan the index for every chunk on a full shop.
			q.Cursor = page.NextCursor
			q.Offset = 0
			q.SkipCount = true
			if q.Limit == 0 {
				q.Limit = store.MaxLimit
			}
			continue
		}
		if q.SkipCount {
			break
		}
		if len(page.Rows) == 0 || len(out) >= page.Total || page.Capped || q.Offset > 10_000_000 {
			break
		}
		q.Offset += len(page.Rows)
		if q.Limit == 0 {
			q.Limit = store.MaxLimit
		}
	}
	return out, nil
}

func takeFlag(args []string, name string) (value string, rest []string, ok bool, err error) {
	prefix := "--" + name
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == prefix {
			if i+1 >= len(args) {
				return "", nil, false, fmt.Errorf("%s needs a value", prefix)
			}
			return args[i+1], append(append([]string{}, args[:i]...), args[i+2:]...), true, nil
		}
		if strings.HasPrefix(arg, prefix+"=") {
			return strings.TrimPrefix(arg, prefix+"="),
				append(append([]string{}, args[:i]...), args[i+1:]...), true, nil
		}
	}
	return "", args, false, nil
}

func takeBoolFlag(args []string, name string) (rest []string, ok bool) {
	prefix := "--" + name
	for i, arg := range args {
		if arg == prefix {
			return append(append([]string{}, args[:i]...), args[i+1:]...), true
		}
	}
	return args, false
}

func (a *App) cmdAdd(args []string) error {
	var err error
	value, args, _, err := takeFlag(args, "value")
	if err != nil {
		return err
	}
	pkg, args, _, err := takeFlag(args, "pkg")
	if err != nil {
		return err
	}
	part, args, _, err := takeFlag(args, "part")
	if err != nil {
		return err
	}
	supplier, args, _, err := takeFlag(args, "supplier")
	if err != nil {
		return err
	}
	source, args, _, err := takeFlag(args, "source")
	if err != nil {
		return err
	}
	link, args, _, err := takeFlag(args, "link")
	if err != nil {
		return err
	}
	notes, args, _, err := takeFlag(args, "notes")
	if err != nil {
		return err
	}
	minRaw, args, hasMin, err := takeFlag(args, "min")
	if err != nil {
		return err
	}
	qtyRaw, args, hasQty, err := takeFlag(args, "qty")
	if err != nil {
		return err
	}
	costRaw, args, hasCost, err := takeFlag(args, "cost")
	if err != nil {
		return err
	}
	deptRaw, args, hasDept, err := takeFlag(args, "dept")
	if err != nil {
		return err
	}
	secRaw, args, hasSec, err := takeFlag(args, "section")
	if err != nil {
		return err
	}
	if secAlias, rest, hasAlias, aerr := takeFlag(args, "sec"); aerr != nil {
		return aerr
	} else if hasAlias {
		if hasSec {
			return errors.New("use only one of --section or --sec")
		}
		hasSec, secRaw, args = true, secAlias, rest
	}
	classDept, classSec := -1, -1
	if hasDept {
		n, perr := strconv.Atoi(deptRaw)
		if perr != nil || n < 0 || n > 9 {
			return fmt.Errorf("--dept must be a department digit 0-9, got %q", deptRaw)
		}
		classDept = n
	}
	if hasSec {
		n, perr := strconv.Atoi(secRaw)
		if perr != nil || n < 0 || n > 9 {
			return fmt.Errorf("--section must be a section digit 0-9, got %q", secRaw)
		}
		classSec = n
	}

	qty := 1
	if hasQty {
		qty, err = strconv.Atoi(qtyRaw)
		if err != nil || qty < 0 {
			return fmt.Errorf("--qty must be a non-negative number, got %q", qtyRaw)
		}
	}
	min := 0
	if hasMin {
		min, err = strconv.Atoi(minRaw)
		if err != nil || min < 0 {
			return fmt.Errorf("--min must be a non-negative number, got %q", minRaw)
		}
	}
	var costCents int64
	if hasCost {
		costCents, err = parseCostCents(costRaw)
		if err != nil {
			return fmt.Errorf("--cost: %w", err)
		}
	}

	var nameParts []string
	var bin *int
	for i := 0; i < len(args); i++ {
		tok := args[i]
		if strings.HasPrefix(tok, "@") {
			b, ok := parseBin(tok)
			if !ok {
				return fmt.Errorf("@bin must be a 1-4 digit bin number, got %q", tok)
			}
			bin = &b
			continue
		}
		low := strings.ToLower(tok)
		if strings.HasPrefix(low, "x") && len(low) > 1 && allDigits(low[1:]) {
			n, _ := strconv.Atoi(low[1:])
			qty = n
			continue
		}
		if (low == "x" || low == "*") && i+1 < len(args) && allDigits(args[i+1]) {
			n, _ := strconv.Atoi(args[i+1])
			qty = n
			i++
			continue
		}
		nameParts = append(nameParts, tok)
	}
	name := strings.TrimSpace(strings.Join(nameParts, " "))
	if name == "" {
		return errors.New("add needs a name: add \"10k resistor\" x50")
	}
	it := store.Item{
		Name: name, Qty: qty, Min: min, CostCents: costCents, Value: value, Pkg: pkg, Part: part,
		Supplier: supplier, Source: source, Link: link, Notes: notes,
	}
	guessDept, guessSec := classify(name)
	targetDept, targetSec := guessDept, guessSec
	if hasDept {
		targetDept = classDept
	}
	if hasSec {
		targetSec = classSec
	}
	// Work out the requested classification before matching duplicates. Items
	// with the same name/bin but a different explicit dept/section are different
	// classifications and must not silently merge into each other.
	finalDept, finalSec := targetDept, targetSec
	if bin != nil {
		finalDept, finalSec = *bin/1000, (*bin/100)%10
		if hasDept {
			finalDept = classDept
		}
		if hasSec {
			finalSec = classSec
		}
	}
	// If this is the exact same normalized name, physical bin/section and
	// classification, stock the existing item instead of creating a duplicate.
	nameKey := store.Norm(strings.TrimSpace(name))
	var existing []store.Item
	if bin != nil {
		b := *bin
		existing, err = a.exactItemsInQuery(store.ItemQuery{Bin: &b}, nameKey)
	} else {
		existing, err = a.exactItemsInQuery(store.ItemQuery{Dept: &targetDept, Sec: &targetSec}, nameKey)
	}
	if err != nil {
		return err
	}
	var matched []store.Item
	for _, cand := range existing {
		if cand.Dept() == finalDept && cand.Section() == finalSec {
			matched = append(matched, cand)
		}
	}
	if len(matched) > 0 {
		out, err := a.St.AdjustQty(a.ctx(), matched[0].CID, qty)
		if err != nil {
			return err
		}
		a.printItem(out)
		return nil
	}
	if bin == nil {
		next, err := a.St.NextFreeBin(a.ctx(), targetDept, targetSec)
		if err != nil {
			return err
		}
		it.Bin = next
	} else {
		it.Bin = *bin
	}
	if it.Bin < 0 || it.Bin > 9999 {
		return errors.New("bin must be a 4-digit number (0-9999)")
	}
	it.SetClassification(finalDept, finalSec)
	out, err := a.St.AddItem(a.ctx(), it)
	if err != nil {
		return err
	}
	a.printItem(out)
	return nil
}

// exactItemsInQuery pages shelf-order results and keeps items whose normalized
// name exactly matches key. It is used by add's same-bin stock shortcut; a
// section/bin usually holds few rows, and paging keeps it correct even if not.
func (a *App) exactItemsInQuery(q store.ItemQuery, key string) ([]store.Item, error) {
	q.Sort = "bin"
	if q.Limit == 0 {
		q.Limit = store.MaxLimit
	}
	var out []store.Item
	for {
		page, err := a.St.Items(a.ctx(), q)
		if err != nil {
			return nil, err
		}
		for _, it := range page.Rows {
			if store.Norm(strings.TrimSpace(it.Name)) == key {
				out = append(out, it)
			}
		}
		if page.NextCursor == "" {
			return out, nil
		}
		q.Cursor = page.NextCursor
		q.Offset = 0
		q.SkipCount = true
	}
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (a *App) cmdAdjust(args []string, sign int) error {
	if len(args) != 2 {
		if sign < 0 {
			return errors.New("usage: take <C-ID|bin> <n>")
		}
		return errors.New("usage: stock <C-ID|bin> <n>")
	}
	n, err := strconv.Atoi(args[1])
	if err != nil || n <= 0 {
		return fmt.Errorf("quantity must be a positive whole number, got %q", args[1])
	}
	it, err := a.resolveItem(args[0])
	if err != nil {
		return err
	}
	out, err := a.St.AdjustQty(a.ctx(), it.CID, sign*n)
	if err != nil {
		return err
	}
	a.printItem(out)
	return nil
}

func (a *App) cmdFindText(text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return errors.New("search what? give a word or fragment")
	}
	page, err := a.St.Items(a.ctx(), store.ItemQuery{Search: text, Limit: 100, Sort: "bin"})
	if err != nil {
		return err
	}
	if len(page.Rows) == 0 {
		a.printf("no matches for %q\n", text)
		return nil
	}
	a.printItems(page.Rows)
	if page.Total > len(page.Rows) || page.Capped {
		a.printf("(%d of %d matches)\n", len(page.Rows), page.Total)
	}
	return nil
}

func (a *App) cmdList(args []string, overview bool) error {
	q := store.ItemQuery{Sort: "bin", Limit: 200}
	scope := ""
	var terms []string
	for _, arg := range args {
		if arg == "--all" {
			q.Limit = store.MaxLimit
			continue
		}
		if scope == "" && (allDigits(strings.TrimPrefix(arg, "@")) || strings.HasPrefix(arg, "@")) {
			scope = arg
			continue
		}
		terms = append(terms, arg)
	}
	if len(terms) > 0 {
		q.Search = strings.Join(terms, " ")
	}
	if err := applyScope(&q, scope); err != nil {
		return err
	}
	page, err := a.St.Items(a.ctx(), q)
	if err != nil {
		return err
	}
	if len(page.Rows) == 0 {
		if q.Bin != nil {
			a.printf("bin %04d is empty — add <name> @%04d\n", *q.Bin, *q.Bin)
		} else if q.Search != "" {
			a.printf("no matches for %q\n", q.Search)
		} else {
			a.println("inventory is empty — add <name> [xN]")
		}
		return nil
	}
	a.printItems(page.Rows)
	if page.Total > len(page.Rows) || page.Capped {
		a.printf("(%d of %d; use --all or a scope like list 1101)\n", len(page.Rows), page.Total)
	}
	return nil
}

func (a *App) cmdLow(args []string) error {
	q := store.ItemQuery{LowSet: true, Sort: "bin", Limit: 200}
	scope := ""
	for _, arg := range args {
		if allDigits(strings.TrimPrefix(arg, "@")) || strings.HasPrefix(arg, "@") {
			scope = arg
		}
	}
	if err := applyScope(&q, scope); err != nil {
		return err
	}
	page, err := a.St.Items(a.ctx(), q)
	if err != nil {
		return err
	}
	if len(page.Rows) == 0 {
		a.println("nothing at or below minimum")
		return nil
	}
	a.printItems(page.Rows)
	if page.Total > len(page.Rows) || page.Capped {
		a.printf("(%d of %d low)\n", len(page.Rows), page.Total)
	}
	return nil
}

func (a *App) cmdBins() error {
	items, err := allItems(a, store.ItemQuery{Sort: "bin", Limit: store.MaxLimit})
	if err != nil {
		return err
	}
	if len(items) == 0 {
		a.println("no bins yet")
		return nil
	}
	type agg struct {
		count, qty int
		name       string
	}
	bins := map[int]*agg{}
	add := func(bin, qty int, name string) {
		x := bins[bin]
		if x == nil {
			x = &agg{name: name}
			bins[bin] = x
		}
		x.count++
		x.qty += qty
	}
	for _, it := range items {
		locs, lerr := a.St.Locations(a.ctx(), it.CID)
		if lerr != nil || len(locs) == 0 {
			add(it.Bin, it.Qty, it.Name)
			continue
		}
		for _, l := range locs {
			add(l.Bin, l.Qty, it.Name)
		}
	}
	keys := make([]int, 0, len(bins))
	for b := range bins {
		keys = append(keys, b)
	}
	sort.Ints(keys)
	for _, b := range keys {
		x := bins[b]
		a.printf("%04d  %3d item%s  %5d pcs  %s\n", b, x.count, plural(x.count), x.qty, x.name)
	}
	return nil
}

func (a *App) cmdMap() error {
	depts, err := a.St.Depts(a.ctx())
	if err != nil {
		return err
	}
	secs, err := a.St.Sections(a.ctx(), -1)
	if err != nil {
		return err
	}
	byDept := map[int][]store.Section{}
	for _, s := range secs {
		byDept[s.Dept] = append(byDept[s.Dept], s)
	}
	for _, d := range depts {
		a.printf("%d  %-34s %d items | %d pcs\n", d.N, d.Label, d.Items, d.Qty)
		for _, s := range byDept[d.N] {
			a.printf("   %s  %-30s %d items\n", s.Code, s.Label, s.Items)
		}
	}
	return nil
}

func (a *App) cmdInfo(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: info <C-ID|bin>")
	}
	ref := args[0]
	if bin, ok := parseBin(ref); ok && len(strings.TrimPrefix(ref, "@")) == 4 {
		page, err := a.St.Items(a.ctx(), store.ItemQuery{Bin: &bin, Limit: 200})
		if err != nil {
			return err
		}
		a.printf("bin %04d  (%d item%s)\n", bin, len(page.Rows), plural(len(page.Rows)))
		if len(page.Rows) == 0 {
			a.printf("empty — add <name> @%04d\n", bin)
			return nil
		}
		a.printItems(page.Rows)
		return nil
	}
	it, err := a.resolveItem(ref)
	if err != nil {
		return err
	}
	depts, _ := a.St.Depts(a.ctx())
	dlabel := ""
	for _, d := range depts {
		if d.N == it.Dept() {
			dlabel = d.Label
		}
	}
	secs, _ := a.St.Sections(a.ctx(), it.Dept())
	slabel := ""
	for _, s := range secs {
		if s.Digit == it.Section() {
			slabel = s.Label
		}
	}
	a.printf("%s  %s\n", cidStr(it.CID), it.Name)
	a.printf("  bin      %04d\n", it.Bin)
	a.printf("  class    %d / %d  %s / %s\n", it.Dept(), it.Section(), dlabel, slabel)
	if locs, lerr := a.St.Locations(a.ctx(), it.CID); lerr == nil && len(locs) > 1 {
		parts := make([]string, 0, len(locs))
		for _, l := range locs {
			parts = append(parts, fmt.Sprintf("%04d=%d", l.Bin, l.Qty))
		}
		a.printf("  locations %s\n", strings.Join(parts, "  "))
	}
	state := "ok"
	if it.Low() {
		state = "LOW"
	}
	a.printf("  qty      %d   min %d   %s\n", it.Qty, it.Min, state)
	if it.Value != "" {
		a.printf("  value    %s\n", it.Value)
	}
	if it.Pkg != "" {
		a.printf("  package  %s\n", it.Pkg)
	}
	if it.Part != "" {
		a.printf("  part     %s\n", it.Part)
	}
	if it.Supplier != "" {
		a.printf("  supplier %s\n", it.Supplier)
	}
	if it.Source != "" {
		a.printf("  source   %s\n", it.Source)
	}
	if it.Link != "" {
		a.printf("  link     %s\n", it.Link)
	}
	if it.Notes != "" {
		a.printf("  notes    %s\n", it.Notes)
	}
	if flds, ferr := a.St.ItemFields(a.ctx(), it.CID); ferr == nil && len(flds) > 0 {
		parts := make([]string, 0, len(flds))
		for _, f := range flds {
			parts = append(parts, f.Key+"="+f.Value)
		}
		a.printf("  fields   %s\n", strings.Join(parts, "  "))
	}
	if tags, terr := a.St.Tags(a.ctx(), it.CID); terr == nil && len(tags) > 0 {
		a.printf("  tags     %s\n", strings.Join(tags, " "))
	}
	if it.CountedAt != nil {
		a.printf("  counted  %s\n", fmtTime(*it.CountedAt))
	}
	a.printf("  added    %s\n", fmtTime(it.CreatedAt))
	a.printf("  updated  %s\n", fmtTime(it.UpdatedAt))
	cid := it.CID
	page, err := a.St.Log(a.ctx(), store.LogQuery{CID: &cid, Limit: 5})
	if err == nil && len(page.Rows) > 0 {
		a.println("  recent:")
		for _, e := range page.Rows {
			a.printf("    %s  %s\n", fmtTime(e.TS), e.Text)
		}
	}
	return nil
}

func fmtTime(ms int64) string {
	return time.UnixMilli(ms).Format("2006-01-02 15:04")
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func (a *App) cmdMove(args []string) error {
	if len(args) != 2 && len(args) != 3 {
		return errors.New("usage: move <C-ID> <bin> [qty]")
	}
	bin, ok := parseBin(args[1])
	if !ok {
		return fmt.Errorf("bin must be a 1-4 digit number, got %q", args[1])
	}
	it, err := a.resolveItem(args[0])
	if err != nil {
		return err
	}
	if len(args) == 3 {
		qty, err := strconv.Atoi(args[2])
		if err != nil || qty <= 0 {
			return fmt.Errorf("move quantity must be a positive whole number, got %q", args[2])
		}
		out, err := a.St.MoveStock(a.ctx(), it.CID, it.Bin, bin, qty)
		if err != nil {
			return err
		}
		a.printf("moved %d x %s from bin %04d to bin %04d\n", qty, cidStr(out.CID), it.Bin, bin)
		a.printItem(out)
		return nil
	}
	out, err := a.St.UpdateItem(a.ctx(), it.CID, map[string]any{"bin": bin})
	if err != nil {
		return err
	}
	a.printf("moved %s to bin %04d\n", cidStr(out.CID), out.Bin)
	a.printItem(out)
	return nil
}

func (a *App) cmdLocations(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: locations <C-ID>")
	}
	it, err := a.resolveItem(args[0])
	if err != nil {
		return err
	}
	locs, err := a.St.Locations(a.ctx(), it.CID)
	if err != nil {
		return err
	}
	a.printf("%s %s: %d pcs across %d location%s\n", cidStr(it.CID), it.Name, it.Qty, len(locs), plural(len(locs)))
	for _, l := range locs {
		mark := ""
		if l.Bin == it.Bin {
			mark = "  primary"
		}
		a.printf("  %04d  %5d%s\n", l.Bin, l.Qty, mark)
	}
	return nil
}

func (a *App) cmdSplit(args []string) error {
	if len(args) != 3 {
		return errors.New("usage: split <C-ID> <bin> <qty>")
	}
	bin, ok := parseBin(args[1])
	if !ok {
		return fmt.Errorf("bin must be a 1-4 digit number, got %q", args[1])
	}
	qty, err := strconv.Atoi(args[2])
	if err != nil || qty <= 0 {
		return fmt.Errorf("split quantity must be a positive whole number, got %q", args[2])
	}
	it, err := a.resolveItem(args[0])
	if err != nil {
		return err
	}
	out, err := a.St.SplitStock(a.ctx(), it.CID, bin, qty)
	if err != nil {
		return err
	}
	a.printf("split %d x %s from bin %04d to bin %04d \u2014 undo restores one bin\n", qty, cidStr(out.CID), it.Bin, bin)
	a.printItem(out)
	return nil
}

var editableFields = map[string]bool{
	"name": true, "bin": true, "dept": true, "section": true, "qty": true, "min": true, "cost": true,
	"value": true, "pkg": true, "part": true, "supplier": true, "source": true, "link": true, "notes": true,
}

func (a *App) cmdEdit(args []string) error {
	if len(args) < 2 {
		return errors.New("usage: edit <C-ID> field=value [field=value ...]")
	}
	it, err := a.resolveItem(args[0])
	if err != nil {
		return err
	}
	patch := map[string]any{}
	rest := args[1:]
	for i := 0; i < len(rest); i++ {
		kv := rest[i]
		key, val, hasEq := strings.Cut(kv, "=")
		if !hasEq {
			// also accept `field value` pairs
			if i+1 >= len(rest) {
				return fmt.Errorf("expected field=value, got %q", kv)
			}
			key, val = kv, rest[i+1]
			i++
		}
		key = strings.ToLower(strings.TrimSpace(key))
		if !editableFields[key] {
			return fmt.Errorf("field %q is not editable (allowed: bin dept section qty min cost value pkg part supplier source link notes name)", key)
		}
		switch key {
		case "bin":
			b, ok := parseBin(val)
			if !ok {
				return fmt.Errorf("bin must be a 1-4 digit number, got %q", val)
			}
			patch[key] = b
		case "dept", "section":
			n, err := strconv.Atoi(val)
			if err != nil || n < 0 || n > 9 {
				return fmt.Errorf("%s must be a digit 0-9, got %q", key, val)
			}
			if key == "dept" {
				patch["class_dept"] = n
			} else {
				patch["class_sec"] = n
			}
		case "cost":
			c, err := parseCostCents(val)
			if err != nil {
				return fmt.Errorf("cost: %w", err)
			}
			patch["cost_cents"] = c
		case "qty", "min":
			n, err := strconv.Atoi(val)
			if err != nil || n < 0 {
				return fmt.Errorf("%s must be a non-negative whole number, got %q", key, val)
			}
			patch[key] = n
		case "name":
			if strings.TrimSpace(val) == "" {
				return errors.New("name cannot be empty")
			}
			patch[key] = strings.TrimSpace(val)
		default:
			patch[key] = val
		}
	}
	out, err := a.St.UpdateItem(a.ctx(), it.CID, patch)
	if err != nil {
		return err
	}
	a.printItem(out)
	return nil
}

func (a *App) cmdDelete(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: del <C-ID>")
	}
	it, err := a.resolveItem(args[0])
	if err != nil {
		return err
	}
	if err := a.St.DeleteItem(a.ctx(), it.CID); err != nil {
		return err
	}
	a.printf("deleted %s %s — `undo` restores it with the same id\n", cidStr(it.CID), it.Name)
	return nil
}

func (a *App) cmdUndo() error {
	e, err := a.St.Undo(a.ctx())
	if errors.Is(err, store.ErrNotFound) {
		a.println("nothing to undo")
		return nil
	}
	if err != nil {
		return err
	}
	a.printf("undid: %s\n", e.Text)
	return nil
}

func (a *App) cmdRedo() error {
	e, err := a.St.Redo(a.ctx())
	if errors.Is(err, store.ErrNotFound) {
		a.println("nothing to redo")
		return nil
	}
	if err != nil {
		return err
	}
	a.printf("redid: %s\n", e.Text)
	return nil
}

func (a *App) cmdRecent(args []string) error {
	q := store.LogQuery{Limit: 20}
	var by string
	var ref string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "export" {
			return errors.New("log export is not part of the minimal CLI; pipe `recent 1000` to a file instead")
		}
		if arg == "by" && i+1 < len(args) {
			by = args[i+1]
			i++
			continue
		}
		if n, err := strconv.Atoi(arg); err == nil && n > 0 {
			if n > 1000 {
				n = 1000
			}
			q.Limit = n
			continue
		}
		ref = arg
	}
	q.Operator = by
	if ref != "" {
		if cid, ok := parseCID(ref); ok {
			q.CID = &cid
		} else if n, err := strconv.ParseInt(ref, 10, 64); err == nil && n > 0 {
			q.CID = &n
		} else {
			return fmt.Errorf("recent expects [n], 'by <name>', or a C-ID; got %q", ref)
		}
	}
	page, err := a.St.Log(a.ctx(), q)
	if err != nil {
		return err
	}
	if len(page.Rows) == 0 {
		a.println("no activity yet")
		return nil
	}
	for _, e := range page.Rows {
		who := e.Operator
		if who == "" {
			who = "-"
		}
		flags := ""
		if e.Undone {
			flags = "  [undone]"
		}
		a.printf("%s  %-10s  %s%s\n", fmtTime(e.TS), who, e.Text, flags)
	}
	if page.Total > len(page.Rows) {
		a.printf("(%d of %d entries)\n", len(page.Rows), page.Total)
	}
	return nil
}

func (a *App) cmdWho(args []string) error {
	if len(args) == 0 {
		if a.Cfg.Operator == "" {
			a.println("who: not set (changes are unattributed)")
		} else {
			a.printf("who: %s\n", a.Cfg.Operator)
		}
		return nil
	}
	name := strings.Join(args, " ")
	if name == "-" || strings.EqualFold(name, "off") {
		name = ""
	}
	name = store.CleanOperator(name)
	a.Cfg.Operator = store.CleanOperator(name)
	if err := config.Save(a.Cfg); err != nil {
		return err
	}
	if a.Cfg.Operator == "" {
		a.println("who: cleared (changes are unattributed)")
	} else {
		a.printf("who: %s (a claim, not a password; recorded with each change)\n", a.Cfg.Operator)
	}
	return nil
}

func (a *App) cmdCount(args []string) error {
	if len(args) == 2 && strings.EqualFold(args[0], "log") {
		return a.cmdCountLog(nil)
	}
	if len(args) != 2 {
		return errors.New("usage: count <C-ID|bin> <actual qty>  |  count log")
	}
	actual, err := strconv.Atoi(args[1])
	if err != nil || actual < 0 {
		return fmt.Errorf("actual count must be a non-negative whole number, got %q", args[1])
	}
	it, err := a.resolveItem(args[0])
	if err != nil {
		return err
	}
	out, err := a.St.RecordCount(a.ctx(), it.CID, actual, "cli")
	if err != nil {
		return err
	}
	a.printf("counted %s %s: %d (was %d)\n", cidStr(out.CID), out.Name, out.Qty, it.Qty)
	return nil
}

func (a *App) cmdCountLog(args []string) error {
	limit := 50
	if len(args) > 0 {
		if n, err := strconv.Atoi(args[0]); err == nil && n > 0 {
			limit = n
		}
	}
	rows, err := a.St.CountLog(a.ctx(), limit)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		a.println("no counts recorded yet")
		return nil
	}
	for _, e := range rows {
		diff := ""
		if e.Actual != e.Expected {
			diff = fmt.Sprintf("  (%+d)", e.Actual-e.Expected)
		}
		a.printf("%s  %s  expected %d, actual %d%s  %s\n",
			fmtTime(e.TS), cidStr(e.CID), e.Expected, e.Actual, diff, e.Name)
	}
	return nil
}

func (a *App) cmdStats() error {
	st, err := a.St.Stats(a.ctx())
	if err != nil {
		return err
	}
	a.printf("%d items | %d pcs | %d bins | %d low | %d projects | %d log entries | %d bytes\n",
		st.Items, st.Pieces, st.Bins, st.Low, st.Projects, st.LogSize, st.DBBytes)
	return nil
}

func (a *App) cmdHealth() error {
	st, err := a.St.Stats(a.ctx())
	if err != nil {
		a.printf("health: FAIL — %v\n", err)
		return err
	}
	a.printf("health: OK | %d items | %d low | store %s\n", st.Items, st.Low, a.St.Path())
	return nil
}

func (a *App) cmdDoctor() error {
	items, err := allItems(a, store.ItemQuery{Sort: "bin", Limit: store.MaxLimit})
	if err != nil {
		return err
	}
	byName := map[string][]store.Item{}
	issues := 0
	for _, it := range items {
		key := store.Norm(strings.TrimSpace(it.Name))
		byName[key] = append(byName[key], it)
		if it.Name != strings.TrimSpace(it.Name) {
			a.printf("messy name: %s %q has leading/trailing spaces\n", cidStr(it.CID), it.Name)
			issues++
		}
		if it.Bin < 0 || it.Bin > 9999 {
			a.printf("bad bin: %s has bin %d\n", cidStr(it.CID), it.Bin)
			issues++
		}
	}
	for _, group := range byName {
		if len(group) < 2 {
			continue
		}
		issues++
		names := make([]string, 0, len(group))
		for _, it := range group {
			names = append(names, cidStr(it.CID))
		}
		a.printf("duplicate: %s (%s) — merge with: merge %s %s\n",
			group[0].Name, strings.Join(names, ", "), names[0], names[1])
	}
	if issues == 0 {
		a.printf("doctor: no issues found across %d items\n", len(items))
	} else {
		a.printf("doctor: %d issue%s found\n", issues, plural(issues))
	}
	return nil
}

func (a *App) cmdMerge(args []string) error {
	if len(args) != 2 {
		return errors.New("usage: merge <keep C-ID> <drop C-ID>")
	}
	keep, err := a.resolveItem(args[0])
	if err != nil {
		return err
	}
	drop, err := a.resolveItem(args[1])
	if err != nil {
		return err
	}
	if err := a.St.MergeItems(a.ctx(), keep.CID, drop.CID); err != nil {
		return err
	}
	a.printf("merged %s into %s — undo puts both back\n", cidStr(drop.CID), cidStr(keep.CID))
	return nil
}
