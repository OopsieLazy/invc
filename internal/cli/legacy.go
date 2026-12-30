package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"invc/internal/store"
)

// cmdImportLegacy parses the old INVOS v20.2 single-file HTML JSON export shapes
// (bare state, checksummed envelope {v,ts,sum,data}, or nested data/blob/state)
// and imports items into an EMPTY inventory preserving original C-IDs. Projects,
// sections and classes in the old file are reported but not imported yet —
// items are the part labels and stock depend on. No write happens without the
// optional trailing `confirm` word.
func (a *App) cmdImportLegacy(args []string) error {
	if len(args) < 1 || len(args) > 2 {
		return errors.New("usage: import legacy <file.json> [confirm]")
	}
	path := args[0]
	confirm := len(args) == 2 && strings.EqualFold(args[1], "confirm")
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	items, skipped, projects, err := parseLegacyExport(raw)
	if err != nil {
		return err
	}
	existing, err := allItems(a, store.ItemQuery{Limit: store.MaxLimit})
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return fmt.Errorf("legacy import requires an empty inventory (this database has %d items); start with a fresh database", len(existing))
	}
	a.printf("legacy import preview: %d item%s, %d skipped, %d project%s (projects not imported in this version)\n",
		len(items), plural(len(items)), len(skipped), projects, plural(projects))
	for i, s := range skipped {
		if i >= 20 {
			a.printf("  ... and %d more skipped rows\n", len(skipped)-i)
			break
		}
		a.printf("  skipped: %s\n", s)
	}
	for _, it := range items {
		a.printf("  %s  bin %04d  qty %-5d min %-4d %s\n", cidStr(it.CID), it.Bin, it.Qty, it.Min, it.Name)
	}
	if !confirm {
		a.println("nothing written — rerun with: import legacy " + path + " confirm")
		return nil
	}
	n, err := a.St.ImportLegacyItems(a.ctx(), items, filepath.Base(path))
	if err != nil {
		return err
	}
	a.printf("imported %d legacy item%s with original C-IDs as one undoable step — `undo` removes them all\n", n, plural(n))
	return nil
}

type legacyRawState struct {
	Items []struct {
		CID   json.RawMessage `json:"cid"`
		Name  string          `json:"name"`
		Bin   json.RawMessage `json:"bin"`
		Qty   json.RawMessage `json:"qty"`
		Min   json.RawMessage `json:"min"`
		Cost  json.RawMessage `json:"cost"`
		Value string          `json:"value"`
		Pkg   string          `json:"pkg"`
		Part  string          `json:"part"`
		Sup   string          `json:"supplier"`
		Src   string          `json:"source"`
		Link  string          `json:"link"`
		Notes string          `json:"notes"`
	} `json:"items"`
	Projects []json.RawMessage `json:"projects"`
}

func parseLegacyExport(raw []byte) ([]store.Item, []string, int, error) {
	var skipped []string
	maxUnwrap := 3
	for i := 0; ; i++ {
		var probe map[string]json.RawMessage
		if err := json.Unmarshal(raw, &probe); err != nil {
			return nil, skipped, 0, fmt.Errorf("this is not a JSON export: %w", err)
		}
		if _, isState := probe["items"]; isState {
			break
		}
		var inner []byte
		for _, k := range []string{"data", "blob", "state"} {
			v, ok := probe[k]
			if !ok {
				continue
			}
			var s string
			if err := json.Unmarshal(v, &s); err == nil && strings.TrimSpace(s) != "" {
				inner = []byte(s)
				break
			}
			var obj map[string]json.RawMessage
			if err := json.Unmarshal(v, &obj); err == nil {
				if _, has := obj["items"]; has {
					inner = v
					break
				}
			}
		}
		if inner == nil {
			return nil, skipped, 0, errors.New("JSON has no old INVOS state (no items field)")
		}
		if i >= maxUnwrap {
			return nil, skipped, 0, errors.New("export is wrapped too deeply; probably not an INVOS file")
		}
		raw = inner
	}
	var st legacyRawState
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, skipped, 0, fmt.Errorf("export is not an old inventory: %w", err)
	}
	if len(st.Items) == 0 && len(st.Projects) == 0 {
		return nil, skipped, 0, errors.New("no items or projects in this file")
	}
	items := make([]store.Item, 0, len(st.Items))
	seen := map[int64]bool{}
	for _, o := range st.Items {
		cid, _ := legacyNum(o.CID)
		name := strings.TrimSpace(o.Name)
		if cid <= 0 || name == "" {
			skipped = append(skipped, fmt.Sprintf("item %q has no usable cid/name", o.Name))
			continue
		}
		if seen[cid] {
			skipped = append(skipped, fmt.Sprintf("C-%04d appears twice", cid))
			continue
		}
		seen[cid] = true
		bin, _ := legacyNum(o.Bin)
		qty, _ := legacyNum(o.Qty)
		min, _ := legacyNum(o.Min)
		costCents, _ := legacyNum(o.Cost)
		if bin < 0 || bin > 9999 {
			skipped = append(skipped, fmt.Sprintf("C-%04d has invalid bin %d", cid, bin))
			continue
		}
		if qty < 0 || min < 0 {
			skipped = append(skipped, fmt.Sprintf("C-%04d has negative qty/min", cid))
			continue
		}
		items = append(items, store.Item{
			CID: cid, Name: name, Bin: int(bin), Qty: int(qty), Min: int(min), CostCents: costCents,
			Value: o.Value, Pkg: o.Pkg, Part: o.Part, Supplier: o.Sup, Source: o.Src, Link: o.Link, Notes: o.Notes,
		})
	}
	return items, skipped, len(st.Projects), nil
}

func legacyNum(raw json.RawMessage) (int64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return int64(f), true
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		s = strings.TrimSpace(s)
		s = strings.TrimPrefix(s, "$")
		if strings.Contains(s, ".") {
			if c, err := parseCostCents(s); err == nil {
				return c, true
			}
		}
		if n, err := strconv.ParseFloat(s, 64); err == nil {
			return int64(n), true
		}
	}
	return 0, false
}
