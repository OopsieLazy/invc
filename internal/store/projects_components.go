package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

// projCompLink is the undo/restore snapshot of one project_components row.
type projCompLink struct {
	Parent int64 `json:"parent"`
	Child  int64 `json:"child"`
	Qty    int   `json:"qty"`
}

func (s *SQLite) ProjectComponents(ctx context.Context, pid int64) ([]ProjectComponent, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT pc.parent_pid, pc.child_pid, p.name, pc.qty
		  FROM project_components pc JOIN projects p ON p.pid = pc.child_pid
		 WHERE pc.parent_pid = ? ORDER BY p.name COLLATE NOCASE, pc.child_pid`, pid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProjectComponent{}
	for rows.Next() {
		var c ProjectComponent
		if err := rows.Scan(&c.ParentPID, &c.ChildPID, &c.ChildName, &c.Qty); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// projectReaches reports whether start can reach target through component links
// (using q). Adding parent->child is refused when child already reaches parent.
func projectReaches(ctx context.Context, q queryer, start, target int64, seen map[int64]bool) (bool, error) {
	if start == target {
		return true, nil
	}
	if seen[start] {
		return false, nil
	}
	seen[start] = true
	rows, err := q.QueryContext(ctx, `SELECT child_pid FROM project_components WHERE parent_pid=?`, start)
	if err != nil {
		return false, err
	}
	var kids []int64
	for rows.Next() {
		var k int64
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return false, err
		}
		kids = append(kids, k)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}
	for _, k := range kids {
		ok, err := projectReaches(ctx, q, k, target, seen)
		if err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

func (s *SQLite) SetProjectComponent(ctx context.Context, parent, child int64, qty int) error {
	if qty < 1 {
		return errors.New("component quantity must be at least 1")
	}
	if parent == child {
		return errors.New("a project cannot contain itself")
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var name string
		if err := tx.QueryRowContext(ctx, `SELECT name FROM projects WHERE pid=?`, parent).Scan(&name); errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		var childName string
		if err := tx.QueryRowContext(ctx, `SELECT name FROM projects WHERE pid=?`, child).Scan(&childName); errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		cyc, err := projectReaches(ctx, tx, child, parent, map[int64]bool{})
		if err != nil {
			return err
		}
		if cyc {
			return fmt.Errorf("adding %s to %s creates a component cycle", childName, name)
		}
		var before int
		err = tx.QueryRowContext(ctx, `SELECT qty FROM project_components WHERE parent_pid=? AND child_pid=?`, parent, child).Scan(&before)
		existed := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO project_components(parent_pid,child_pid,qty) VALUES(?,?,?)
			ON CONFLICT(parent_pid,child_pid) DO UPDATE SET qty=excluded.qty`, parent, child, qty); err != nil {
			return err
		}
		undo, _ := json.Marshal(map[string]any{
			"parent": parent, "child": child, "compBefore": before, "compExisted": existed,
		})
		verb := "added"
		if existed {
			verb = "changed to"
		}
		return appendLog(ctx, tx, "proj.comp.set",
			fmt.Sprintf("%s %d x subassembly %s in %s", verb, qty, childName, name), nil, string(undo))
	})
}

func (s *SQLite) RemoveProjectComponent(ctx context.Context, parent, child int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var before int
		err := tx.QueryRowContext(ctx, `SELECT qty FROM project_components WHERE parent_pid=? AND child_pid=?`, parent, child).Scan(&before)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		var name, childName string
		tx.QueryRowContext(ctx, `SELECT name FROM projects WHERE pid=?`, parent).Scan(&name)
		tx.QueryRowContext(ctx, `SELECT name FROM projects WHERE pid=?`, child).Scan(&childName)
		if _, err := tx.ExecContext(ctx, `DELETE FROM project_components WHERE parent_pid=? AND child_pid=?`, parent, child); err != nil {
			return err
		}
		undo, _ := json.Marshal(map[string]any{
			"parent": parent, "child": child, "compBefore": before, "compExisted": true,
		})
		return appendLog(ctx, tx, "proj.comp.del",
			fmt.Sprintf("removed subassembly %s from %s", childName, name), nil, string(undo))
	})
}

// expandBom walks direct BOM lines and component links recursively (depth cap
// 12), multiplies needs and sums duplicate leaf CIDs. Build/Bom both use this
// so reports and stock consumption always agree.
func expandBom(ctx context.Context, q queryer, pid int64) ([]BomLine, error) {
	need := map[int64]int{}
	visited := map[int64]bool{}
	var walk func(p int64, mult int, depth int) error
	walk = func(p int64, mult int, depth int) error {
		if depth > 12 {
			return errors.New("component nesting is too deep (max 12 levels)")
		}
		if visited[p] {
			return errors.New("component cycle detected")
		}
		visited[p] = true
		defer delete(visited, p)
		rows, err := q.QueryContext(ctx, `SELECT cid, qty FROM bom WHERE pid=?`, p)
		if err != nil {
			return err
		}
		for rows.Next() {
			var cid int64
			var qty int
			if err := rows.Scan(&cid, &qty); err != nil {
				rows.Close()
				return err
			}
			need[cid] += qty * mult
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		crows, err := q.QueryContext(ctx, `SELECT child_pid, qty FROM project_components WHERE parent_pid=?`, p)
		if err != nil {
			return err
		}
		var links []struct {
			child int64
			qty   int
		}
		for crows.Next() {
			var l struct {
				child int64
				qty   int
			}
			if err := crows.Scan(&l.child, &l.qty); err != nil {
				crows.Close()
				return err
			}
			links = append(links, l)
		}
		crows.Close()
		if err := crows.Err(); err != nil {
			return err
		}
		for _, l := range links {
			if err := walk(l.child, mult*l.qty, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(pid, 1, 0); err != nil {
		return nil, err
	}
	out := make([]BomLine, 0, len(need))
	for cid, n := range need {
		var l BomLine
		l.PID, l.CID, l.Need = pid, cid, n
		err := q.QueryRowContext(ctx, `SELECT name, bin, qty, min FROM items WHERE cid=?`, cid).
			Scan(&l.Name, &l.Bin, &l.Have, &l.Min)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		} else if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Bin != out[j].Bin {
			return out[i].Bin < out[j].Bin
		}
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].CID < out[j].CID
	})
	return out, nil
}
