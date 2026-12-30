package cli

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"invc/internal/store"
)

// cmdReport prints a stock/valuation summary. It is deliberately built from the
// same paginated item query as export/labels so report totals match what a shop
// sees when browsing; no parallel accounting tables can drift. Cost is stored as
// integer cents on each item (0 means unpriced), and valuation sums qty*cost.
func (a *App) cmdReport(args []string) error {
	if len(args) > 1 {
		return errors.New("usage: report [dept|section|bin]")
	}
	q := store.ItemQuery{Sort: "bin", Limit: store.MaxLimit}
	scope := "all inventory"
	if len(args) == 1 {
		s := strings.TrimSpace(args[0])
		switch len(s) {
		case 1:
			if !allDigits(s) {
				return fmt.Errorf("invalid report scope %q", s)
			}
			d, _ := strconv.Atoi(s)
			q.Dept = &d
			scope = "department " + s
		case 2:
			if !allDigits(s) {
				return fmt.Errorf("invalid report scope %q", s)
			}
			d, _ := strconv.Atoi(s[:1])
			sec, _ := strconv.Atoi(s[1:])
			q.Dept, q.Sec = &d, &sec
			scope = "section " + s
		case 4:
			if !allDigits(s) {
				return fmt.Errorf("invalid report scope %q", s)
			}
			b, _ := strconv.Atoi(s)
			q.Bin = &b
			scope = "bin " + s
		default:
			return fmt.Errorf("invalid report scope %q (use 1 dept, 2-digit section or 4-digit bin)", s)
		}
	}
	items, err := allItems(a, q)
	if err != nil {
		return err
	}
	depts, err := a.St.Depts(a.ctx())
	if err != nil {
		return err
	}
	deptNames := map[int]string{}
	for _, d := range depts {
		deptNames[d.N] = d.Label
	}

	type bucket struct {
		name     string
		items    int
		pieces   int
		low      int
		cost     int64
		unpriced int
	}
	var deptB, supB = map[int]*bucket{}, map[string]*bucket{}
	var totalPieces, low, unpriced int
	var totalCost int64
	bins := map[int]bool{}
	add := func(b *bucket, it store.Item) {
		b.items++
		b.pieces += it.Qty
		if it.Low() {
			b.low++
		}
		if it.CostCents > 0 {
			b.cost += it.CostCents * int64(it.Qty)
		} else if it.Qty > 0 {
			b.unpriced++
		}
	}
	for _, it := range items {
		bins[it.Bin] = true
		totalPieces += it.Qty
		if it.Low() {
			low++
		}
		if it.CostCents > 0 {
			totalCost += it.CostCents * int64(it.Qty)
		} else if it.Qty > 0 {
			unpriced++
		}
		d := deptB[it.Dept()]
		if d == nil {
			name := deptNames[it.Dept()]
			if name == "" {
				name = fmt.Sprintf("DEPARTMENT %d", it.Dept())
			}
			d = &bucket{name: name}
			deptB[it.Dept()] = d
		}
		add(d, it)
		sup := strings.TrimSpace(it.Supplier)
		if sup == "" {
			sup = "(no supplier)"
		}
		s := supB[sup]
		if s == nil {
			s = &bucket{name: sup}
			supB[sup] = s
		}
		add(s, it)
	}

	a.printf("INVC report — %s\n", scope)
	a.printf("items %d   pieces %d   bins %d   low %d   valuation %s", len(items), totalPieces, len(bins), low, formatMoneyAmount(totalCost))
	if unpriced > 0 {
		a.printf("   (%d stocked item%s without cost)", unpriced, plural(unpriced))
	}
	a.println()
	if len(items) == 0 {
		return nil
	}

	a.println("\nBY DEPARTMENT")
	a.println("  dept  items  pieces   low     valuation  name")
	keys := make([]int, 0, len(deptB))
	for k := range deptB {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	for _, k := range keys {
		b := deptB[k]
		a.printf("  %4d  %5d  %6d  %4d  %11s  %s\n", k, b.items, b.pieces, b.low, formatMoneyAmount(b.cost), b.name)
	}

	a.println("\nBY SUPPLIER")
	a.println("  items  pieces   low     valuation  supplier")
	supKeys := make([]string, 0, len(supB))
	for k := range supB {
		supKeys = append(supKeys, k)
	}
	sort.Slice(supKeys, func(i, j int) bool {
		bi, bj := supB[supKeys[i]], supB[supKeys[j]]
		if bi.cost != bj.cost {
			return bi.cost > bj.cost
		}
		return strings.ToLower(supKeys[i]) < strings.ToLower(supKeys[j])
	})
	for _, k := range supKeys {
		b := supB[k]
		a.printf("  %5d  %6d  %4d  %11s  %s\n", b.items, b.pieces, b.low, formatMoneyAmount(b.cost), k)
	}

	if low > 0 {
		a.println("\nLOW STOCK")
		shown := 0
		for _, it := range items {
			if !it.Low() {
				continue
			}
			a.printf("  %s  %04d  qty %d  min %d  %s\n", cidStr(it.CID), it.Bin, it.Qty, it.Min, it.Name)
			shown++
			if shown >= 50 && low > shown {
				a.printf("  ... and %d more low item%s (use report/list scopes)\n", low-shown, plural(low-shown))
				break
			}
		}
	}
	return nil
}

// cmdTutorial prints a short guided walkthrough. It performs no mutations; the
// station page uses the palette/help instead of a modal tour to stay command-first.
func (a *App) cmdTutorial() error {
	a.println("INVC — one-minute tour")
	a.println("")
	a.println("1. Search: just type `10k` or `cap`; unknown words are searches, not errors.")
	a.println("2. Add: `add \"Resistor 10k 1/4W\" x50 @1101 --min 10 --cost 0.05`")
	a.println("   (omit @bin and the name classifies it into a department/section.)")
	a.println("3. Find your way around: `map` (shelves), `bins` (counts), `low` (reorder).")
	a.println("4. Move stock: `take C-001 2` / `stock C-001 5`; `undo` reverses the last change.")
	a.println("5. Inspect one part: `info C-001` or in the station UI click a department row,")
	a.println("   then select a row to preview the bibliography panel; `look C-001` also works.")
	a.println("6. Cycle count: `count C-001 48` records expected/actual; `countlog` shows history.")
	a.println("7. Projects: `project new lamp`, `project add lamp C-001 2`,")
	a.println("   `project lamp` (shortage report), `build lamp` (takes stock atomically).")
	a.println("8. Labels: `labels 11 -o labels.html` prints QR labels; `scan INV:1101` tests codes.")
	a.println("9. Settings: `/settings` opens the token menu; `/vim` edits settings.cfg;")
	a.println("   names live in `settings set operator …` and `settings set shop_name …`.")
	a.println("10. Safety: `backup` writes a verified SQLite copy; `recent` shows who changed what;")
	a.println("    `export file.csv` / `import file.xlsx` move data in and out.")
	a.println("")
	a.println("Station shortcuts: / opens the command palette; Up/Down selects rows; Space opens;")
	a.println("Esc peels back overlays; `departments` or `clear` returns to the selector;")
	a.println("`exit` / `quit` / Ctrl+C closes the station window.")
	return nil
}
