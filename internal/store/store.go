// Package store is the only place in INVC that touches a database.
//
// Everything above it (HTTP API, UI) speaks to the Store interface, never to SQL.
// That seam is deliberate and load-bearing: the shop product runs on SQLite, and the
// SaaS build swaps in a Postgres implementation of this same interface without a
// single caller changing. Do not leak *sql.DB, driver types, or SQL strings past here.
package store

import (
	"context"
	"strings"
)

// Item is one physical thing in the shop. CID is permanent and never reused.
//
// Bin is the physical location; Dept/Sec (JSON dept/sec) are the classification
// used by the department home/table. They default to the bin digits when omitted
// (so old callers keep working), but can be set explicitly so one physical bin
// or shelf can hold items classified into different departments.
type Item struct {
	CID       int64  `json:"cid"`
	Name      string `json:"name"`
	Bin       int    `json:"bin"`
	ClassDept *int   `json:"dept,omitempty"`
	ClassSec  *int   `json:"sec,omitempty"`
	Qty       int    `json:"qty"`
	Min       int    `json:"min"`
	CostCents int64  `json:"cost_cents"`
	Value     string `json:"value"`
	Pkg       string `json:"pkg"`
	Part      string `json:"part"`
	Supplier  string `json:"supplier"`
	Source    string `json:"source"`
	Link      string `json:"link"`
	Notes     string `json:"notes"`
	CreatedAt int64  `json:"created"`
	UpdatedAt int64  `json:"updated"`
	CountedAt *int64 `json:"counted,omitempty"`
}

// Dept returns the item's classified department digit (0-9), falling back to
// the bin's first digit when no explicit classification is attached.
func (i Item) Dept() int {
	if i.ClassDept != nil {
		return *i.ClassDept
	}
	return i.Bin / 1000
}

// Section returns the item's classified section digit (0-9), falling back to
// the bin's second digit when no explicit classification is attached.
func (i Item) Section() int {
	if i.ClassSec != nil {
		return *i.ClassSec
	}
	return (i.Bin / 100) % 10
}

// SetClassification sets an explicit department/section classification that is
// independent of the physical bin.
func (i *Item) SetClassification(dept, sec int) {
	i.ClassDept = &dept
	i.ClassSec = &sec
}

// Low reports whether the item is at or below its reorder minimum.
func (i Item) Low() bool { return i.Qty <= i.Min }

// ItemQuery is every way the UI is allowed to slice the item table. It always
// paginates: no call path in the product may load the whole inventory into memory.
type ItemQuery struct {
	Search string // space-separated tokens, AND-matched against the normalized haystack
	Bin    *int   // exact physical bin
	Dept   *int   // classified department 0-9
	Sec    *int   // classified section 0-9, only meaningful with Dept
	LowSet bool   // true = only items at/below min
	Sort   string // "name" (default), "bin", "qty", "updated"
	Desc   bool
	Limit  int // 0 -> DefaultLimit
	Offset int
	// Cursor is an opaque continuation token from a previous Page.NextCursor. It
	// keeps shelf-order listing stable and avoids deep OFFSET scans while phones
	// are writing; supported for the default shelf order (Sort empty/"bin", not
	// Desc, not Approx).
	Cursor string
	// SkipCount omits the exact total on continuation pages (Total stays 0), so a
	// long list/export pays the count query once rather than on every cursor page.
	SkipCount bool
	// Approx marks a live-search keystroke, where the user is looking at the top few
	// hits and does not need an exact total. It lets the store stop after CountCap
	// matches instead of counting and sorting every one. Measured on 100k items:
	// 88ms -> 2ms per keystroke. Explicit actions
	// (printing a full result list, a report) leave it false and get exact answers.
	Approx bool
}

// CountCap is how many matches an approximate search counts before giving up and
// reporting "at least this many".
const CountCap = 200

// DefaultLimit caps an unbounded list request. The terminal UI shows far fewer.
const DefaultLimit = 200

// MaxLimit is the hard ceiling on one page, regardless of what a client asks for.
const MaxLimit = 1000

// Page is a slice of results plus the total that matched, so the UI can say
// "showing 200 of 41,882" without ever holding 41,882 rows.
type Page[T any] struct {
	Rows  []T `json:"rows"`
	Total int `json:"total"`
	// Capped is true when Total is a floor rather than an exact figure, because the
	// query was approximate and hit CountCap. The UI shows "200+" in that case.
	Capped bool `json:"capped,omitempty"`
	// NextCursor continues a shelf-order list when more rows exist. Empty means this
	// is the last page (or the query used a sort/cursor combination that does not
	// support keyset paging).
	NextCursor string `json:"nextCursor,omitempty"`
}

// ItemLocation is one bin holding part of an item's stock. All rows for an
// item sum to Item.Qty; Item.Bin mirrors the primary row.
type ItemLocation struct {
	CID int64 `json:"cid"`
	Bin int   `json:"bin"`
	Qty int   `json:"qty"`
}

// Dept is one of the ten top-level classification departments (default from the
// first bin digit unless explicitly classified).
type Dept struct {
	N     int    `json:"n"`
	Label string `json:"label"`
	Items int    `json:"items"` // live count, computed
	Qty   int    `json:"qty"`
}

// Section is a shelf inside a department (the second bin digit).
type Section struct {
	Code  string `json:"code"` // "11"
	Dept  int    `json:"dept"`
	Digit int    `json:"digit"`
	Label string `json:"label"`
	Items int    `json:"items"`
}

// Project groups items into a build. BOM lines live in Bom.
type Project struct {
	PID       int64  `json:"pid"`
	Name      string `json:"name"`
	Notes     string `json:"notes"`
	Status    string `json:"status"` // planning | building | done
	CreatedAt int64  `json:"created"`
	Active    bool   `json:"active"`
	Parts     int    `json:"parts"` // computed line count
}

// ProjectComponent links a subassembly project into a parent project. qty is
// multiplied into every leaf BOM line of child_pid during reports/builds.
type ProjectComponent struct {
	ParentPID int64  `json:"parent_pid"`
	ChildPID  int64  `json:"child_pid"`
	ChildName string `json:"child_name"`
	Qty       int    `json:"qty"`
}

// BomLine is one part requirement inside a project.
type BomLine struct {
	PID  int64  `json:"pid"`
	CID  int64  `json:"cid"`
	Name string `json:"name"` // joined for display
	Bin  int    `json:"bin"`  // joined, so a pick list can walk the shelves in order
	Need int    `json:"need"`
	Have int    `json:"have"` // joined current stock
	// Min is joined too, so a BOM list can flag a part when the SHOP is low on it —
	// which is a different question from whether this build is short.
	Min int `json:"min"`
}

// CountEntry is one line of the cycle-count history: what the shelf was expected to
// hold and what was actually on it. The discrepancy is the point of the exercise, so
// entries are kept even when they match.
type CountEntry struct {
	ID       int64  `json:"id"`
	TS       int64  `json:"ts"`
	CID      int64  `json:"cid"`
	Name     string `json:"name"` // joined for display
	Expected int    `json:"expected"`
	Actual   int    `json:"actual"`
	Scope    string `json:"scope"`
}

// LogEntry is one mutation. Entries carrying an Undo payload are reversible;
// the log is both the audit trail and the undo stack.
type LogEntry struct {
	ID       int64  `json:"id"`
	TS       int64  `json:"ts"`
	Op       string `json:"op"`
	Text     string `json:"text"`
	CID      *int64 `json:"cid,omitempty"`
	Operator string `json:"operator,omitempty"`
	Undoable bool   `json:"undoable"`
	Undone   bool   `json:"undone"`
}

// Reminder is a dated note (optionally tied to an item) that the phone PWA can
// show and the station push scheduler notifies when due.
type Reminder struct {
	ID         int64  `json:"id"`
	CID        *int64 `json:"cid,omitempty"`
	Text       string `json:"text"`
	DueAt      int64  `json:"due_at"`
	DoneAt     *int64 `json:"done_at,omitempty"`
	NotifiedAt *int64 `json:"notified_at,omitempty"`
	CreatedAt  int64  `json:"created_at"`
	Operator   string `json:"operator,omitempty"`
}

// Attachment is one datasheet/drawing/file attached to an item. List results
// omit Data so browsing never loads attachment blobs.
type Attachment struct {
	ID      int64  `json:"id"`
	CID     int64  `json:"cid"`
	PID     int64  `json:"pid,omitempty"`
	Name    string `json:"name"`
	Mime    string `json:"mime"`
	Bytes   int    `json:"bytes"`
	AddedAt int64  `json:"added_at"`
}

// PushSubscription is an opaque browser/phone Web Push endpoint (VAPID keys are
// handled by the server; the subscription itself is stored per device).
type PushSubscription struct {
	Endpoint  string `json:"endpoint"`
	P256DH    string `json:"p256dh"`
	Auth      string `json:"auth"`
	CreatedAt int64  `json:"created_at,omitempty"`
}

// CustomField is a workshop-defined item attribute key + display label.
type CustomField struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	CreatedAt int64  `json:"created_at"`
}

// ItemField is one custom field value on an item, with its definition label.
type ItemField struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value string `json:"value"`
}

// APIToken is a named, scoped API credential. The token secret and its hash
// are never included in listings; the secret is shown once at creation.
type APIToken struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Role      string `json:"role"` // readonly | editor | admin
	CreatedAt int64  `json:"created_at"`
	RevokedAt *int64 `json:"revoked_at,omitempty"`
}

// Stats is the home-screen summary. It is computed by the database with aggregate
// queries, never by walking rows in Go.
type Stats struct {
	Items    int   `json:"items"`
	Pieces   int   `json:"pieces"`
	Bins     int   `json:"bins"`
	Low      int   `json:"low"`
	Projects int   `json:"projects"`
	LogSize  int   `json:"log"`
	DBBytes  int64 `json:"dbBytes"`
}

// Store is the whole data contract. A SaaS Postgres backend implements this and
// nothing else changes.
type Store interface {
	// items
	Items(ctx context.Context, q ItemQuery) (Page[Item], error)
	Item(ctx context.Context, cid int64) (Item, error)
	AddItem(ctx context.Context, it Item) (Item, error)
	// BulkAdd inserts many items in one transaction and one log entry. A spreadsheet
	// import of 10k rows must not be 10k transactions, and it must undo as one step.
	BulkAdd(ctx context.Context, items []Item, source string) (int, error)
	// ImportLegacyItems inserts legacy rows with their ORIGINAL C-IDs into an empty
	// inventory (drawer labels already point at those IDs). One log/undo entry.
	ImportLegacyItems(ctx context.Context, items []Item, source string) (int, error)
	UpdateItem(ctx context.Context, cid int64, patch map[string]any) (Item, error)
	DeleteItem(ctx context.Context, cid int64) error
	AdjustQty(ctx context.Context, cid int64, delta int) (Item, error)
	Locations(ctx context.Context, cid int64) ([]ItemLocation, error)
	MoveStock(ctx context.Context, cid int64, fromBin, toBin, qty int) (Item, error)
	SplitStock(ctx context.Context, cid int64, toBin, qty int) (Item, error)
	NextFreeBin(ctx context.Context, dept, sec int) (int, error)

	// layout
	Depts(ctx context.Context) ([]Dept, error)
	Sections(ctx context.Context, dept int) ([]Section, error)
	SetDept(ctx context.Context, n int, label string) error
	SetSection(ctx context.Context, code, label string) error

	// projects
	Projects(ctx context.Context) ([]Project, error)
	Project(ctx context.Context, pid int64) (Project, error)
	AddProject(ctx context.Context, name string) (Project, error)
	UpdateProject(ctx context.Context, pid int64, patch map[string]any) (Project, error)
	DeleteProject(ctx context.Context, pid int64) error
	SetActiveProject(ctx context.Context, pid int64) error

	// alternates / substitute parts
	Alternates(ctx context.Context, cid int64) ([]Item, error)
	AddAlternate(ctx context.Context, cid, alt int64) error
	RemoveAlternate(ctx context.Context, cid, alt int64) error

	// bill of materials
	Bom(ctx context.Context, pid int64) ([]BomLine, error)
	SetBomLine(ctx context.Context, pid, cid int64, need int) error
	RemoveBomLine(ctx context.Context, pid, cid int64) error
	// subassemblies
	ProjectComponents(ctx context.Context, pid int64) ([]ProjectComponent, error)
	SetProjectComponent(ctx context.Context, parent, child int64, qty int) error
	RemoveProjectComponent(ctx context.Context, parent, child int64) error

	// history
	Log(ctx context.Context, q LogQuery) (Page[LogEntry], error)
	Undo(ctx context.Context) (LogEntry, error)
	Redo(ctx context.Context) (LogEntry, error)

	// build
	BuildProject(ctx context.Context, pid int64, partial bool) (int, []BomLine, error)

	// cycle count
	RecordCount(ctx context.Context, cid int64, actual int, scope string) (Item, error)
	CountLog(ctx context.Context, limit int) ([]CountEntry, error)
	// CountLogFor returns one item's count history, newest first.
	CountLogFor(ctx context.Context, cid int64, limit int) ([]CountEntry, error)

	// maintenance
	MergeItems(ctx context.Context, keep, drop int64) error

	// photos (keyed by permanent CID; blobs stay out of the items row)
	SetPhoto(ctx context.Context, cid int64, mime string, data []byte) error
	Photo(ctx context.Context, cid int64) (mime string, data []byte, err error)
	DeletePhoto(ctx context.Context, cid int64) error
	PhotoIDs(ctx context.Context) ([]int64, error)

	// attachments (multiple datasheets/files per item; metadata listing excludes blobs)
	Attachments(ctx context.Context, cid int64) ([]Attachment, error)
	Attachment(ctx context.Context, id int64) (Attachment, []byte, error)
	AddAttachment(ctx context.Context, cid int64, name, mime string, data []byte) (Attachment, error)
	DeleteAttachment(ctx context.Context, id int64) error
	ProjectDocs(ctx context.Context, pid int64) ([]Attachment, error)
	AddProjectDoc(ctx context.Context, pid int64, name, mime string, data []byte) (Attachment, error)

	// reminders and phone push
	Reminders(ctx context.Context, includeDone bool) ([]Reminder, error)
	DueReminders(ctx context.Context, now int64) ([]Reminder, error)
	AddReminder(ctx context.Context, text string, dueAt int64, cid *int64) (Reminder, error)
	DoneReminder(ctx context.Context, id int64) error
	MarkReminderNotified(ctx context.Context, id int64) error
	PushSubscriptions(ctx context.Context) ([]PushSubscription, error)
	SavePushSubscription(ctx context.Context, sub PushSubscription) error
	DeletePushSubscription(ctx context.Context, endpoint string) error

	// custom fields + tags (M34)
	CustomFields(ctx context.Context) ([]CustomField, error)
	SetCustomField(ctx context.Context, key, label string) error
	ItemFields(ctx context.Context, cid int64) ([]ItemField, error)
	SetItemField(ctx context.Context, cid int64, key, value string) error
	Tags(ctx context.Context, cid int64) ([]string, error)
	AddTag(ctx context.Context, cid int64, tag string) error
	RemoveTag(ctx context.Context, cid int64, tag string) error

	// scoped API tokens (M33)
	APITokens(ctx context.Context) ([]APIToken, error)
	CreateAPIToken(ctx context.Context, name, role string) (APIToken, string, error)
	RevokeAPIToken(ctx context.Context, id int64) error
	AuthenticateToken(ctx context.Context, raw string) (APIToken, error)

	// Backup writes a consistent copy of the whole database to destPath, safe to take
	// while the shop is using it.
	Backup(ctx context.Context, destPath string) error
	// Path reports where the live database file is, so the app can tell the user.
	Path() string

	// misc
	Stats(ctx context.Context) (Stats, error)
	// Revision is a cheap monotonic counter bumped by logged inventory mutations
	// and SetMeta; clients poll it to refresh visible views in near real time.
	Revision(ctx context.Context) (int64, error)
	Meta(ctx context.Context, key string) (string, error)
	SetMeta(ctx context.Context, key, value string) error
	Close() error
}

// ── who did it ──────────────────────────────────────────────────────────────

/*
The operator travels in the context rather than as an argument to every mutation.

	Nineteen call sites write to the log, and threading a name through all of them — and
	through every Store method signature above — would be a large change that touches
	everything and means nothing to most of it. The context already reaches every one of
	them, because every one of them already takes a ctx.

	This is ATTRIBUTION, not authentication. Anyone can claim any name; the point is that
	a shop can answer "who took the last one", not that the answer stands up in court.
	Real identity needs accounts, which is Phase D.
*/
type operatorKey struct{}

// WithOperator returns a context carrying the name that mutations will be logged under.
func WithOperator(ctx context.Context, name string) context.Context {
	name = CleanOperator(name)
	if name == "" {
		return ctx
	}
	return context.WithValue(ctx, operatorKey{}, name)
}

// OperatorFrom reports who the current context is acting as, or "" when nobody said.
func OperatorFrom(ctx context.Context) string {
	if v, ok := ctx.Value(operatorKey{}).(string); ok {
		return v
	}
	return ""
}

// MaxOperator bounds the stored name. A log line is read on a narrow screen, and the
// value arrives in an HTTP header from whatever is on the shop's network.
const MaxOperator = 40

// CleanOperator makes a name safe to store and to print. Control characters are stripped
// rather than escaped: they have no legitimate use in a person's name and they are how a
// log line gets forged to look like a different one.
func CleanOperator(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
		if b.Len() >= MaxOperator {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

// LogQuery filters the activity log. Zero value = the whole log, newest first.
type LogQuery struct {
	// Operator narrows to one person; CID to one item's whole history.
	Operator string
	CID      *int64
	Limit    int
	Offset   int
}
