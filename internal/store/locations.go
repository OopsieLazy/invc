package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"
)

// loadLocations returns the physical placement rows for one item, ordered by
// bin. db callers use s.db; mutation callers pass their transaction so reads and
// writes see the same snapshot.
func loadLocations(ctx context.Context, q queryer, cid int64) ([]ItemLocation, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT cid, bin, qty FROM item_locations WHERE cid=? ORDER BY bin`, cid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ItemLocation{}
	for rows.Next() {
		var l ItemLocation
		if err := rows.Scan(&l.CID, &l.Bin, &l.Qty); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// normalizeLocations merges duplicate bins and removes secondary zero rows.
// A zero-stock item keeps exactly one home row so its primary bin is never
// forgotten.
func normalizeLocations(locs []ItemLocation, home int) ([]ItemLocation, error) {
	if home < 0 || home > 9999 {
		return nil, fmt.Errorf("bin must be 0-9999, got %d", home)
	}
	byBin := map[int]int{}
	total := 0
	for _, l := range locs {
		if l.Bin < 0 || l.Bin > 9999 {
			return nil, fmt.Errorf("bin must be 0-9999, got %d", l.Bin)
		}
		if l.Qty < 0 {
			return nil, errors.New("location quantity cannot be negative")
		}
		byBin[l.Bin] += l.Qty
		total += l.Qty
	}
	out := make([]ItemLocation, 0, len(byBin))
	for b, q := range byBin {
		if q == 0 && total > 0 {
			continue
		}
		out = append(out, ItemLocation{Bin: b, Qty: q})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Bin < out[j].Bin })
	if len(out) == 0 {
		out = []ItemLocation{{Bin: home, Qty: 0}}
	}
	if total == 0 && len(out) == 1 {
		out[0].Qty = 0
	}
	return out, nil
}

// choosePrimary keeps the preferred home bin while it holds stock, otherwise
// promotes the lowest-numbered stocked bin. That makes items.bin agree with a
// real location even after the primary bin is emptied.
func choosePrimary(locs []ItemLocation, preferred int) int {
	for _, l := range locs {
		if l.Bin == preferred && l.Qty > 0 {
			return preferred
		}
	}
	for _, l := range locs {
		if l.Qty > 0 {
			return l.Bin
		}
	}
	if len(locs) > 0 {
		for _, l := range locs {
			if l.Bin == preferred {
				return preferred
			}
		}
		return locs[0].Bin
	}
	return preferred
}

// setItemLocations replaces an item's distribution and mirrors the derived
// total/primary bin into items in the same transaction. This is the single
// place that keeps the two representations from drifting.
func setItemLocations(ctx context.Context, tx *sql.Tx, cid int64, preferred int, locs []ItemLocation, touch bool) error {
	if preferred < 0 || preferred > 9999 {
		preferred = 0
	}
	clean, err := normalizeLocations(locs, preferred)
	if err != nil {
		return err
	}
	primary := choosePrimary(clean, preferred)
	total := 0
	for i := range clean {
		clean[i].CID = cid
		total += clean[i].Qty
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM item_locations WHERE cid=?`, cid); err != nil {
		return err
	}
	for _, l := range clean {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO item_locations(cid,bin,qty) VALUES(?,?,?)`, cid, l.Bin, l.Qty); err != nil {
			return err
		}
	}
	if touch {
		_, err = tx.ExecContext(ctx,
			`UPDATE items SET bin=?, qty=?, updated_at=? WHERE cid=?`,
			primary, total, time.Now().UnixMilli(), cid)
	} else {
		_, err = tx.ExecContext(ctx,
			`UPDATE items SET bin=?, qty=? WHERE cid=?`, primary, total, cid)
	}
	return err
}

// setSingleLocation is the compatibility path for undo payloads written before
// M32 (which only recorded the item's single bin/qty).
func setSingleLocation(ctx context.Context, tx *sql.Tx, cid int64, bin, qty int) error {
	return setItemLocations(ctx, tx, cid, bin, []ItemLocation{{Bin: bin, Qty: qty}}, true)
}

// addToLocations adds n to the primary bin, creating it if needed.
func addToLocations(locs []ItemLocation, primary, n int) []ItemLocation {
	byBin := map[int]int{}
	for _, l := range locs {
		byBin[l.Bin] += l.Qty
	}
	byBin[primary] += n
	out := make([]ItemLocation, 0, len(byBin))
	for b, q := range byBin {
		out = append(out, ItemLocation{Bin: b, Qty: q})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Bin < out[j].Bin })
	return out
}

// consumeLocations removes n pieces from the primary bin first, then from the
// lowest-numbered other bins. Builds and takes use this deterministic walk so
// stock is drawn from the home bin before overflow locations.
func consumeLocations(locs []ItemLocation, primary, n int) []ItemLocation {
	byBin := map[int]int{}
	for _, l := range locs {
		byBin[l.Bin] += l.Qty
	}
	if _, ok := byBin[primary]; !ok {
		byBin[primary] = 0
	}
	rem := n
	order := []int{primary}
	rest := []int{}
	for b := range byBin {
		if b != primary {
			rest = append(rest, b)
		}
	}
	sort.Ints(rest)
	order = append(order, rest...)
	for _, b := range order {
		if rem <= 0 {
			break
		}
		take := byBin[b]
		if take > rem {
			take = rem
		}
		byBin[b] -= take
		rem -= take
	}
	out := make([]ItemLocation, 0, len(byBin))
	for b, q := range byBin {
		out = append(out, ItemLocation{Bin: b, Qty: q})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Bin < out[j].Bin })
	return out
}

// resizeLocations sets the total to newTotal: additions go to the primary bin;
// reductions consume overflow bins first so the home shelf keeps its stock.
func resizeLocations(locs []ItemLocation, primary, newTotal int) []ItemLocation {
	byBin := map[int]int{}
	total := 0
	for _, l := range locs {
		byBin[l.Bin] += l.Qty
		total += l.Qty
	}
	if _, ok := byBin[primary]; !ok {
		byBin[primary] = 0
	}
	if newTotal >= total {
		byBin[primary] += newTotal - total
	} else {
		rem := total - newTotal
		rest := []int{}
		for b, q := range byBin {
			if b != primary && q > 0 {
				rest = append(rest, b)
			}
		}
		sort.Sort(sort.Reverse(sort.IntSlice(rest)))
		for _, b := range rest {
			if rem <= 0 {
				break
			}
			take := byBin[b]
			if take > rem {
				take = rem
			}
			byBin[b] -= take
			rem -= take
		}
		if rem > 0 {
			take := byBin[primary]
			if take > rem {
				take = rem
			}
			byBin[primary] -= take
			rem -= take
		}
	}
	out := make([]ItemLocation, 0, len(byBin))
	for b, q := range byBin {
		if q == 0 && newTotal > 0 {
			continue
		}
		out = append(out, ItemLocation{Bin: b, Qty: q})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Bin < out[j].Bin })
	if len(out) == 0 {
		out = []ItemLocation{{Bin: primary, Qty: 0}}
	}
	return out
}

// Locations lists the per-bin distribution of one item.
func (s *SQLite) Locations(ctx context.Context, cid int64) ([]ItemLocation, error) {
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM items WHERE cid=?`, cid).Scan(&exists); err != nil {
		return nil, err
	}
	if exists == 0 {
		return nil, ErrNotFound
	}
	return loadLocations(ctx, s.db, cid)
}

func simpleMoveLocations(locs []ItemLocation, fromBin, toBin, qty int) ([]ItemLocation, error) {
	if fromBin == toBin {
		return nil, errors.New("source and destination bins must differ")
	}
	if qty <= 0 {
		return nil, errors.New("move quantity must be positive")
	}
	byBin := map[int]int{}
	for _, l := range locs {
		byBin[l.Bin] += l.Qty
	}
	if byBin[fromBin] < qty {
		return nil, fmt.Errorf("bin %04d only has %d of this item", fromBin, byBin[fromBin])
	}
	byBin[fromBin] -= qty
	byBin[toBin] += qty
	out := make([]ItemLocation, 0, len(byBin))
	for b, q := range byBin {
		out = append(out, ItemLocation{Bin: b, Qty: q})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Bin < out[j].Bin })
	return out, nil
}

func (s *SQLite) moveStock(ctx context.Context, cid int64, fromBin, toBin, qty int) (Item, error) {
	if toBin < 0 || toBin > 9999 {
		return Item{}, fmt.Errorf("bin must be 0-9999, got %d", toBin)
	}
	if qty <= 0 {
		return Item{}, errors.New("move quantity must be positive")
	}
	var out Item
	err := s.tx(ctx, func(tx *sql.Tx) error {
		it, err := scanItem(tx.QueryRowContext(ctx, `SELECT `+itemCols+` FROM items WHERE cid=?`, cid))
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		before, err := loadLocations(ctx, tx, cid)
		if err != nil {
			return err
		}
		if len(before) == 0 {
			before = []ItemLocation{{CID: cid, Bin: it.Bin, Qty: it.Qty}}
		}
		if fromBin < 0 || fromBin > 9999 {
			return fmt.Errorf("bin must be 0-9999, got %d", fromBin)
		}
		after, err := simpleMoveLocations(before, fromBin, toBin, qty)
		if err != nil {
			return err
		}
		if err := setItemLocations(ctx, tx, cid, it.Bin, after, true); err != nil {
			return err
		}
		if out, err = scanItem(tx.QueryRowContext(ctx, `SELECT `+itemCols+` FROM items WHERE cid=?`, cid)); err != nil {
			return err
		}
		undo, _ := json.Marshal(map[string]any{
			"cid": cid, "locations": before, "primary": it.Bin,
		})
		return appendLog(ctx, tx, "stock.move",
			fmt.Sprintf("moved %d x %s from bin %04d to bin %04d (total %d)", qty, it.Name, fromBin, toBin, out.Qty),
			&cid, string(undo))
	})
	return out, err
}

// MoveStock moves qty pieces of one item from fromBin to toBin in one
// transaction with a single undo entry restoring the exact prior distribution.
func (s *SQLite) MoveStock(ctx context.Context, cid int64, fromBin, toBin, qty int) (Item, error) {
	return s.moveStock(ctx, cid, fromBin, toBin, qty)
}

// SplitStock moves qty pieces from the item's primary bin to toBin.
func (s *SQLite) SplitStock(ctx context.Context, cid int64, toBin, qty int) (Item, error) {
	it, err := s.Item(ctx, cid)
	if err != nil {
		return Item{}, err
	}
	return s.moveStock(ctx, cid, it.Bin, toBin, qty)
}
