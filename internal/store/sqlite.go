package store

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/url"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pure-Go SQLite: no cgo, so one static binary per platform
)

//go:embed schema.sql
var schemaSQL string

// ErrNotFound is returned for any missing row so the API can map it to a 404.
var ErrNotFound = errors.New("not found")

// SQLite is the shop-product Store. One file on disk, WAL mode, no server process.
type SQLite struct {
	db   *sql.DB
	path string
}

// OpenSQLite opens (creating if needed) the database at path and applies the schema.
//
// Pragmas are set in the DSN so every pooled connection gets them — setting them with
// a stray Exec only configures whichever connection happened to serve it, which is a
// classic source of "WAL didn't actually turn on".
func OpenSQLite(path string) (*SQLite, error) {
	dsn := "file:" + url.PathEscape(path) +
		"?_pragma=journal_mode(WAL)" + // concurrent readers alongside one writer
		// Wait out a long import or backup writer instead of failing a phone's take/stock.
		"&_pragma=busy_timeout(30000)" +
		"&_pragma=foreign_keys(1)" +
		"&_pragma=synchronous(NORMAL)" + // WAL + NORMAL is durable across app crashes
		// Start write transactions as BEGIN IMMEDIATE so two writers queue in
		// busy_timeout instead of one failing when a deferred read upgrades to write.
		"&_txlock=immediate"

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	// WAL gives us real read concurrency for the shop's tablets; writes still serialize
	// inside SQLite and busy_timeout absorbs the contention. Cap the pool so a big
	// many-core host does not keep dozens of pure-Go SQLite connections (and their
	// page caches) warm for a shop's handful of phones.
	conns := runtime.NumCPU()
	if conns > 16 {
		conns = 16
	}
	if conns < 4 {
		conns = 4
	}
	db.SetMaxOpenConns(conns)
	db.SetMaxIdleConns(conns)
	db.SetConnMaxIdleTime(5 * time.Minute)

	s := &SQLite{db: db, path: path}
	if err := s.init(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *SQLite) init() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := s.db.ExecContext(ctx, schemaSQL); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key='schema_version'`).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return s.seed(ctx)
	}
	if err != nil {
		return err
	}
	if err := s.migrate(ctx); err != nil {
		return err
	}
	return s.backfill(ctx)
}

// shelfTriggerSQL recreates the classification-based shelf counters on databases
// that were created with the old items-bin or location-bin triggers. SQLite's
// CREATE TRIGGER IF NOT EXISTS would otherwise keep the stale triggers under the
// same names, so drop and recreate them whenever the schema is opened/migrated.
const shelfInsertTriggerSQL = `CREATE TRIGGER shelf_ai AFTER INSERT ON items BEGIN
  INSERT INTO shelf_counts(dept, digit, items, qty)
       VALUES (new.class_dept, new.class_sec, 1, new.qty)
  ON CONFLICT(dept, digit) DO UPDATE
     SET items = shelf_counts.items + 1,
         qty   = shelf_counts.qty + new.qty;
END;`

const shelfTriggerSQL = `
DROP TRIGGER IF EXISTS shelf_ai;
DROP TRIGGER IF EXISTS shelf_ad;
DROP TRIGGER IF EXISTS shelf_au;
` + shelfInsertTriggerSQL + `
CREATE TRIGGER shelf_ad AFTER DELETE ON items BEGIN
  UPDATE shelf_counts
     SET items = items - 1, qty = qty - old.qty
   WHERE dept = old.class_dept AND digit = old.class_sec;
END;
CREATE TRIGGER shelf_au AFTER UPDATE OF class_dept, class_sec, qty ON items BEGIN
  UPDATE shelf_counts
     SET items = items - 1, qty = qty - old.qty
   WHERE dept = old.class_dept AND digit = old.class_sec;
  INSERT INTO shelf_counts(dept, digit, items, qty)
       VALUES (new.class_dept, new.class_sec, 1, new.qty)
  ON CONFLICT(dept, digit) DO UPDATE
     SET items = shelf_counts.items + 1,
         qty   = shelf_counts.qty + new.qty;
END;`

// migrate upgrades older schema versions in place. New tables are created by the
// idempotent schema.sql; columns added after v1 need an explicit ALTER TABLE so an
// existing shop database keeps all rows. Each step is idempotent and transactional.
func (s *SQLite) migrate(ctx context.Context) error {
	hasCol := func(tx *sql.Tx, table, col string) (bool, error) {
		rows, err := tx.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
		if err != nil {
			return false, err
		}
		defer rows.Close()
		for rows.Next() {
			var cid int
			var name, typ string
			var notnull, pk int
			var dflt any
			if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
				return false, err
			}
			if name == col {
				return true, nil
			}
		}
		return false, rows.Err()
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		has, err := hasCol(tx, "items", "cost_cents")
		if err != nil {
			return err
		}
		if !has {
			if _, err := tx.ExecContext(ctx,
				`ALTER TABLE items ADD COLUMN cost_cents INTEGER NOT NULL DEFAULT 0`); err != nil {
				return err
			}
		}
		hasPID, err := hasCol(tx, "attachments", "pid")
		if err != nil {
			return err
		}
		if !hasPID {
			if _, err := tx.ExecContext(ctx,
				`ALTER TABLE attachments ADD COLUMN pid INTEGER NOT NULL DEFAULT 0`); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_attachments_pid ON attachments(pid, id)`); err != nil {
			return err
		}
		// Seed every legacy one-bin item into item_locations. The old schema kept
		// one bin/qty on items; M32 adds per-location rows without changing C-IDs.
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO item_locations(cid, bin, qty)
			SELECT i.cid, i.bin, i.qty FROM items i
			 WHERE NOT EXISTS (SELECT 1 FROM item_locations l WHERE l.cid = i.cid)`); err != nil {
			return err
		}
		hasRedo, err := hasCol(tx, "log", "redo")
		if err != nil {
			return err
		}
		if !hasRedo {
			if _, err := tx.ExecContext(ctx, `ALTER TABLE log ADD COLUMN redo TEXT`); err != nil {
				return err
			}
		}
		// Schema v6: explicit classification dept/section, seeded from the physical
		// bin for existing items so nothing changes until someone reclassifies.
		hasClassDept, err := hasCol(tx, "items", "class_dept")
		if err != nil {
			return err
		}
		hasClassSec, err := hasCol(tx, "items", "class_sec")
		if err != nil {
			return err
		}
		addedClass := false
		if !hasClassDept {
			if _, err := tx.ExecContext(ctx,
				`ALTER TABLE items ADD COLUMN class_dept INTEGER NOT NULL DEFAULT 0`); err != nil {
				return err
			}
			addedClass = true
		}
		if !hasClassSec {
			if _, err := tx.ExecContext(ctx,
				`ALTER TABLE items ADD COLUMN class_sec INTEGER NOT NULL DEFAULT 0`); err != nil {
				return err
			}
			addedClass = true
		}
		if addedClass {
			if _, err := tx.ExecContext(ctx,
				`UPDATE items SET class_dept = bin / 1000, class_sec = (bin / 100) % 10`); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx,
			`CREATE INDEX IF NOT EXISTS idx_items_class_order
			   ON items(class_dept, bin, name COLLATE NOCASE, cid)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`CREATE INDEX IF NOT EXISTS idx_items_class_sec
			   ON items(class_dept, class_sec, bin, name COLLATE NOCASE, cid)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, shelfTriggerSQL); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM shelf_counts`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO shelf_counts(dept, digit, items, qty)
			SELECT class_dept, class_sec, COUNT(*), COALESCE(SUM(qty),0)
			  FROM items GROUP BY class_dept, class_sec`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO meta(key,value) VALUES('schema_version','6')
			 ON CONFLICT(key) DO UPDATE SET value=CASE WHEN CAST(value AS INTEGER) < 6 THEN '6' ELSE value END`); err != nil {
			return err
		}
		return nil
	})
}

// backfill rebuilds the derived structures — the search index and the shelf counters —
// when a database predates them. Both are maintained by triggers from then on, so this
// runs once and costs nothing on every later start.
func (s *SQLite) backfill(ctx context.Context) error {
	var itemCount, itemQty, shelfCount, shelfQty int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*), COALESCE(SUM(qty),0) FROM items`).Scan(&itemCount, &itemQty); err != nil {
		return err
	}
	if err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(items),0), COALESCE(SUM(qty),0) FROM shelf_counts`).Scan(&shelfCount, &shelfQty); err != nil {
		return err
	}
	if shelfCount == itemCount && shelfQty == itemQty {
		return nil
	}
	slog.Info("rebuilding derived indexes", "items", itemCount)
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM shelf_counts`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO shelf_counts(dept, digit, items, qty)
			SELECT class_dept, class_sec, COUNT(*), COALESCE(SUM(qty),0)
			  FROM items GROUP BY class_dept, class_sec`); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO items_fts(items_fts) VALUES('rebuild')`)
		return err
	})
}

// DefaultDepts are the ten top-level departments, carried over from the HTML app so
// an existing shop's printed bin labels keep meaning the same thing.
var DefaultDepts = []string{
	"GENERAL / CONSUMABLES", "ELECTRICAL / ELECTRONICS", "FASTENERS / FITTINGS",
	"METALWORKING", "WOODWORKING", "3D PRINTING", "RESIN / CASTING",
	"LEATHER / TEXTILE", "PAINT / FINISH / ADHESIVES", "TOOLS / MACHINES",
}

// DefaultSections are the starter shelves. Every one is renameable at runtime.
var DefaultSections = map[string]string{
	"00": "UNFILED",
	"11": "RESISTORS", "12": "CAPACITORS", "13": "ICs / SEMICONDUCTORS", "14": "SENSORS",
	"15": "MODULES / DISPLAYS", "16": "BOARDS / MCUs", "17": "CONNECTORS", "18": "WIRE / CABLE",
	"21": "BOLTS / SCREWS", "22": "NUTS / WASHERS", "23": "RIVETS / PINS", "24": "HINGES / BRACKETS",
	"31": "STOCK / BAR / SHEET", "32": "CUTTING TOOLS", "33": "WELDING",
	"41": "LUMBER / SHEET", "42": "DOWELS / TRIM",
	"51": "FILAMENT", "52": "NOZZLES / HOTEND", "53": "BUILD SURFACES",
	"61": "RESINS", "62": "MOLDS / SILICONE",
	"71": "LEATHER / HIDE", "72": "THREAD / HARDWARE",
	"81": "PAINT / STAIN", "82": "GLUE / ADHESIVES", "83": "ABRASIVES / POLISH",
	"91": "BENCH / HAND TOOLS", "92": "SOLDERING",
}

func (s *SQLite) seed(ctx context.Context) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		for n, label := range DefaultDepts {
			if _, err := tx.ExecContext(ctx, `INSERT INTO depts(n,label) VALUES(?,?)`, n, label); err != nil {
				return err
			}
		}
		codes := make([]string, 0, len(DefaultSections))
		for code := range DefaultSections {
			codes = append(codes, code)
		}
		sort.Strings(codes) // deterministic seed order keeps fresh DBs byte-comparable
		for _, code := range codes {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO sections(code,dept,digit,label) VALUES(?,?,?,?)`,
				code, int(code[0]-'0'), int(code[1]-'0'), DefaultSections[code]); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO meta(key,value) VALUES('schema_version','6'),('shop_name','')`); err != nil {
			return err
		}
		// Kept out of schema.sql because CREATE INDEX before the v2->v3 ALTER on
		// an existing attachments table would fail before migrate can add pid.
		if _, err := tx.ExecContext(ctx,
			`CREATE INDEX IF NOT EXISTS idx_attachments_pid ON attachments(pid, id)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`CREATE INDEX IF NOT EXISTS idx_items_class_order
			   ON items(class_dept, bin, name COLLATE NOCASE, cid)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`CREATE INDEX IF NOT EXISTS idx_items_class_sec
			   ON items(class_dept, class_sec, bin, name COLLATE NOCASE, cid)`); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, shelfTriggerSQL)
		return err
	})
}

func (s *SQLite) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// view runs a multi-statement read (a page count plus its rows, or the stats
// aggregates) inside one DEFERRED read transaction on a pinned connection. In WAL
// mode readers do not block the writer, and the count/rows cannot disagree because a
// phone wrote between the two statements. We issue BEGIN DEFERRED explicitly because
// the pool DSN sets _txlock=immediate for write transactions; database/sql BeginTx
// would otherwise take a write lock for a read.
func (s *SQLite) view(ctx context.Context, fn func(q queryer) error) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN DEFERRED"); err != nil {
		return err
	}
	done := false
	defer func() {
		if !done {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()
	if err := fn(conn); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	done = true
	return nil
}

func (s *SQLite) Close() error { return s.db.Close() }

// ── search normalization ────────────────────────────────────────────────────
// Matches the HTML app's rules exactly so a shop's muscle memory survives the port:
// "100uf" finds 100µF and "10kohm" finds 10kΩ from a plain keyboard.

var normReplacer = strings.NewReplacer("µ", "u", "Ω", "ohm", "ω", "ohm")

// Norm lowercases and folds the unit characters people cannot type.
func Norm(s string) string { return normReplacer.Replace(strings.ToLower(s)) }

// CIDStr renders the permanent short ID a physical label carries.
func CIDStr(cid int64) string { return fmt.Sprintf("C-%03d", cid) }

// haystack builds the searchable text for one item, including its location labels so
// "resistors" finds everything on that shelf. Stored on the row and rebuilt whenever
// the item or its shelf label changes.
func (s *SQLite) haystack(ctx context.Context, q queryer, it Item) (string, error) {
	parts := []string{
		it.Name, it.Value, it.Pkg, it.Part, it.Notes,
		fmt.Sprintf("bin %d", it.Bin), CIDStr(it.CID),
	}
	var deptLabel, secLabel string
	_ = q.QueryRowContext(ctx, `SELECT label FROM depts WHERE n=?`, it.Dept()).Scan(&deptLabel)
	_ = q.QueryRowContext(ctx, `SELECT label FROM sections WHERE code=?`,
		fmt.Sprintf("%d%d", it.Dept(), it.Section())).Scan(&secLabel)
	parts = append(parts, deptLabel, secLabel)
	// Custom field keys/labels/values and tags are searchable too (M34).
	if rows, err := q.QueryContext(ctx,
		`SELECT f.key, COALESCE(cf.label,''), f.value
		   FROM item_fields f LEFT JOIN custom_fields cf ON cf.key=f.key
		  WHERE f.cid=? ORDER BY f.key`, it.CID); err == nil {
		for rows.Next() {
			var key, label, value string
			if err := rows.Scan(&key, &label, &value); err != nil {
				rows.Close()
				return "", err
			}
			parts = append(parts, key, label, value)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return "", err
		}
		rows.Close()
	} else {
		return "", err
	}
	if rows, err := q.QueryContext(ctx, `SELECT tag FROM item_tags WHERE cid=? ORDER BY tag`, it.CID); err == nil {
		for rows.Next() {
			var tag string
			if err := rows.Scan(&tag); err != nil {
				rows.Close()
				return "", err
			}
			parts = append(parts, tag)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return "", err
		}
		rows.Close()
	} else {
		return "", err
	}
	return Norm(strings.Join(parts, " ")), nil
}

// queryer is satisfied by both *sql.DB and *sql.Tx.
type queryer interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}

// ── items ───────────────────────────────────────────────────────────────────

const itemCols = `cid,name,bin,qty,min,value,pkg,part,supplier,source,link,notes,created_at,updated_at,counted_at,cost_cents,class_dept,class_sec`

func scanItem(sc interface{ Scan(...any) error }) (Item, error) {
	var it Item
	var classDept, classSec int
	err := sc.Scan(&it.CID, &it.Name, &it.Bin, &it.Qty, &it.Min, &it.Value, &it.Pkg,
		&it.Part, &it.Supplier, &it.Source, &it.Link, &it.Notes,
		&it.CreatedAt, &it.UpdatedAt, &it.CountedAt, &it.CostCents, &classDept, &classSec)
	if err != nil {
		return Item{}, err
	}
	it.ClassDept = &classDept
	it.ClassSec = &classSec
	return it, nil
}

// classValues returns the effective classification (explicit when present,
// otherwise derived from the physical bin for legacy callers).
func classValues(it Item) (dept, sec int) {
	dept, sec = it.Bin/1000, (it.Bin/100)%10
	if it.ClassDept != nil {
		dept = *it.ClassDept
	}
	if it.ClassSec != nil {
		sec = *it.ClassSec
	}
	return dept, sec
}

// minTrigram is the shortest fragment the trigram index can match. Anything shorter
// falls back to a LIKE scan, which is fine because it is rare and still correct.
const minTrigram = 3

// ftsQuote renders a fragment as an FTS5 string literal ("" escapes a quote).
func ftsQuote(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

// buildFrom decides how the item table is reached. Search fragments of three or more
// characters go through the trigram index; shorter ones stay as LIKE predicates, so
// behavior is identical either way and only the speed differs.
func buildFrom(q ItemQuery) (from string, match string, likeToks []string) {
	for _, tok := range strings.Fields(Norm(q.Search)) {
		if len([]rune(tok)) >= minTrigram {
			if match != "" {
				match += " AND "
			}
			match += ftsQuote(tok)
		} else {
			likeToks = append(likeToks, tok)
		}
	}
	if match == "" {
		return " FROM items", "", likeToks
	}
	return " FROM items JOIN items_fts ON items_fts.rowid = items.cid", match, likeToks
}

// shelfOrder is the default walk-the-room order: bin, then case-insensitive name,
// then permanent CID as a stable tiebreaker so cursor paging cannot skip or repeat
// equal-named rows.
const shelfOrder = "bin, name COLLATE NOCASE, cid"

type itemCursor struct {
	Bin  int    `json:"b"`
	Name string `json:"n"`
	CID  int64  `json:"c"`
}

func encodeItemCursor(it Item) string {
	data, _ := json.Marshal(itemCursor{Bin: it.Bin, Name: it.Name, CID: it.CID})
	return base64.RawURLEncoding.EncodeToString(data)
}

func decodeItemCursor(s string) (itemCursor, error) {
	var c itemCursor
	data, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return c, errors.New("invalid cursor")
	}
	if err := json.Unmarshal(data, &c); err != nil || c.CID <= 0 {
		return c, errors.New("invalid cursor")
	}
	return c, nil
}

// buildQuery turns an ItemQuery into the FROM and WHERE halves of a statement plus
// their arguments. Search tokens are AND-matched as substrings — the same semantics
// as the HTML app, so results never change under a user's feet — but long fragments
// are served by the trigram index rather than a table scan. Cursor filtering is added
// separately in Items so the total count still describes all matches.
func buildQuery(q ItemQuery) (from, where string, args []any) {
	var conds []string

	from, match, likeToks := buildFrom(q)
	if match != "" {
		conds = append(conds, "items_fts MATCH ?")
		args = append(args, match)
	}
	for _, tok := range likeToks {
		conds = append(conds, "items.norm LIKE ? ESCAPE '\\'")
		args = append(args, "%"+escapeLike(tok)+"%")
	}
	if q.Bin != nil {
		conds = append(conds, "bin = ?")
		args = append(args, *q.Bin)
	}
	// Department/section slices follow the item's classification, not its physical
	// bin: an item classified in dept 1 can sit in dept 3's bin and still appears
	// under dept 1 (ADR 0031). Indexes start with class_dept/class_sec.
	if q.Dept != nil {
		conds = append(conds, "class_dept = ?")
		args = append(args, *q.Dept)
		if q.Sec != nil {
			conds = append(conds, "class_sec = ?")
			args = append(args, *q.Sec)
		}
	}
	if q.LowSet {
		conds = append(conds, "qty <= min")
	}
	if len(conds) == 0 {
		return from, "", nil
	}
	return from, " WHERE " + strings.Join(conds, " AND "), args
}

// escapeLike neutralizes the LIKE wildcards so a search for "50%" is a literal search.
func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

var sortCols = map[string]string{
	"name":    "name COLLATE NOCASE",
	"qty":     "qty",
	"updated": "updated_at",
}

// shelfCursorOK reports whether this query is the default shelf order that
// keyset pagination supports.
func shelfCursorOK(q ItemQuery) bool {
	return !q.Desc && !q.Approx && (q.Sort == "" || q.Sort == "bin")
}

// Items returns one page of matching items plus the full match count. Shelf-order
// queries also return NextCursor when more rows exist; fetching limit+1 rows
// detects the next page without needing a second query or trusting the count.
func (s *SQLite) Items(ctx context.Context, q ItemQuery) (Page[Item], error) {
	var page Page[Item]
	if q.Cursor != "" && !shelfCursorOK(q) {
		return page, errors.New("cursor paging needs the default shelf order (sort=bin, no desc/approx)")
	}
	from, where, args := buildQuery(q)
	rowWhere, rowBaseArgs := where, args
	if q.Cursor != "" {
		cur, err := decodeItemCursor(q.Cursor)
		if err != nil {
			return page, err
		}
		cond := "(bin, name COLLATE NOCASE, cid) > (?, ?, ?)"
		if rowWhere == "" {
			rowWhere = " WHERE " + cond
		} else {
			rowWhere += " AND " + cond
		}
		rowBaseArgs = append(append([]any{}, args...), cur.Bin, cur.Name, cur.CID)
	}

	order := shelfOrder
	if q.Sort != "" && q.Sort != "bin" {
		if o, ok := sortCols[q.Sort]; ok {
			order = o
		}
	}
	if q.Desc {
		if q.Sort == "" || q.Sort == "bin" {
			order = "bin DESC, name COLLATE NOCASE DESC, cid DESC"
		} else {
			order += " DESC"
		}
	}
	limit := q.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	fetchLimit := limit + 1

	var countSQL, rowSQL string
	countArgs := args
	rowArgs := append(append([]any{}, rowBaseArgs...), fetchLimit, q.Offset)

	if q.Approx {
		// Stop after CountCap matches and sort only within that candidate set. Both the
		// exact count and the global sort force SQLite to visit every match, which is
		// what made a common word cost 68ms per keystroke; the user is reading the top
		// handful of rows, so neither is worth paying for on every character typed.
		countSQL = `SELECT COUNT(*) FROM (SELECT items.cid` + from + where + ` LIMIT ?)`
		countArgs = append(append([]any{}, args...), CountCap+1)
		rowSQL = `SELECT ` + itemCols + ` FROM (SELECT ` + itemCols + from + rowWhere +
			` LIMIT ?) ORDER BY ` + order + ` LIMIT ? OFFSET ?`
		rowArgs = append(append([]any{}, rowBaseArgs...), CountCap, fetchLimit, q.Offset)
	} else {
		countSQL = `SELECT COUNT(*)` + from + where
		rowSQL = `SELECT ` + itemCols + from + rowWhere + ` ORDER BY ` + order + ` LIMIT ? OFFSET ?`
	}

	err := s.view(ctx, func(qr queryer) error {
		if !q.SkipCount {
			if err := qr.QueryRowContext(ctx, countSQL, countArgs...).Scan(&page.Total); err != nil {
				return err
			}
			if q.Approx && page.Total > CountCap {
				page.Total, page.Capped = CountCap, true
			}
		}
		rows, err := qr.QueryContext(ctx, rowSQL, rowArgs...)
		if err != nil {
			return err
		}
		defer rows.Close()
		all := make([]Item, 0, fetchLimit)
		for rows.Next() {
			it, err := scanItem(rows)
			if err != nil {
				return err
			}
			all = append(all, it)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(all) > limit {
			page.Rows = all[:limit]
			if shelfCursorOK(q) {
				page.NextCursor = encodeItemCursor(page.Rows[len(page.Rows)-1])
			}
		} else {
			page.Rows = all
		}
		return nil
	})
	return page, err
}

// Item fetches one item by its permanent CID.
func (s *SQLite) Item(ctx context.Context, cid int64) (Item, error) {
	it, err := scanItem(s.db.QueryRowContext(ctx, `SELECT `+itemCols+` FROM items WHERE cid=?`, cid))
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, ErrNotFound
	}
	return it, err
}

// AddItem inserts a new item, assigning it a permanent CID, and logs the mutation.
func (s *SQLite) AddItem(ctx context.Context, it Item) (Item, error) {
	if err := validateItem(it); err != nil {
		return Item{}, err
	}
	classDept, classSec := classValues(it)
	it.SetClassification(classDept, classSec)
	now := time.Now().UnixMilli()
	it.CreatedAt, it.UpdatedAt = now, now

	err := s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO items(name,norm,bin,class_dept,class_sec,qty,min,cost_cents,value,pkg,part,supplier,source,link,notes,created_at,updated_at)
			 VALUES(?,'',?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			it.Name, it.Bin, classDept, classSec, it.Qty, it.Min, it.CostCents, it.Value, it.Pkg, it.Part,
			it.Supplier, it.Source, it.Link, it.Notes, now, now)
		if err != nil {
			return err
		}
		if it.CID, err = res.LastInsertId(); err != nil {
			return err
		}
		// norm needs the CID (labels are searchable by C-ID), so it is a second pass
		hay, err := s.haystack(ctx, tx, it)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE items SET norm=? WHERE cid=?`, hay, it.CID); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx,
			`INSERT INTO item_locations(cid,bin,qty) VALUES(?,?,?)`, it.CID, it.Bin, it.Qty); err != nil {
			return err
		}
		undo, _ := json.Marshal(map[string]any{"cid": it.CID})
		return appendLog(ctx, tx, "add",
			fmt.Sprintf("added %s %s x%d to bin %04d", CIDStr(it.CID), it.Name, it.Qty, it.Bin),
			&it.CID, string(undo))
	})
	return it, err
}

// BulkAdd inserts many items under a single transaction, prepared statement, and log
// entry. This is the import path: one 10k-row spreadsheet is one undoable action, and
// the per-row cost drops by roughly two orders of magnitude versus looping AddItem.
//
// Department and section labels are looked up once and cached rather than re-queried
// per row, which is what made the naive version quadratic-feeling on large imports.
func (s *SQLite) BulkAdd(ctx context.Context, items []Item, source string) (int, error) {
	if len(items) == 0 {
		return 0, nil
	}
	for i, it := range items {
		if err := validateItem(it); err != nil {
			return 0, fmt.Errorf("row %d: %w", i+1, err)
		}
	}
	now := time.Now().UnixMilli()
	var first, last int64

	err := s.tx(ctx, func(tx *sql.Tx) error {
		labels, err := loadLabels(ctx, tx)
		if err != nil {
			return err
		}

		// The CID is part of the searchable text, and SQLite hands it out only on
		// insert. Reserving the block up front lets each row be written once instead
		// of inserted and then updated.
		//
		// Use sqlite_sequence as well as MAX(cid): AUTOINCREMENT keeps the high
		// water mark even after the highest-numbered item is deleted, and a label
		// printed for that deleted item must never be reused by an import. MAX(cid)
		// alone would hand the deleted C-ID to the next imported row.
		var next int64
		if err := tx.QueryRowContext(ctx, `
			SELECT MAX(
				COALESCE((SELECT MAX(cid) FROM items), 0),
				COALESCE((SELECT seq FROM sqlite_sequence WHERE name='items'), 0)
			) + 1`).Scan(&next); err != nil {
			return err
		}
		first = next

		// Per-row FTS and shelf-counter triggers made a 100k-row import take ~57s.
		// Inside this one write transaction we drop just the two INSERT triggers,
		// bulk-load the rows, index the new CID block and merge its shelf counts in
		// two set-based statements, then recreate the triggers before commit. SQLite
		// DDL is transactional, so a rollback restores the triggers intact. The
		// write transaction blocks other writers while the triggers are absent, so
		// no concurrent insert can slip past the index.
		if _, err := tx.ExecContext(ctx, `DROP TRIGGER items_fts_ai`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DROP TRIGGER shelf_ai`); err != nil {
			return err
		}

		ins, err := tx.PrepareContext(ctx,
			`INSERT INTO items(name,norm,bin,class_dept,class_sec,qty,min,cost_cents,value,pkg,part,supplier,source,link,notes,created_at,updated_at)
			 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
		if err != nil {
			return err
		}
		defer ins.Close()

		for _, it := range items {
			it.CID = next
			classDept, classSec := classValues(it)
			hay := Norm(strings.Join([]string{
				it.Name, it.Value, it.Pkg, it.Part, it.Notes,
				fmt.Sprintf("bin %d", it.Bin), CIDStr(it.CID),
				labels[fmt.Sprintf("d%d", classDept)],
				labels[fmt.Sprintf("%d%d", classDept, classSec)],
			}, " "))
			res, err := ins.ExecContext(ctx, it.Name, hay, it.Bin, classDept, classSec, it.Qty, it.Min,
				it.CostCents, it.Value, it.Pkg, it.Part, it.Supplier, it.Source, it.Link, it.Notes,
				now, now)
			if err != nil {
				return err
			}
			cid, _ := res.LastInsertId()
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO item_locations(cid,bin,qty) VALUES(?,?,?)`, cid, it.Bin, it.Qty); err != nil {
				return err
			}
			next++
		}
		last = next - 1

		if _, err := tx.ExecContext(ctx,
			`INSERT INTO items_fts(rowid, norm) SELECT cid, norm FROM items WHERE cid BETWEEN ? AND ?`,
			first, last); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO shelf_counts(dept, digit, items, qty)
			SELECT class_dept, class_sec, COUNT(*), COALESCE(SUM(qty),0)
			  FROM items
			 WHERE cid BETWEEN ? AND ?
			 GROUP BY class_dept, class_sec
			ON CONFLICT(dept, digit) DO UPDATE
			   SET items = shelf_counts.items + excluded.items,
			       qty   = shelf_counts.qty + excluded.qty`,
			first, last); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			CREATE TRIGGER items_fts_ai AFTER INSERT ON items BEGIN
			  INSERT INTO items_fts(rowid, norm) VALUES (new.cid, new.norm);
			END`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, shelfInsertTriggerSQL); err != nil {
			return err
		}

		undo, _ := json.Marshal(map[string]any{"from": first, "to": last})
		return appendLog(ctx, tx, "import",
			fmt.Sprintf("imported %d items (%s)", len(items), source), nil, string(undo))
	})
	if err != nil {
		return 0, err
	}
	return len(items), nil
}

// loadLabels reads every department and section label in two queries so a bulk insert
// does not hit the database once per row just to build search text.
func loadLabels(ctx context.Context, q queryer) (map[string]string, error) {
	out := make(map[string]string, 48)

	rows, err := q.QueryContext(ctx, `SELECT n, label FROM depts`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var n int
		var label string
		if err := rows.Scan(&n, &label); err != nil {
			rows.Close()
			return nil, err
		}
		out[fmt.Sprintf("d%d", n)] = label
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = q.QueryContext(ctx, `SELECT code, label FROM sections`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var code, label string
		if err := rows.Scan(&code, &label); err != nil {
			return nil, err
		}
		out[code] = label
	}
	return out, rows.Err()
}

// patchable lists the columns a PATCH may touch. Anything else is rejected rather
// than silently ignored, so a typo in a client never quietly drops an edit.
var patchable = map[string]bool{
	"name": true, "bin": true, "qty": true, "min": true, "value": true, "pkg": true,
	"part": true, "supplier": true, "source": true, "link": true, "notes": true,
	"cost_cents": true,
	"class_dept": true, "class_sec": true,
	"dept": true, "section": true, "sec": true,
}

// validateItem enforces the physical invariants at the store boundary, not just
// in CLI/HTTP callers: a bin is four digits, quantities are non-negative, and an
// item always has a name. Classification fields are optional (defaulting to the
// bin digits); when supplied they must be digits 0-9.
func validateItem(it Item) error {
	if strings.TrimSpace(it.Name) == "" {
		return errors.New("name is required")
	}
	if it.Bin < 0 || it.Bin > 9999 {
		return fmt.Errorf("bin must be 0-9999, got %d", it.Bin)
	}
	if it.Qty < 0 || it.Min < 0 {
		return errors.New("qty and min cannot be negative")
	}
	if it.ClassDept != nil && (*it.ClassDept < 0 || *it.ClassDept > 9) {
		return fmt.Errorf("department must be 0-9, got %d", *it.ClassDept)
	}
	if it.ClassSec != nil && (*it.ClassSec < 0 || *it.ClassSec > 9) {
		return fmt.Errorf("section must be 0-9, got %d", *it.ClassSec)
	}
	return nil
}

// patchInt reads an integer from CLI/JSON patch maps without silently truncating
// floats or accepting numeric strings.
func patchInt(v any) (int, error) {
	switch n := v.(type) {
	case int:
		return n, nil
	case int32:
		return int(n), nil
	case int64:
		return int(n), nil
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) || n != math.Trunc(n) ||
			n < math.MinInt32 || n > math.MaxInt32 {
			return 0, errors.New("must be a whole number")
		}
		return int(n), nil
	case json.Number:
		v64, err := n.Int64()
		if err != nil {
			return 0, errors.New("must be a whole number")
		}
		return int(v64), nil
	default:
		return 0, errors.New("must be a whole number")
	}
}

// normalizeItemPatch validates and normalizes a partial edit map. Returning a
// fresh map keeps callers from mutating shared maps and makes deterministic SQL
// building independent of map iteration order.
func normalizeItemPatch(patch map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(patch))
	for col, raw := range patch {
		if !patchable[col] {
			return nil, fmt.Errorf("field %q is not editable", col)
		}
		inCol := col
		switch col {
		case "dept":
			col = "class_dept"
		case "section", "sec":
			col = "class_sec"
		}
		if _, exists := out[col]; exists {
			return nil, fmt.Errorf("field %q was given more than once", inCol)
		}
		switch col {
		case "bin", "qty", "min":
			n, err := patchInt(raw)
			if err != nil {
				return nil, fmt.Errorf("%s %w", col, err)
			}
			if col == "bin" && (n < 0 || n > 9999) {
				return nil, fmt.Errorf("bin must be 0-9999, got %d", n)
			}
			if col != "bin" && n < 0 {
				return nil, fmt.Errorf("%s cannot be negative", col)
			}
			out[col] = n
		case "class_dept", "class_sec":
			n, err := patchInt(raw)
			if err != nil {
				return nil, fmt.Errorf("%s %w", inCol, err)
			}
			if n < 0 || n > 9 {
				return nil, fmt.Errorf("%s must be 0-9, got %d", inCol, n)
			}
			out[col] = n
		case "name":
			s, ok := raw.(string)
			if !ok || strings.TrimSpace(s) == "" {
				return nil, errors.New("name must be a non-empty string")
			}
			out[col] = s
		case "cost_cents":
			n, err := patchInt(raw)
			if err != nil {
				return nil, fmt.Errorf("cost_cents %w", err)
			}
			if n < 0 {
				return nil, errors.New("cost_cents cannot be negative")
			}
			out[col] = n
		default:
			s, ok := raw.(string)
			if !ok {
				return nil, fmt.Errorf("%s must be a string", col)
			}
			out[col] = s
		}
	}
	return out, nil
}

// UpdateItem applies a partial edit and records the before-state for undo.
// A bin edit consolidates the item into the new bin (the historical move
// semantics); a qty edit resizes the distribution while preserving its split.
func (s *SQLite) UpdateItem(ctx context.Context, cid int64, patch map[string]any) (Item, error) {
	norm, err := normalizeItemPatch(patch)
	if err != nil {
		return Item{}, err
	}
	var out Item
	err = s.tx(ctx, func(tx *sql.Tx) error {
		before, err := scanItem(tx.QueryRowContext(ctx, `SELECT `+itemCols+` FROM items WHERE cid=?`, cid))
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		beforeLocs, err := loadLocations(ctx, tx, cid)
		if err != nil {
			return err
		}
		if len(beforeLocs) == 0 {
			beforeLocs = []ItemLocation{{CID: cid, Bin: before.Bin, Qty: before.Qty}}
		}

		// Sort the column names FIRST, then build the SET list and its arguments in
		// that same order — a map iterates randomly, and sorting the SQL fragments
		// afterwards would silently pair each column with the wrong value.
		cols := make([]string, 0, len(norm))
		for col := range norm {
			cols = append(cols, col)
		}
		if len(cols) == 0 {
			out = before
			return nil
		}
		sort.Strings(cols) // stable SQL text keeps the statement cache effective

		sets := make([]string, 0, len(cols)+1)
		args := make([]any, 0, len(cols)+2)
		for _, col := range cols {
			sets = append(sets, col+"=?")
			args = append(args, norm[col])
		}
		sets = append(sets, "updated_at=?")
		args = append(args, time.Now().UnixMilli(), cid)

		if _, err := tx.ExecContext(ctx,
			`UPDATE items SET `+strings.Join(sets, ",")+` WHERE cid=?`, args...); err != nil {
			return err
		}

		// Keep item_locations authoritative after edits that change quantity/bin.
		newBin, binChanged := before.Bin, false
		if v, ok := norm["bin"]; ok {
			newBin, binChanged = v.(int), true
		}
		newQty, qtyChanged := before.Qty, false
		if v, ok := norm["qty"]; ok {
			newQty, qtyChanged = v.(int), true
		}
		if binChanged {
			// Move/consolidate all stock into the requested bin.
			if err := setItemLocations(ctx, tx, cid, newBin,
				[]ItemLocation{{Bin: newBin, Qty: newQty}}, true); err != nil {
				return err
			}
		} else if qtyChanged {
			locs := resizeLocations(beforeLocs, before.Bin, newQty)
			if err := setItemLocations(ctx, tx, cid, before.Bin, locs, true); err != nil {
				return err
			}
		}

		if out, err = scanItem(tx.QueryRowContext(ctx, `SELECT `+itemCols+` FROM items WHERE cid=?`, cid)); err != nil {
			return err
		}
		hay, err := s.haystack(ctx, tx, out)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE items SET norm=? WHERE cid=?`, hay, cid); err != nil {
			return err
		}
		undo, _ := json.Marshal(map[string]any{
			"cid": cid, "before": before, "locations": beforeLocs, "primary": before.Bin,
		})
		return appendLog(ctx, tx, "edit", "edited "+CIDStr(cid)+" "+out.Name, &cid, string(undo))
	})
	return out, err
}

// DeleteItem removes an item, stashing the whole row and its location split in
// the undo payload so a mis-delete restores with its CID intact — the label on
// the drawer stays valid.
func (s *SQLite) DeleteItem(ctx context.Context, cid int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		before, err := scanItem(tx.QueryRowContext(ctx, `SELECT `+itemCols+` FROM items WHERE cid=?`, cid))
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		locs, err := loadLocations(ctx, tx, cid)
		if err != nil {
			return err
		}
		if len(locs) == 0 {
			locs = []ItemLocation{{CID: cid, Bin: before.Bin, Qty: before.Qty}}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM items WHERE cid=?`, cid); err != nil {
			return err
		}
		undo, _ := json.Marshal(map[string]any{
			"cid": cid, "item": before, "locations": locs, "primary": before.Bin,
		})
		return appendLog(ctx, tx, "del", "deleted "+CIDStr(cid)+" "+before.Name, &cid, string(undo))
	})
}

// AdjustQty is take/stock as one atomic transaction. Positive deltas add to the
// primary bin; negative deltas consume the primary bin first, then overflow
// bins, and promote the lowest remaining bin when the primary empties.
func (s *SQLite) AdjustQty(ctx context.Context, cid int64, delta int) (Item, error) {
	var out Item
	err := s.tx(ctx, func(tx *sql.Tx) error {
		before, err := scanItem(tx.QueryRowContext(ctx, `SELECT `+itemCols+` FROM items WHERE cid=?`, cid))
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		beforeLocs, err := loadLocations(ctx, tx, cid)
		if err != nil {
			return err
		}
		if len(beforeLocs) == 0 {
			beforeLocs = []ItemLocation{{CID: cid, Bin: before.Bin, Qty: before.Qty}}
		}
		var afterLocs []ItemLocation
		if delta >= 0 {
			afterLocs = addToLocations(beforeLocs, before.Bin, delta)
		} else {
			take := -delta
			if take > before.Qty {
				take = before.Qty
			}
			afterLocs = consumeLocations(beforeLocs, before.Bin, take)
		}
		if err := setItemLocations(ctx, tx, cid, before.Bin, afterLocs, true); err != nil {
			return err
		}
		if out, err = scanItem(tx.QueryRowContext(ctx, `SELECT `+itemCols+` FROM items WHERE cid=?`, cid)); err != nil {
			return err
		}
		op, verb := "stock", "added"
		if delta < 0 {
			op, verb = "take", "took"
		}
		n := delta
		if n < 0 {
			n = -n
		}
		undo, _ := json.Marshal(map[string]any{
			"cid": cid, "delta": delta, "locations": beforeLocs, "primary": before.Bin,
		})
		return appendLog(ctx, tx, op,
			fmt.Sprintf("%s %d %s (now %d)", verb, n, out.Name, out.Qty), &cid, string(undo))
	})
	return out, err
}

// NextFreeBin returns the next unused bin in a department/section, counting up from
// xx10. Accepting the suggestion is what keeps the whole Dewey system self-organizing.
func (s *SQLite) NextFreeBin(ctx context.Context, dept, sec int) (int, error) {
	if dept < 0 || dept > 9 || sec < 0 || sec > 9 {
		return 0, fmt.Errorf("department and section must be 0-9 (got %d%d)", dept, sec)
	}
	base := dept*1000 + sec*100
	// Physical bins can be shared across classifications, so avoid any bin that
	// already appears in either the primary item row or a secondary location.
	rows, err := s.db.QueryContext(ctx, `
		SELECT bin FROM items WHERE bin >= ? AND bin < ?
		UNION
		SELECT bin FROM item_locations WHERE bin >= ? AND bin < ?
		ORDER BY bin`, base, base+100, base, base+100)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	taken := map[int]bool{}
	for rows.Next() {
		var b int
		if err := rows.Scan(&b); err != nil {
			return 0, err
		}
		taken[b] = true
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for b := base + 1; b < base+100; b++ {
		if !taken[b] {
			return b, nil
		}
	}
	return 0, fmt.Errorf("section %d%d is full", dept, sec)
}

// ── layout ──────────────────────────────────────────────────────────────────

// Depts lists the ten departments with live item and piece counts, aggregated by the
// database rather than by walking rows.
func (s *SQLite) Depts(ctx context.Context) ([]Dept, error) {
	// Reads the trigger-maintained counters (at most 100 rows) instead of aggregating
	// the item table. This is what keeps the home screen instant at any inventory size.
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.n, d.label,
		       COALESCE(SUM(c.items), 0), COALESCE(SUM(c.qty), 0)
		  FROM depts d
		  LEFT JOIN shelf_counts c ON c.dept = d.n
		 GROUP BY d.n, d.label
		 ORDER BY d.n`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Dept, 0, 10)
	for rows.Next() {
		var d Dept
		if err := rows.Scan(&d.N, &d.Label, &d.Items, &d.Qty); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Sections lists the shelves in one department, or all of them when dept < 0.
func (s *SQLite) Sections(ctx context.Context, dept int) ([]Section, error) {
	// Same counter table as Depts — a direct key lookup per shelf.
	q := `SELECT s.code, s.dept, s.digit, s.label, COALESCE(c.items, 0)
	        FROM sections s
	        LEFT JOIN shelf_counts c ON c.dept = s.dept AND c.digit = s.digit`
	var args []any
	if dept >= 0 {
		q += ` WHERE s.dept = ?`
		args = append(args, dept)
	}
	q += ` ORDER BY s.code`

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Section{}
	for rows.Next() {
		var sec Section
		if err := rows.Scan(&sec.Code, &sec.Dept, &sec.Digit, &sec.Label, &sec.Items); err != nil {
			return nil, err
		}
		out = append(out, sec)
	}
	return out, rows.Err()
}

// SetDept renames a department and refreshes the search text of everything on it.
func (s *SQLite) SetDept(ctx context.Context, n int, label string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO depts(n,label) VALUES(?,?)
			 ON CONFLICT(n) DO UPDATE SET label=excluded.label`, n, label); err != nil {
			return err
		}
		if err := s.reindexDept(ctx, tx, n); err != nil {
			return err
		}
		return appendLog(ctx, tx, "dept", fmt.Sprintf("renamed department %d to %s", n, label), nil, "")
	})
}

// SetSection renames a shelf. An empty label clears it, which is refused while the
// shelf still holds items — the user is told to move them first.
func (s *SQLite) SetSection(ctx context.Context, code, label string) error {
	if len(code) != 2 || code[0] < '0' || code[0] > '9' || code[1] < '0' || code[1] > '9' {
		return fmt.Errorf("section code must be two digits, got %q", code)
	}
	dept, digit := int(code[0]-'0'), int(code[1]-'0')

	return s.tx(ctx, func(tx *sql.Tx) error {
		if label == "" {
			var n int
			if err := tx.QueryRowContext(ctx,
				`SELECT COUNT(*) FROM items WHERE class_dept = ? AND class_sec = ?`,
				dept, digit).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				return fmt.Errorf("section %s still holds %d items — move or remove them first", code, n)
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM sections WHERE code=?`, code); err != nil {
				return err
			}
			return appendLog(ctx, tx, "section", "cleared section "+code, nil, "")
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO sections(code,dept,digit,label) VALUES(?,?,?,?)
			 ON CONFLICT(code) DO UPDATE SET label=excluded.label`,
			code, dept, digit, label); err != nil {
			return err
		}
		if err := s.reindexDept(ctx, tx, dept); err != nil {
			return err
		}
		return appendLog(ctx, tx, "section", "renamed section "+code+" to "+label, nil, "")
	})
}

// reindexDept rebuilds the search haystack for every item in a department, which is
// needed whenever a department or shelf label changes.
func (s *SQLite) reindexDept(ctx context.Context, tx *sql.Tx, dept int) error {
	rows, err := tx.QueryContext(ctx, `SELECT `+itemCols+` FROM items WHERE class_dept = ?`, dept)
	if err != nil {
		return err
	}
	var items []Item
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			rows.Close()
			return err
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, it := range items {
		hay, err := s.haystack(ctx, tx, it)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE items SET norm=? WHERE cid=?`, hay, it.CID); err != nil {
			return err
		}
	}
	return nil
}

// ── projects ────────────────────────────────────────────────────────────────

const projCols = `p.pid, p.name, p.notes, p.status, p.created_at, p.active`

func scanProject(sc interface{ Scan(...any) error }) (Project, error) {
	var p Project
	err := sc.Scan(&p.PID, &p.Name, &p.Notes, &p.Status, &p.CreatedAt, &p.Active, &p.Parts)
	return p, err
}

// Projects lists builds with their BOM line counts.
func (s *SQLite) Projects(ctx context.Context) ([]Project, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+projCols+`, COALESCE(COUNT(b.cid), 0)
		  FROM projects p
		  LEFT JOIN bom b ON b.pid = p.pid
		 GROUP BY p.pid, p.name, p.notes, p.status, p.created_at, p.active
		 ORDER BY p.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Project fetches one build.
func (s *SQLite) Project(ctx context.Context, pid int64) (Project, error) {
	p, err := scanProject(s.db.QueryRowContext(ctx, `
		SELECT `+projCols+`, COALESCE(COUNT(b.cid), 0)
		  FROM projects p LEFT JOIN bom b ON b.pid = p.pid
		 WHERE p.pid = ?
		 GROUP BY p.pid, p.name, p.notes, p.status, p.created_at, p.active`, pid))
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	return p, err
}

// AddProject starts a new build.
func (s *SQLite) AddProject(ctx context.Context, name string) (Project, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Project{}, errors.New("a project needs a name")
	}
	var p Project
	err := s.tx(ctx, func(tx *sql.Tx) error {
		now := time.Now().UnixMilli()
		res, err := tx.ExecContext(ctx,
			`INSERT INTO projects(name, created_at) VALUES(?,?)`, name, now)
		if err != nil {
			return err
		}
		pid, err := res.LastInsertId()
		if err != nil {
			return err
		}
		p = Project{PID: pid, Name: name, Status: "planning", CreatedAt: now}
		undo, _ := json.Marshal(map[string]any{"pid": pid})
		return appendLog(ctx, tx, "proj.add", "started project "+name, nil, string(undo))
	})
	return p, err
}

var projPatchable = map[string]bool{"name": true, "notes": true, "status": true}

func validateProjectPatch(patch map[string]any) error {
	for col, raw := range patch {
		if !projPatchable[col] {
			return fmt.Errorf("field %q is not editable on a project", col)
		}
		s, ok := raw.(string)
		if !ok {
			return fmt.Errorf("%s must be a string", col)
		}
		switch col {
		case "name":
			if strings.TrimSpace(s) == "" {
				return errors.New("project name cannot be empty")
			}
		case "status":
			if s != "planning" && s != "building" && s != "done" {
				return fmt.Errorf("project status must be planning, building, or done (got %q)", s)
			}
		}
	}
	return nil
}

// UpdateProject edits a build's fields, recording the before-state for undo.
func (s *SQLite) UpdateProject(ctx context.Context, pid int64, patch map[string]any) (Project, error) {
	if err := validateProjectPatch(patch); err != nil {
		return Project{}, err
	}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var before Project
		err := tx.QueryRowContext(ctx,
			`SELECT pid, name, notes, status FROM projects WHERE pid=?`, pid).
			Scan(&before.PID, &before.Name, &before.Notes, &before.Status)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		cols := make([]string, 0, len(patch))
		for col := range patch {
			if !projPatchable[col] {
				return fmt.Errorf("field %q is not editable on a project", col)
			}
			cols = append(cols, col)
		}
		if len(cols) == 0 {
			return nil
		}
		sort.Strings(cols) // columns and their values must be ordered together
		sets := make([]string, 0, len(cols))
		args := make([]any, 0, len(cols)+1)
		for _, c := range cols {
			sets = append(sets, c+"=?")
			args = append(args, patch[c])
		}
		args = append(args, pid)
		if _, err := tx.ExecContext(ctx,
			`UPDATE projects SET `+strings.Join(sets, ",")+` WHERE pid=?`, args...); err != nil {
			return err
		}
		undo, _ := json.Marshal(map[string]any{"pid": pid, "projBefore": before})
		return appendLog(ctx, tx, "proj.edit", "edited project "+before.Name, nil, string(undo))
	})
	if err != nil {
		return Project{}, err
	}
	return s.Project(ctx, pid)
}

// DeleteProject removes a build and its BOM lines. The lines go with it through the
// foreign key, and the whole thing is stashed so undo can put it back.
func (s *SQLite) DeleteProject(ctx context.Context, pid int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var p Project
		err := tx.QueryRowContext(ctx,
			`SELECT pid, name, notes, status, created_at FROM projects WHERE pid=?`, pid).
			Scan(&p.PID, &p.Name, &p.Notes, &p.Status, &p.CreatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT cid, qty FROM bom WHERE pid=?`, pid)
		if err != nil {
			return err
		}
		var lines []bomSnapshot
		for rows.Next() {
			var l bomSnapshot
			if err := rows.Scan(&l.CID, &l.Qty); err != nil {
				rows.Close()
				return err
			}
			lines = append(lines, l)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		crows, err := tx.QueryContext(ctx,
			`SELECT parent_pid, child_pid, qty FROM project_components WHERE parent_pid=? OR child_pid=? ORDER BY parent_pid, child_pid`, pid, pid)
		if err != nil {
			return err
		}
		var links []projCompLink
		for crows.Next() {
			var l projCompLink
			if err := crows.Scan(&l.Parent, &l.Child, &l.Qty); err != nil {
				crows.Close()
				return err
			}
			links = append(links, l)
		}
		crows.Close()
		if err := crows.Err(); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM project_components WHERE parent_pid=? OR child_pid=?`, pid, pid); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM projects WHERE pid=?`, pid); err != nil {
			return err
		}
		undo, _ := json.Marshal(map[string]any{"projGone": p, "bomGone": lines, "projCompGone": links})
		return appendLog(ctx, tx, "proj.del", "deleted project "+p.Name, nil, string(undo))
	})
}

// bomSnapshot is one stashed BOM line, used to restore a deleted project.
type bomSnapshot struct {
	CID int64 `json:"cid"`
	Qty int   `json:"qty"`
}

// SetActiveProject marks one build active and clears the rest. Exactly one project is
// active at a time, which is what the graph and the build flow key off.
func (s *SQLite) SetActiveProject(ctx context.Context, pid int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE projects SET active=0 WHERE active=1`); err != nil {
			return err
		}
		if pid <= 0 {
			return nil
		}
		res, err := tx.ExecContext(ctx, `UPDATE projects SET active=1 WHERE pid=?`, pid)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// SetBomLine adds a part to a build, or changes how many the build needs.
func (s *SQLite) SetBomLine(ctx context.Context, pid, cid int64, need int) error {
	if need < 1 {
		return fmt.Errorf("a BOM line needs at least 1")
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var before int
		err := tx.QueryRowContext(ctx, `SELECT qty FROM bom WHERE pid=? AND cid=?`, pid, cid).Scan(&before)
		existed := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO bom(pid,cid,qty) VALUES(?,?,?)
			 ON CONFLICT(pid,cid) DO UPDATE SET qty=excluded.qty`, pid, cid, need); err != nil {
			return err
		}
		var name string
		tx.QueryRowContext(ctx, `SELECT name FROM items WHERE cid=?`, cid).Scan(&name)
		verb := "added"
		if existed {
			verb = "changed to"
		}
		undo, _ := json.Marshal(map[string]any{
			"pid": pid, "cid": cid, "bomBefore": before, "bomExisted": existed})
		return appendLog(ctx, tx, "bom.set",
			fmt.Sprintf("%s %d x %s in the build", verb, need, name), &cid, string(undo))
	})
}

// RemoveBomLine drops a part from a build.
func (s *SQLite) RemoveBomLine(ctx context.Context, pid, cid int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var before int
		err := tx.QueryRowContext(ctx, `SELECT qty FROM bom WHERE pid=? AND cid=?`, pid, cid).Scan(&before)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM bom WHERE pid=? AND cid=?`, pid, cid); err != nil {
			return err
		}
		var name string
		tx.QueryRowContext(ctx, `SELECT name FROM items WHERE cid=?`, cid).Scan(&name)
		undo, _ := json.Marshal(map[string]any{
			"pid": pid, "cid": cid, "bomBefore": before, "bomExisted": true, "bomRemoved": true})
		return appendLog(ctx, tx, "bom.del", "removed "+name+" from the build", &cid, string(undo))
	})
}

// Bom returns a project's part list joined against current stock, so the UI can show
// "need 4, have 2" without a second round trip per line.
//
// Like the other list methods here it returns an empty slice rather than nil, so the
// JSON layer emits [] and clients never have to guard against null.
func (s *SQLite) Bom(ctx context.Context, pid int64) ([]BomLine, error) {
	return expandBom(ctx, s.db, pid)
}

// ── log / undo ──────────────────────────────────────────────────────────────

func appendLog(ctx context.Context, tx *sql.Tx, op, text string, cid *int64, undo string) error {
	var u any
	if undo != "" {
		u = undo
	}
	// Who is doing this rides in the context, so every one of the call sites below gets
	// it without being changed. Empty means nobody said, which is recorded as-is rather
	// than guessed at.
	// A fresh mutation starts a new history branch: stale redo snapshots from an
	// undone future must never resurrect on top of it.
	if _, err := tx.ExecContext(ctx, `UPDATE log SET redo=NULL WHERE redo IS NOT NULL`); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx,
		`INSERT INTO log(ts,op,text,cid,operator,undo) VALUES(?,?,?,?,?,?)`,
		time.Now().UnixMilli(), op, text, cid, OperatorFrom(ctx), u)
	return err
}

// Log returns one page of activity, newest first, optionally narrowed to one person or
// one item. The count matches the filter — a page saying "12 of 4000" when you asked for
// one person's changes would be answering a question nobody asked.
func (s *SQLite) Log(ctx context.Context, q LogQuery) (Page[LogEntry], error) {
	var page Page[LogEntry]

	where, args := "", []any{}
	if op := CleanOperator(q.Operator); op != "" {
		// Matched case-insensitively: people type their own name inconsistently, and
		// "recent by dave" finding nothing because they once typed "Dave" is a bug to
		// the person using it.
		where += " AND operator = ? COLLATE NOCASE"
		args = append(args, op)
	}
	if q.CID != nil {
		where += " AND cid = ?"
		args = append(args, *q.CID)
	}
	if where != "" {
		where = " WHERE 1=1" + where
	}

	limit, offset := q.Limit, q.Offset
	if limit <= 0 || limit > MaxLimit {
		limit = 20
	}
	err := s.view(ctx, func(q1 queryer) error {
		if err := q1.QueryRowContext(ctx, `SELECT COUNT(*) FROM log`+where, args...).
			Scan(&page.Total); err != nil {
			return err
		}
		rows, err := q1.QueryContext(ctx,
			`SELECT id, ts, op, text, cid, operator, undo IS NOT NULL, undone
			   FROM log`+where+` ORDER BY id DESC LIMIT ? OFFSET ?`,
			append(append([]any{}, args...), limit, offset)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e LogEntry
			if err := rows.Scan(&e.ID, &e.TS, &e.Op, &e.Text, &e.CID, &e.Operator, &e.Undoable, &e.Undone); err != nil {
				return err
			}
			page.Rows = append(page.Rows, e)
		}
		return rows.Err()
	})
	return page, err
}

// logPayload is the decoded JSON for undo and redo log payloads. Separate
// fields may be populated depending on the op and direction; new fields are
// additive so old undo payloads keep replaying.
type logPayload struct {
	CID              int64           `json:"cid"`
	Delta            int             `json:"delta"`
	Item             *Item           `json:"item"`
	Before           *Item           `json:"before"`
	From             int64           `json:"from"`
	To               int64           `json:"to"`
	Cids             []int64         `json:"cids"`
	ReminderID       int64           `json:"id"`
	ReminderAfter    *Reminder       `json:"reminderAfter"`
	ReminderDoneAt   *int64          `json:"reminderDoneAt"`
	AttachmentID     int64           `json:"attachmentID"`
	AttachmentBefore *attachmentBlob `json:"attachmentBefore"`
	AttachmentAfter  *attachmentBlob `json:"attachmentAfter"`
	CompParent       int64           `json:"parent"`
	CompChild        int64           `json:"child"`
	CompBefore       int             `json:"compBefore"`
	CompExisted      bool            `json:"compExisted"`
	CompAfterQty     int             `json:"compAfterQty"`
	CompAfterExisted bool            `json:"compAfterExisted"`

	BuildTook []struct {
		CID       int64          `json:"cid"`
		Qty       int            `json:"qty"`
		Locations []ItemLocation `json:"locations,omitempty"`
		Primary   int            `json:"primary,omitempty"`
	} `json:"buildTook"`
	BuildStatus string `json:"buildStatus"`

	Locations          []ItemLocation `json:"locations"`
	LocationPrimary    int            `json:"primary"`
	MergeKeepLocations []ItemLocation `json:"mergeKeepLocations"`
	MergeDropLocations []ItemLocation `json:"mergeDropLocations"`
	ProjCompGone       []projCompLink `json:"projCompGone"`
	AltCID             int64          `json:"alt"`

	CountBefore     int              `json:"countBefore"`
	CountedAt       *int64           `json:"countedAt"`
	PhotoBefore     *photoBlob       `json:"photoBefore"`
	PhotoAfter      *photoBlob       `json:"photoAfter"`
	BulkBefore      []Item           `json:"bulkBefore"`
	BulkAfter       []Item           `json:"bulkAfter"`
	ImportItems     []Item           `json:"importItems"`
	ImportLocations []ItemLocation   `json:"importLocations"`
	MergeKeepBefore *Item            `json:"mergeKeepBefore"`
	MergeBom        []map[string]any `json:"mergeBom"` // legacy pre-0.1.1 payloads
	MergeKeepBom    []mergeBomLine   `json:"mergeKeepBom"`
	MergeDropBom    []mergeBomLine   `json:"mergeDropBom"`

	PID             int64         `json:"pid"`
	ProjBefore      *Project      `json:"projBefore"`
	ProjAfter       *Project      `json:"projAfter"`
	ProjGone        *Project      `json:"projGone"`
	BomGone         []bomSnapshot `json:"bomGone"`
	BomBefore       int           `json:"bomBefore"`
	BomExisted      bool          `json:"bomExisted"`
	BomRemoved      bool          `json:"bomRemoved"`
	BomAfterQty     int           `json:"bomAfterQty"`
	BomAfterExisted bool          `json:"bomAfterExisted"`

	TokenID        int64        `json:"tokenID"`
	TokenAfter     *apiTokenRow `json:"tokenAfter"`
	TokenRevokedAt int64        `json:"tokenRevokedAt"`

	FieldKey          string `json:"fieldKey"`
	FieldLabel        string `json:"fieldLabel"`
	FieldBefore       string `json:"fieldBefore"`
	FieldExisted      bool   `json:"fieldExisted"`
	FieldAfter        string `json:"fieldAfter"`
	FieldAfterExisted bool   `json:"fieldAfterExisted"`
	FieldCreatedAt    int64  `json:"fieldCreatedAt"`
	Tag               string `json:"tag"`
}

// Undo reverses the most recent reversible mutation and marks it undone. Repeat to
// walk further back. Every op that writes must have a case here — a missing one is a
// silent data-loss bug, which is why the default arm is a hard error.
func (s *SQLite) Undo(ctx context.Context) (LogEntry, error) {
	var e LogEntry
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var payload string
		err := tx.QueryRowContext(ctx,
			`SELECT id, ts, op, text, cid, undo FROM log
			  WHERE undo IS NOT NULL AND undone = 0
			  ORDER BY id DESC LIMIT 1`).
			Scan(&e.ID, &e.TS, &e.Op, &e.Text, &e.CID, &payload)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}

		var p logPayload
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return fmt.Errorf("undo payload for log %d is unreadable: %w", e.ID, err)
		}
		redo, err := s.captureRedo(ctx, tx, e.Op, &p)
		if err != nil {
			return fmt.Errorf("capture redo for log %d (%s): %w", e.ID, e.Op, err)
		}

		switch e.Op {
		case "field.def":
			if p.FieldExisted {
				_, err = tx.ExecContext(ctx, `UPDATE custom_fields SET label=? WHERE key=?`, p.FieldBefore, p.FieldKey)
			} else {
				_, err = tx.ExecContext(ctx, `DELETE FROM custom_fields WHERE key=?`, p.FieldKey)
			}
			if err == nil {
				err = s.reindexFieldTx(ctx, tx, p.FieldKey)
			}
		case "field.set":
			if p.FieldExisted {
				_, err = tx.ExecContext(ctx,
					`INSERT INTO item_fields(cid,key,value) VALUES(?,?,?)
					 ON CONFLICT(cid,key) DO UPDATE SET value=excluded.value`,
					p.CID, p.FieldKey, p.FieldBefore)
			} else {
				_, err = tx.ExecContext(ctx, `DELETE FROM item_fields WHERE cid=? AND key=?`, p.CID, p.FieldKey)
			}
			if err == nil {
				err = s.reindexItemTx(ctx, tx, p.CID)
			}
		case "tag.add":
			_, err = tx.ExecContext(ctx, `DELETE FROM item_tags WHERE cid=? AND tag=?`, p.CID, p.Tag)
			if err == nil {
				err = s.reindexItemTx(ctx, tx, p.CID)
			}
		case "tag.del":
			_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO item_tags(cid,tag) VALUES(?,?)`, p.CID, p.Tag)
			if err == nil {
				err = s.reindexItemTx(ctx, tx, p.CID)
			}
		case "token.add":
			_, err = tx.ExecContext(ctx, `DELETE FROM api_tokens WHERE id=?`, p.TokenID)
		case "token.revoke":
			_, err = tx.ExecContext(ctx, `UPDATE api_tokens SET revoked_at=NULL WHERE id=?`, p.TokenID)
		case "alt.add":
			_, err = tx.ExecContext(ctx, `DELETE FROM item_alternates WHERE cid=? AND alt_cid=?`, p.CID, p.AltCID)
		case "alt.del":
			_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO item_alternates(cid,alt_cid) VALUES(?,?)`, p.CID, p.AltCID)
		case "stock.move":
			if p.Locations == nil {
				return fmt.Errorf("undo payload for log %d has no locations", e.ID)
			}
			err = setItemLocations(ctx, tx, p.CID, p.LocationPrimary, p.Locations, true)
		case "proj.comp.set":
			if p.CompExisted {
				_, err = tx.ExecContext(ctx,
					`INSERT INTO project_components(parent_pid,child_pid,qty) VALUES(?,?,?)
					 ON CONFLICT(parent_pid,child_pid) DO UPDATE SET qty=excluded.qty`,
					p.CompParent, p.CompChild, p.CompBefore)
			} else {
				_, err = tx.ExecContext(ctx,
					`DELETE FROM project_components WHERE parent_pid=? AND child_pid=?`,
					p.CompParent, p.CompChild)
			}
		case "proj.comp.del":
			_, err = tx.ExecContext(ctx,
				`INSERT INTO project_components(parent_pid,child_pid,qty) VALUES(?,?,?)
				 ON CONFLICT(parent_pid,child_pid) DO UPDATE SET qty=excluded.qty`,
				p.CompParent, p.CompChild, p.CompBefore)
		case "attach.add":
			_, err = tx.ExecContext(ctx, `DELETE FROM attachments WHERE id=?`, p.AttachmentID)
		case "attach.del":
			if p.AttachmentBefore == nil {
				return fmt.Errorf("undo payload for log %d has no attachment", e.ID)
			}
			b := *p.AttachmentBefore
			_, err = tx.ExecContext(ctx,
				`INSERT INTO attachments(id,cid,pid,name,mime,bytes,data,added_at) VALUES(?,?,?,?,?,?,?,?)`,
				b.ID, b.CID, b.PID, b.Name, b.Mime, b.Bytes, b.Data, b.AddedAt)
		case "remind.add":
			_, err = tx.ExecContext(ctx, `DELETE FROM reminders WHERE id=?`, p.ReminderID)
		case "remind.done":
			_, err = tx.ExecContext(ctx, `UPDATE reminders SET done_at=NULL WHERE id=?`, p.ReminderID)
		case "add":
			_, err = tx.ExecContext(ctx, `DELETE FROM items WHERE cid=?`, p.CID)
		case "del":
			if p.Item == nil {
				return fmt.Errorf("undo payload for log %d has no item", e.ID)
			}
			it := *p.Item
			classDept, classSec := classValues(it)
			// re-inserts with the ORIGINAL cid: the drawer label still points here
			_, err = tx.ExecContext(ctx,
				`INSERT INTO items(cid,name,norm,bin,class_dept,class_sec,qty,min,cost_cents,value,pkg,part,supplier,source,link,notes,created_at,updated_at,counted_at)
				 VALUES(?, ?, '', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				it.CID, it.Name, it.Bin, classDept, classSec, it.Qty, it.Min, it.CostCents, it.Value, it.Pkg, it.Part,
				it.Supplier, it.Source, it.Link, it.Notes, it.CreatedAt, time.Now().UnixMilli(), it.CountedAt)
			if err == nil {
				var hay string
				if hay, err = s.haystack(ctx, tx, it); err == nil {
					_, err = tx.ExecContext(ctx, `UPDATE items SET norm=? WHERE cid=?`, hay, it.CID)
				}
			}
			if err == nil {
				locs := p.Locations
				if locs == nil {
					locs = []ItemLocation{{Bin: it.Bin, Qty: it.Qty}}
				}
				err = setItemLocations(ctx, tx, it.CID, it.Bin, locs, true)
			}
		case "build":
			// put every part back to the exact pre-build distribution
			for _, b := range p.BuildTook {
				if err != nil {
					break
				}
				if b.Locations != nil {
					err = setItemLocations(ctx, tx, b.CID, b.Primary, b.Locations, true)
					continue
				}
				var bin int
				if err = tx.QueryRowContext(ctx, `SELECT bin FROM items WHERE cid=?`, b.CID).Scan(&bin); err != nil {
					break
				}
				locs, lerr := loadLocations(ctx, tx, b.CID)
				if lerr != nil {
					err = lerr
					break
				}
				err = setItemLocations(ctx, tx, b.CID, bin, addToLocations(locs, bin, b.Qty), true)
			}
			if err == nil && p.BuildStatus != "" {
				_, err = tx.ExecContext(ctx,
					`UPDATE projects SET status=? WHERE pid=?`, p.BuildStatus, p.PID)
			}
		case "count":
			// put the distribution back to what the system believed before the count
			if p.Locations != nil {
				err = setItemLocations(ctx, tx, p.CID, p.LocationPrimary, p.Locations, true)
			} else {
				var bin int
				if err = tx.QueryRowContext(ctx, `SELECT bin FROM items WHERE cid=?`, p.CID).Scan(&bin); err == nil {
					err = setSingleLocation(ctx, tx, p.CID, bin, p.CountBefore)
				}
			}
		case "photo.set":
			if p.PhotoBefore == nil {
				// no prior image: undo removes the one just attached
				_, err = tx.ExecContext(ctx, `DELETE FROM photos WHERE cid=?`, p.CID)
			} else {
				_, err = tx.ExecContext(ctx,
					`INSERT INTO photos(cid,mime,data,added_at) VALUES(?,?,?,?)
					 ON CONFLICT(cid) DO UPDATE SET mime=excluded.mime, data=excluded.data, added_at=excluded.added_at`,
					p.CID, p.PhotoBefore.Mime, p.PhotoBefore.Data, time.Now().UnixMilli())
			}
		case "photo.del":
			if p.PhotoBefore == nil {
				return fmt.Errorf("undo payload for log %d has no photo", e.ID)
			}
			_, err = tx.ExecContext(ctx,
				`INSERT INTO photos(cid,mime,data,added_at) VALUES(?,?,?,?)
				 ON CONFLICT(cid) DO UPDATE SET mime=excluded.mime, data=excluded.data, added_at=excluded.added_at`,
				p.CID, p.PhotoBefore.Mime, p.PhotoBefore.Data, time.Now().UnixMilli())
		case "bulk":
			// every row the batch touched goes back to its own before-state
			for _, b := range p.BulkBefore {
				if err != nil {
					break
				}
				classDept, classSec := classValues(b)
				_, err = tx.ExecContext(ctx,
					`UPDATE items SET name=?,bin=?,class_dept=?,class_sec=?,qty=?,min=?,cost_cents=?,value=?,pkg=?,part=?,
					        supplier=?,source=?,link=?,notes=?,updated_at=? WHERE cid=?`,
					b.Name, b.Bin, classDept, classSec, b.Qty, b.Min, b.CostCents, b.Value, b.Pkg, b.Part,
					b.Supplier, b.Source, b.Link, b.Notes, time.Now().UnixMilli(), b.CID)
				if err == nil {
					var hay string
					if hay, err = s.haystack(ctx, tx, b); err == nil {
						_, err = tx.ExecContext(ctx, `UPDATE items SET norm=? WHERE cid=?`, hay, b.CID)
					}
				}
				if err == nil {
					err = setSingleLocation(ctx, tx, b.CID, b.Bin, b.Qty)
				}
			}
		case "merge":
			// restore the survivor's own fields, bring the duplicate back with its
			// original cid, and hand its BOM lines back
			if p.MergeKeepBefore == nil || p.Item == nil {
				return fmt.Errorf("undo payload for log %d is incomplete", e.ID)
			}
			k := *p.MergeKeepBefore
			d := *p.Item
			kDept, kSec := classValues(k)
			_, err = tx.ExecContext(ctx,
				`UPDATE items SET bin=?,class_dept=?,class_sec=?,qty=?,min=?,cost_cents=?,value=?,pkg=?,part=?,supplier=?,source=?,link=?,notes=?,updated_at=?
				 WHERE cid=?`,
				k.Bin, kDept, kSec, k.Qty, k.Min, k.CostCents, k.Value, k.Pkg, k.Part, k.Supplier, k.Source, k.Link, k.Notes,
				time.Now().UnixMilli(), k.CID)
			if err == nil {
				keepLocs := p.MergeKeepLocations
				if keepLocs == nil {
					keepLocs = []ItemLocation{{Bin: k.Bin, Qty: k.Qty}}
				}
				err = setItemLocations(ctx, tx, k.CID, k.Bin, keepLocs, true)
			}
			if err == nil {
				dDept, dSec := classValues(d)
				_, err = tx.ExecContext(ctx,
					`INSERT INTO items(cid,name,norm,bin,class_dept,class_sec,qty,min,cost_cents,value,pkg,part,supplier,source,link,notes,created_at,updated_at,counted_at)
					 VALUES(?, ?, '', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					d.CID, d.Name, d.Bin, dDept, dSec, d.Qty, d.Min, d.CostCents, d.Value, d.Pkg, d.Part,
					d.Supplier, d.Source, d.Link, d.Notes, d.CreatedAt, time.Now().UnixMilli(), d.CountedAt)
			}
			if err == nil {
				var hay string
				if hay, err = s.haystack(ctx, tx, d); err == nil {
					_, err = tx.ExecContext(ctx, `UPDATE items SET norm=? WHERE cid=?`, hay, d.CID)
				}
			}
			if err == nil {
				dropLocs := p.MergeDropLocations
				if dropLocs == nil {
					dropLocs = []ItemLocation{{Bin: d.Bin, Qty: d.Qty}}
				}
				err = setItemLocations(ctx, tx, d.CID, d.Bin, dropLocs, true)
			}
			if err == nil && (p.MergeKeepBom != nil || p.MergeDropBom != nil) {
				// Exact restore of both sides' BOM rows as they were before the merge.
				if _, err = tx.ExecContext(ctx, `DELETE FROM bom WHERE cid IN (?,?)`, k.CID, d.CID); err == nil {
					for _, l := range p.MergeKeepBom {
						if _, err = tx.ExecContext(ctx,
							`INSERT INTO bom(pid,cid,qty) VALUES(?,?,?)`, l.PID, k.CID, l.Qty); err != nil {
							break
						}
					}
				}
				if err == nil {
					for _, l := range p.MergeDropBom {
						if _, err = tx.ExecContext(ctx,
							`INSERT INTO bom(pid,cid,qty) VALUES(?,?,?)`, l.PID, d.CID, l.Qty); err != nil {
							break
						}
					}
				}
			} else if err == nil {
				// Legacy path for undo payloads written before exact BOM snapshots.
				for _, bl := range p.MergeBom {
					if err != nil {
						break
					}
					pid, okp := toInt64(bl["pid"])
					qty, okq := toInt64(bl["qty"])
					if !okp || !okq {
						continue
					}
					if _, err = tx.ExecContext(ctx,
						`INSERT INTO bom(pid,cid,qty) VALUES(?,?,?)
						 ON CONFLICT(pid,cid) DO UPDATE SET qty=excluded.qty`, pid, d.CID, qty); err == nil {
						_, err = tx.ExecContext(ctx, `DELETE FROM bom WHERE pid=? AND cid=?`, pid, k.CID)
					}
				}
			}
		case "proj.add":
			_, err = tx.ExecContext(ctx, `DELETE FROM projects WHERE pid=?`, p.PID)
		case "proj.edit":
			if p.ProjBefore == nil {
				return fmt.Errorf("undo payload for log %d has no project before-state", e.ID)
			}
			b := *p.ProjBefore
			_, err = tx.ExecContext(ctx,
				`UPDATE projects SET name=?, notes=?, status=? WHERE pid=?`,
				b.Name, b.Notes, b.Status, b.PID)
		case "proj.del":
			if p.ProjGone == nil {
				return fmt.Errorf("undo payload for log %d has no project", e.ID)
			}
			g := *p.ProjGone
			// restored with its ORIGINAL pid so its BOM lines still point at it
			_, err = tx.ExecContext(ctx,
				`INSERT INTO projects(pid,name,notes,status,created_at) VALUES(?,?,?,?,?)`,
				g.PID, g.Name, g.Notes, g.Status, g.CreatedAt)
			for _, l := range p.BomGone {
				if err != nil {
					break
				}
				_, err = tx.ExecContext(ctx,
					`INSERT INTO bom(pid,cid,qty) VALUES(?,?,?)`, g.PID, l.CID, l.Qty)
			}
			for _, l := range p.ProjCompGone {
				if err != nil {
					break
				}
				_, err = tx.ExecContext(ctx,
					`INSERT OR IGNORE INTO project_components(parent_pid,child_pid,qty) VALUES(?,?,?)`,
					l.Parent, l.Child, l.Qty)
			}
		case "bom.set":
			if p.BomExisted {
				_, err = tx.ExecContext(ctx,
					`UPDATE bom SET qty=? WHERE pid=? AND cid=?`, p.BomBefore, p.PID, p.CID)
			} else {
				_, err = tx.ExecContext(ctx, `DELETE FROM bom WHERE pid=? AND cid=?`, p.PID, p.CID)
			}
		case "bom.del":
			_, err = tx.ExecContext(ctx,
				`INSERT INTO bom(pid,cid,qty) VALUES(?,?,?)
				 ON CONFLICT(pid,cid) DO UPDATE SET qty=excluded.qty`, p.PID, p.CID, p.BomBefore)
		case "import":
			// a whole import backs out as one step, by the CID block it was given
			_, err = tx.ExecContext(ctx, `DELETE FROM items WHERE cid BETWEEN ? AND ?`, p.From, p.To)
		case "import.legacy":
			/* A legacy import is only ever allowed into an inventory that had none of
			   these CIDs, so removing that CID block removes exactly what it added.
			   Projects and BOM go with it: BOM rows cascade from the items, and the
			   projects the import created are the ones with no BOM rows left AND no
			   existence before it — tracked by created_at, which the import stamps. */
			if _, err = tx.ExecContext(ctx,
				`DELETE FROM projects WHERE pid IN (
				   SELECT DISTINCT pid FROM bom WHERE cid BETWEEN ? AND ?)`, p.From, p.To); err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, `DELETE FROM items WHERE cid BETWEEN ? AND ?`, p.From, p.To)
		case "take", "stock":
			if p.Locations != nil {
				err = setItemLocations(ctx, tx, p.CID, p.LocationPrimary, p.Locations, true)
			} else {
				var bin, qty int
				if err = tx.QueryRowContext(ctx, `SELECT bin, qty FROM items WHERE cid=?`, p.CID).Scan(&bin, &qty); err == nil {
					newQty := qty - p.Delta
					if newQty < 0 {
						newQty = 0
					}
					locs, lerr := loadLocations(ctx, tx, p.CID)
					if lerr != nil {
						err = lerr
					} else {
						err = setItemLocations(ctx, tx, p.CID, bin, resizeLocations(locs, bin, newQty), true)
					}
				}
			}
		case "edit":
			if p.Before == nil {
				return fmt.Errorf("undo payload for log %d has no before-state", e.ID)
			}
			b := *p.Before
			bDept, bSec := classValues(b)
			_, err = tx.ExecContext(ctx,
				`UPDATE items SET name=?,bin=?,class_dept=?,class_sec=?,qty=?,min=?,cost_cents=?,value=?,pkg=?,part=?,
				        supplier=?,source=?,link=?,notes=?,updated_at=? WHERE cid=?`,
				b.Name, b.Bin, bDept, bSec, b.Qty, b.Min, b.CostCents, b.Value, b.Pkg, b.Part,
				b.Supplier, b.Source, b.Link, b.Notes, time.Now().UnixMilli(), b.CID)
			if err == nil {
				var hay string
				if hay, err = s.haystack(ctx, tx, b); err == nil {
					_, err = tx.ExecContext(ctx, `UPDATE items SET norm=? WHERE cid=?`, hay, b.CID)
				}
			}
			if err == nil {
				locs := p.Locations
				if locs == nil {
					locs = []ItemLocation{{Bin: b.Bin, Qty: b.Qty}}
				}
				err = setItemLocations(ctx, tx, b.CID, b.Bin, locs, true)
			}
		default:
			return fmt.Errorf("no undo handler for op %q (log %d)", e.Op, e.ID)
		}
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE log SET undone=1, redo=? WHERE id=?`, string(redo), e.ID); err != nil {
			return err
		}
		e.Undone = true
		return nil
	})
	return e, err
}

// toInt64 reads a number back out of a decoded JSON payload, where every number
// arrives as a float64.
func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case int64:
		return n, true
	}
	return 0, false
}

// ── misc ────────────────────────────────────────────────────────────────────

// Stats is the home summary, computed entirely by aggregate queries.
func (s *SQLite) Stats(ctx context.Context) (Stats, error) {
	var st Stats
	// Item/piece totals come from items, physical bin count from item_locations,
	// and low stock from the partial index. One read snapshot keeps the totals
	// coherent while phones are writing.
	err := s.view(ctx, func(q queryer) error {
		// Items/Pieces come from the item table so a split across bins counts as
		// one item; Bins counts every physical placement row.
		if err := q.QueryRowContext(ctx,
			`SELECT COUNT(*), COALESCE(SUM(qty),0) FROM items`).
			Scan(&st.Items, &st.Pieces); err != nil {
			return err
		}
		if err := q.QueryRowContext(ctx,
			`SELECT COUNT(DISTINCT bin) FROM item_locations`).Scan(&st.Bins); err != nil {
			return err
		}
		if err := q.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM items WHERE qty <= min`).Scan(&st.Low); err != nil {
			return err
		}
		if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects`).Scan(&st.Projects); err != nil {
			return err
		}
		return q.QueryRowContext(ctx, `SELECT COUNT(*) FROM log`).Scan(&st.LogSize)
	})
	if err != nil {
		return st, err
	}
	// In WAL mode recent writes live in the -wal sidecar until a checkpoint, so the
	// main file alone under-reports how much disk the shop's data actually occupies.
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if fi, err := os.Stat(s.path + suffix); err == nil {
			st.DBBytes += fi.Size()
		}
	}
	return st, nil
}

// Meta reads a shop-level setting. A missing key is an empty string, not an error.
func (s *SQLite) Meta(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key=?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// Revision returns the live-sync revision bumped by log triggers and SetMeta.
// sync_state has one row, so polling this is an O(1) primary-key lookup.
func (s *SQLite) Revision(ctx context.Context) (int64, error) {
	var rev int64
	err := s.db.QueryRowContext(ctx, `SELECT revision FROM sync_state WHERE id=1`).Scan(&rev)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return rev, err
}

// SetMeta writes a shop-level setting and bumps the live-sync revision so
// connected terminals refresh settings/theme changes too.
func (s *SQLite) SetMeta(ctx context.Context, key, value string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO meta(key,value) VALUES(?,?)
			 ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE sync_state SET revision = revision + 1 WHERE id = 1`)
		return err
	})
}

// compile-time proof that SQLite satisfies the contract the SaaS build also targets
var _ Store = (*SQLite)(nil)
