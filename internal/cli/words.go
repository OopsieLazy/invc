package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"invc/internal/store"
)

// look and check keep the command grammar familiar while accepting a few
// Zork-like phrases ("look at", "look in bin 1101", "look for resistor",
// "check on C-001"). They are thin wrappers over the existing store and
// info/list/map/low paths: read-only "look" and audit-first "check", with
// check <ref> <actual> sharing count's transactional RecordCount path.

func lookStripArticles(words []string) []string {
	for len(words) > 0 {
		switch strings.ToLower(strings.TrimSpace(words[0])) {
		case "the", "a", "an":
			words = words[1:]
		default:
			return words
		}
	}
	return words
}

func lookNumericToken(tok string) (digits string, n int) {
	s := strings.TrimSpace(tok)
	s = strings.TrimPrefix(s, "@")
	if s == "" || len(s) > 4 {
		return "", 0
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return "", 0
		}
	}
	return s, len(s)
}

// lookStripNoun removes an optional locator noun when what follows is a real
// reference (C-ID, numeric/scope token, or INV: scan code), so "look in drawer
// 1101" works without breaking a search for "look for drawer handle".
func lookStripNoun(words []string) []string {
	if len(words) < 2 {
		return words
	}
	switch strings.ToLower(words[0]) {
	case "bin", "drawer", "shelf", "shelves", "section", "sections", "department", "dept", "item":
	default:
		return words
	}
	next := strings.TrimSpace(words[1])
	if _, ok := parseCID(next); ok {
		return words[1:]
	}
	if strings.HasPrefix(strings.ToUpper(next), "INV:") {
		return words[1:]
	}
	if _, n := lookNumericToken(next); n > 0 {
		return words[1:]
	}
	return words
}

func (a *App) lookRef(words []string) (bool, error) {
	if len(words) != 1 {
		return false, nil
	}
	tok := strings.TrimSpace(words[0])
	if tok == "" {
		return false, nil
	}
	if strings.HasPrefix(strings.ToUpper(tok), "INV:") {
		return true, a.cmdScan([]string{tok})
	}
	if _, ok := parseCID(tok); ok {
		return true, a.cmdInfo([]string{tok})
	}
	if _, n := lookNumericToken(tok); n > 0 {
		if n == 4 {
			return true, a.cmdInfo([]string{tok})
		}
		if n == 1 || n == 2 {
			return true, a.cmdList([]string{tok}, true)
		}
	}
	return false, nil
}

func (a *App) cmdLook(args []string) error {
	w := lookStripArticles(args)
	if len(w) == 0 {
		return a.cmdMap() // "look" describes the shelves/departments
	}
	first := strings.ToLower(w[0])
	switch first {
	case "around", "about", "map", "sections", "shelves":
		if len(w) == 1 {
			return a.cmdMap()
		}
	case "for", "up":
		rest := lookStripArticles(w[1:])
		if len(rest) == 0 {
			return fmt.Errorf("usage: look %s <text>", first)
		}
		if first == "up" {
			if ok, err := a.lookRef(rest); ok {
				return err
			}
		}
		return a.cmdList(rest, false)
	case "at", "in", "inside", "into", "on":
		w = lookStripArticles(w[1:])
		if len(w) == 0 {
			return fmt.Errorf("usage: look %s <C-ID|bin|scope|text>", first)
		}
	}
	w = lookStripNoun(lookStripArticles(w))
	if len(w) == 0 {
		return errors.New("usage: look [at|in|for] <C-ID|bin|scope|text>")
	}
	if ok, err := a.lookRef(w); ok {
		return err
	}
	return a.cmdList(w, false)
}

func (a *App) cmdCheck(args []string) error {
	w := lookStripArticles(args)
	if len(w) == 0 {
		return a.cmdLow(nil) // "check" with no target audits low stock
	}
	switch strings.ToLower(w[0]) {
	case "low", "stock", "all":
		return a.cmdLow(lookStripArticles(w[1:]))
	case "health":
		return a.cmdHealth()
	case "on", "at", "in":
		w = lookStripArticles(w[1:])
	}
	w = lookStripNoun(lookStripArticles(w))
	if len(w) == 0 {
		return errors.New("usage: check [low|health|<C-ID|bin|text> [actual]]")
	}
	var actual *int
	if len(w) >= 2 {
		last := w[len(w)-1]
		if n, err := strconv.Atoi(last); err == nil {
			if n < 0 {
				return fmt.Errorf("actual count must be a non-negative whole number, got %q", last)
			}
			actual = &n
			w = w[:len(w)-1]
		}
	}
	if len(w) == 1 {
		tok := strings.TrimSpace(w[0])
		if _, n := lookNumericToken(tok); n == 4 {
			bin, _ := strconv.Atoi(strings.TrimPrefix(tok, "@"))
			return a.checkBin(bin, actual)
		}
		if _, ok := parseCID(tok); ok {
			return a.checkItemRef(tok, actual)
		}
		if _, n := lookNumericToken(tok); n > 0 && n != 4 {
			return a.checkItemRef(tok, actual)
		}
	}
	return a.checkByName(strings.Join(w, " "), actual)
}

func (a *App) checkItemRef(ref string, actual *int) error {
	it, err := a.resolveItem(ref)
	if err != nil {
		return err
	}
	if actual != nil {
		out, err := a.St.RecordCount(a.ctx(), it.CID, *actual, "cli")
		if err != nil {
			return err
		}
		a.printf("counted %s %s: %d (was %d)\n", cidStr(out.CID), out.Name, out.Qty, it.Qty)
		return nil
	}
	return a.auditItem(it)
}

func (a *App) checkByName(text string, actual *int) error {
	page, err := a.St.Items(a.ctx(), store.ItemQuery{Search: text, Limit: 5})
	if err != nil {
		return err
	}
	if len(page.Rows) == 0 {
		return fmt.Errorf("no item matches %q", text)
	}
	if page.Total > 1 || len(page.Rows) > 1 {
		ids := make([]string, 0, len(page.Rows))
		for _, it := range page.Rows {
			ids = append(ids, cidStr(it.CID))
		}
		return fmt.Errorf("%q matches %d items (%s) — name a C-ID", text, page.Total, strings.Join(ids, ", "))
	}
	if actual != nil {
		it := page.Rows[0]
		out, err := a.St.RecordCount(a.ctx(), it.CID, *actual, "cli")
		if err != nil {
			return err
		}
		a.printf("counted %s %s: %d (was %d)\n", cidStr(out.CID), out.Name, out.Qty, it.Qty)
		return nil
	}
	return a.auditItem(page.Rows[0])
}

func (a *App) checkBin(bin int, actual *int) error {
	page, err := a.St.Items(a.ctx(), store.ItemQuery{Bin: &bin, Limit: store.MaxLimit})
	if err != nil {
		return err
	}
	if len(page.Rows) == 0 {
		if actual != nil {
			return fmt.Errorf("bin %04d is empty", bin)
		}
		a.printf("bin %04d is empty\n", bin)
		return nil
	}
	if actual != nil {
		if len(page.Rows) != 1 {
			ids := make([]string, 0, len(page.Rows))
			for _, it := range page.Rows {
				ids = append(ids, cidStr(it.CID))
			}
			return fmt.Errorf("bin %04d holds %d items (%s) — name a C-ID", bin, len(page.Rows), strings.Join(ids, ", "))
		}
		return a.checkItemRef(cidStr(page.Rows[0].CID), actual)
	}
	if len(page.Rows) == 1 {
		return a.auditItem(page.Rows[0])
	}
	a.printf("bin %04d  (%d items)\n", bin, len(page.Rows))
	for _, it := range page.Rows {
		state := "ok"
		if it.Low() {
			state = "LOW"
		}
		counted := "never"
		if it.CountedAt != nil {
			counted = fmtTime(*it.CountedAt)
		}
		a.printf("  %-8s qty %-5d min %-4d %-3s counted %-16s %s\n",
			cidStr(it.CID), it.Qty, it.Min, state, counted, it.Name)
	}
	return nil
}

func (a *App) auditItem(it store.Item) error {
	a.printf("%s  %s\n", cidStr(it.CID), it.Name)
	dlabel, slabel := a.itemShelfLabels(it)
	a.printf("  bin      %04d\n", it.Bin)
	a.printf("  class    %d / %d  %s / %s\n", it.Dept(), it.Section(), dlabel, slabel)
	state := "ok"
	if it.Low() {
		state = "LOW"
	}
	a.printf("  stock    %d pcs  min %d  %s\n", it.Qty, it.Min, state)
	if it.CountedAt != nil {
		a.printf("  counted  %s\n", fmtTime(*it.CountedAt))
	} else {
		a.println("  counted  never")
	}
	rows, err := a.St.CountLogFor(a.ctx(), it.CID, 5)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		a.println("  counts   none recorded")
		return nil
	}
	a.println("  counts:")
	for _, e := range rows {
		diff := ""
		if e.Actual != e.Expected {
			diff = fmt.Sprintf("  (%+d)", e.Actual-e.Expected)
		}
		a.printf("    %s  expected %d, actual %d%s\n", fmtTime(e.TS), e.Expected, e.Actual, diff)
	}
	return nil
}

func (a *App) itemShelfLabels(it store.Item) (string, string) {
	dlabel := ""
	if depts, err := a.St.Depts(a.ctx()); err == nil {
		for _, d := range depts {
			if d.N == it.Dept() {
				dlabel = d.Label
				break
			}
		}
	}
	slabel := ""
	if secs, err := a.St.Sections(a.ctx(), it.Dept()); err == nil {
		for _, s := range secs {
			if s.Digit == it.Section() {
				slabel = s.Label
				break
			}
		}
	}
	return dlabel, slabel
}
