// Package cli implements the invc command language.
//
// Everything is a plain subcommand (git style) and the same dispatcher runs in
// one-shot mode, the interactive REPL, the full-screen station TUI, and the
// embedded station window (via POST /api/v1/command). Output is plain text
// intended to be readable in any terminal; there is no graph or dashboard app.
package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"

	"invc/internal/config"
	"invc/internal/store"
)

// App is one CLI session. One Store backs every command (local SQLite or remote).
type App struct {
	St      store.Store
	Cfg     config.Config
	Out     io.Writer
	In      io.Reader
	IsTTY   bool
	Version string
	Source  string
	DataDir string

	// execMu serializes command execution from the hosted app window (HTTP
	// /api/v1/command) because one App shares a Store and output/config state.
	execMu sync.Mutex
	// reqCtx carries the HTTP request context (including operator attribution)
	// while ExecuteCommand runs; nil for normal CLI/TUI calls.
	reqCtx context.Context
}

// New builds an App.
func New(st store.Store, cfg config.Config, out io.Writer, in io.Reader, isTTY bool, version, source, dataDir string) *App {
	return &App{St: st, Cfg: cfg, Out: out, In: in, IsTTY: isTTY, Version: version, Source: source, DataDir: dataDir}
}

func (a *App) printf(format string, args ...any) { fmt.Fprintf(a.Out, format, args...) }
func (a *App) println(args ...any)               { fmt.Fprintln(a.Out, args...) }

func (a *App) ctx() context.Context {
	base := a.reqCtx
	if base == nil {
		base = context.Background()
	}
	// A server operator header is already on the request context; otherwise apply
	// the station's `who` attribution setting.
	if store.OperatorFrom(base) != "" {
		return base
	}
	if a.Cfg.Operator != "" {
		return store.WithOperator(base, a.Cfg.Operator)
	}
	return base
}

// Exec runs one parsed command line. Errors are returned for the caller to print.
func (a *App) Exec(args []string) error {
	if len(args) == 0 {
		return nil
	}
	cmd := strings.ToLower(args[0])
	rest := args[1:]
	switch cmd {
	case "help", "?", "--help", "-h", "commands":
		a.help()
		return nil
	case "version", "--version", "-version", "-v":
		a.printf("invc %s\n", a.Version)
		a.printf("source: %s\n", a.Source)
		return nil
	case "license":
		a.println("AGPL-3.0 — free software, NO WARRANTY. See LICENSE.")
		return nil
	case "exit", "quit", ":q":
		return ErrExit
	case "add":
		return a.cmdAdd(rest)
	case "take":
		return a.cmdAdjust(rest, -1)
	case "stock", "add-stock":
		return a.cmdAdjust(rest, 1)
	case "find", "search":
		return a.cmdList(rest, false)
	case "list", "ls", "l":
		return a.cmdList(rest, true)
	case "low":
		return a.cmdLow(rest)
	case "bins":
		return a.cmdBins()
	case "map", "sections", "shelves":
		return a.cmdMap()
	case "info", "show":
		return a.cmdInfo(rest)
	case "look", "examine", "inspect", "x":
		return a.cmdLook(rest)
	case "check", "verify":
		return a.cmdCheck(rest)
	case "photo", "image":
		return a.cmdPhoto(rest)
	case "attach", "attachment", "attachments":
		return a.cmdAttach(rest)
	case "move":
		return a.cmdMove(rest)
	case "locations", "loc", "locs":
		return a.cmdLocations(rest)
	case "split":
		return a.cmdSplit(rest)
	case "alternate", "alternates", "alt":
		return a.cmdAlternate(rest)
	case "token", "tokens":
		return a.cmdToken(rest)
	case "field", "fields":
		return a.cmdField(rest)
	case "tag", "tags":
		return a.cmdTag(rest)
	case "snapshot", "snapshots":
		return a.cmdSnapshot(rest)
	case "rollback":
		return errors.New("rollback is offline-only: stop the station and run `invc -db <db> rollback <snapshot> --yes`")
	case "edit":
		return a.cmdEdit(rest)
	case "del", "rm", "delete":
		return a.cmdDelete(rest)
	case "undo", "u":
		return a.cmdUndo()
	case "redo":
		return a.cmdRedo()
	case "recent", "log":
		return a.cmdRecent(rest)
	case "who", "iam":
		return a.cmdWho(rest)
	case "project", "proj", "projects":
		return a.cmdProject(rest)
	case "build":
		return a.cmdBuild(rest)
	case "active":
		return a.cmdActive()
	case "count":
		return a.cmdCount(rest)
	case "countlog":
		return a.cmdCountLog(rest)
	case "set", "setup":
		return a.cmdSet(rest)
	case "remind", "reminder", "reminders":
		return a.cmdRemind(rest)
	case "report":
		return a.cmdReport(rest)
	case "tutorial", "tour":
		return a.cmdTutorial()
	case "import":
		return a.cmdImport(rest)
	case "export":
		return a.cmdExport(rest)
	case "template":
		return a.cmdTemplate()
	case "backup":
		return a.cmdBackup(rest)
	case "db", "database":
		a.println(a.St.Path())
		return nil
	case "stats":
		return a.cmdStats()
	case "health", "status":
		return a.cmdHealth()
	case "doctor", "fsck":
		return a.cmdDoctor()
	case "merge":
		return a.cmdMerge(rest)
	case "labels", "label":
		return a.cmdLabels(rest)
	case "scan":
		return a.cmdScan(rest)
	case "config":
		return a.cmdConfig(rest)
	case "settings":
		return a.cmdSettings(rest)
	case "update":
		return a.cmdUpdate(rest)
	case "push-update":
		return a.cmdPushUpdate(rest)
	case "serve", "daemon", "host":
		return a.cmdServe(rest)
	case "station", "app", "gui", "window":
		return a.cmdStation(rest)
	case "kiosk":
		return a.cmdStation(append([]string{"--kiosk"}, rest...))
	case "fullscreen":
		return a.cmdStation(append([]string{"--fullscreen"}, rest...))
	case "tui":
		return a.cmdStation(append([]string{"--tui"}, rest...))
	case "shell", "repl":
		return a.RunREPL()
	default:
		// Git-style convenience: an unknown verb is treated as a search, so typing
		// `invc 10k resistor` or `invc cap` just works and is never "an error".
		if strings.HasPrefix(cmd, "-") {
			return fmt.Errorf("unknown option %q (try: invc help)", args[0])
		}
		return a.cmdFindText(strings.Join(args, " "))
	}
}

var ErrExit = errors.New("exit")

// RunREPL reads command lines until EOF or exit.
func (a *App) RunREPL() error {
	sc := bufio.NewScanner(a.In)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for {
		if a.IsTTY {
			fmt.Fprint(a.Out, "invc> ")
		}
		if !sc.Scan() {
			return sc.Err()
		}
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		args, err := SplitArgs(line)
		if err != nil {
			a.printf("error: %v\n", err)
			continue
		}
		if len(args) == 0 {
			continue
		}
		err = a.Exec(args)
		if errors.Is(err, ErrExit) {
			return nil
		}
		if err != nil {
			a.printf("error: %v\n", err)
		}
	}
}

// SplitArgs tokenizes a command line with simple single/double quote support.
func SplitArgs(line string) ([]string, error) {
	var out []string
	var cur strings.Builder
	inToken := false
	var quote rune
	for _, r := range line {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
			inToken = true
		case r == '\'' || r == '"':
			quote = r
			inToken = true
		case r == ' ' || r == '\t' || r == '\r' || r == '\n':
			if inToken {
				out = append(out, cur.String())
				cur.Reset()
				inToken = false
			}
		default:
			cur.WriteRune(r)
			inToken = true
		}
	}
	if quote != 0 {
		return nil, errors.New("unterminated quote")
	}
	if inToken {
		out = append(out, cur.String())
	}
	return out, nil
}

// ── shared formatting and parsing ──────────────────────────────────────────

func cidStr(cid int64) string { return store.CIDStr(cid) }

func (a *App) printItem(it store.Item) {
	low := ""
	if it.Low() {
		low = "  LOW"
	}
	extra := ""
	if it.Value != "" {
		extra += "  " + it.Value
	}
	if it.Pkg != "" {
		extra += "  [" + it.Pkg + "]"
	}
	a.printf("%-8s %04d  qty %-5d min %-4d %s%s%s\n",
		cidStr(it.CID), it.Bin, it.Qty, it.Min, it.Name, extra, low)
}

func (a *App) printItems(items []store.Item) {
	if len(items) == 0 {
		a.println("no matches")
		return
	}
	for _, it := range items {
		a.printItem(it)
	}
}

func parseCID(ref string) (int64, bool) {
	s := strings.TrimSpace(ref)
	s = strings.TrimPrefix(s, "#")
	up := strings.ToUpper(s)
	if strings.HasPrefix(up, "C-") || strings.HasPrefix(up, "C") {
		digits := strings.TrimPrefix(strings.TrimPrefix(up, "C"), "-")
		if digits != "" {
			n, err := strconv.ParseInt(digits, 10, 64)
			if err == nil && n > 0 {
				return n, true
			}
		}
	}
	// Bare numbers are tried as an item id by resolveItem, not here.
	return 0, false
}

func (a *App) resolveItem(ref string) (store.Item, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return store.Item{}, errors.New("which item? give a C-ID, e.g. C-0042")
	}
	if cid, ok := parseCID(ref); ok {
		it, err := a.St.Item(a.ctx(), cid)
		if errors.Is(err, store.ErrNotFound) {
			return store.Item{}, fmt.Errorf("%s does not exist", ref)
		}
		return it, err
	}
	if n, err := strconv.ParseInt(ref, 10, 64); err == nil && n > 0 {
		if it, err := a.St.Item(a.ctx(), n); err == nil {
			return it, nil
		}
	}
	if bin, ok := parseBin(ref); ok {
		page, err := a.St.Items(a.ctx(), store.ItemQuery{Bin: &bin, Limit: 200})
		if err != nil {
			return store.Item{}, err
		}
		switch len(page.Rows) {
		case 1:
			return page.Rows[0], nil
		case 0:
			return store.Item{}, fmt.Errorf("bin %04d is empty", bin)
		default:
			var ids []string
			for _, it := range page.Rows {
				ids = append(ids, cidStr(it.CID))
			}
			return store.Item{}, fmt.Errorf("bin %04d holds %d items (%s) — name a C-ID",
				bin, len(page.Rows), strings.Join(ids, ", "))
		}
	}
	// A quoted/unique item name also works ("stock \"10k resistor\" 5"), which
	// keeps autocomplete helpful without forcing the user to look up a C-ID.
	page, err := a.St.Items(a.ctx(), store.ItemQuery{Search: ref, Limit: 5})
	if err != nil {
		return store.Item{}, err
	}
	switch {
	case page.Total == 1 && len(page.Rows) >= 1:
		return page.Rows[0], nil
	case page.Total > 1:
		var ids []string
		for _, it := range page.Rows {
			ids = append(ids, cidStr(it.CID))
		}
		return store.Item{}, fmt.Errorf("%q matches %d items (%s) — name a C-ID", ref, page.Total, strings.Join(ids, ", "))
	default:
		return store.Item{}, fmt.Errorf("no item %q (use C-0042, a 4-digit bin number, or a unique name)", ref)
	}
}

func parseBin(s string) (int, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "@")
	s = strings.TrimPrefix(strings.ToUpper(s), "BIN")
	s = strings.TrimSpace(s)
	if len(s) == 0 || len(s) > 4 {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 9999 {
		return 0, false
	}
	return n, true
}

// applyScope parses an optional list/low scope: dept (1 digit), section (2
// digits, e.g. 15), or exact bin (4 digits). Admin digits map onto the Dewey
// numbering: dept*1000 + section*100 + drawer.
func applyScope(q *store.ItemQuery, scope string) error {
	scope = strings.TrimSpace(scope)
	if scope == "" {
		return nil
	}
	if scope[0] == '@' {
		scope = scope[1:]
	}
	if len(scope) < 1 || len(scope) > 4 {
		return fmt.Errorf("scope must be a department (1), section (15) or bin (1101), got %q", scope)
	}
	for _, r := range scope {
		if r < '0' || r > '9' {
			return fmt.Errorf("scope must be numeric, got %q", scope)
		}
	}
	switch len(scope) {
	case 1:
		d, _ := strconv.Atoi(scope)
		q.Dept = &d
	case 2:
		d, _ := strconv.Atoi(scope[:1])
		s, _ := strconv.Atoi(scope[1:])
		q.Dept, q.Sec = &d, &s
	case 4:
		b, _ := strconv.Atoi(scope)
		q.Bin = &b
	default:
		return fmt.Errorf("scope must be 1, 2, or 4 digits (got %q)", scope)
	}
	return nil
}

// classify guesses the Dewey department/section for a new item name.
// It is intentionally a small ordered keyword table: good enough to file most
// maker-shop parts, while an explicit @bin always wins.
func classify(name string) (dept, sec int) {
	n := strings.ToLower(name)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(n, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("resistor", "ohm", "potentiometer", "thermistor"):
		return 1, 1
	case has("capacitor", "cap ", "ceramic cap", "electrolytic"):
		return 1, 2
	case has("sensor", "dht", "bme", "imu", "accelerometer", "gyro", "ultrasonic", "hc-sr04"):
		return 1, 4
	case has("oled", "lcd", "display", "screen", "module"):
		return 1, 5
	case has("arduino", "esp32", "esp8266", "mcu", "board", "raspberry", "pico", "stm32"):
		return 1, 6
	case has("connector", "header", "jst", "usb", "jack", "terminal block"):
		return 1, 7
	case has("wire", "cable", "ribbon", "jumper"):
		return 1, 8
	case has("transistor", "diode", "mosfet", "opamp", "op-amp", "regulator", "ic ", "chip", "led"):
		return 1, 3
	case has("bolt", "screw", "machine screw"):
		return 2, 1
	case has("nut", "washer"):
		return 2, 2
	case has("rivet", "pin", "cotter"):
		return 2, 3
	case has("hinge", "bracket"):
		return 2, 4
	case has("steel", "aluminium", "aluminum", "brass", "bar stock", "sheet metal"):
		return 3, 1
	case has("end mill", "drill bit", "tap ", "cutting"):
		return 3, 2
	case has("welding", "welding rod", "electrode"):
		return 3, 3
	case has("lumber", "plywood", "board foot", "wood"):
		return 4, 1
	case has("dowel", "trim"):
		return 4, 2
	case has("filament", "pla", "petg", "abs "):
		return 5, 1
	case has("nozzle", "hotend", "hot end"):
		return 5, 2
	case has("build plate", "build surface", "pei"):
		return 5, 3
	case has("resin"):
		return 6, 1
	case has("mold", "mould", "silicone"):
		return 6, 2
	case has("leather", "hide"):
		return 7, 1
	case has("thread", "needle"):
		return 7, 2
	case has("paint", "stain", "primer"):
		return 8, 1
	case has("glue", "adhesive", "epoxy"):
		return 8, 2
	case has("sandpaper", "abrasive", "polish"):
		return 8, 3
	case has("soldering", "solder", "iron "):
		return 9, 2
	case has("tool", "wrench", "plier", "hammer", "clamp", "caliper", "drill", "saw"):
		return 9, 1
	}
	return 0, 0
}

func (a *App) help() {
	a.printf("invc %s — keyboard-first inventory command\n", a.Version)
	a.println("")
	a.println("Everyday:")
	a.println("  add <name> [xN] [@BIN] [--min N] [--value V] [--pkg P] [--part P] [--notes T]")
	a.println("                           [--dept 0-9] [--section 0-9] classify independently of bin")
	a.println("                           exact same name in the same bin adds to its qty")
	a.println("  take C-0042 <n>          take stock off the shelf")
	a.println("  stock C-0042 <n>         add stock to an existing item (unique name also works)")
	a.println("  edit C-0042 qty=<n>      set an exact quantity (or edit C-0042 qty 50)")
	a.println("  edit C-0042 dept=1 section=2  reclassify without moving the physical bin")
	a.println("  find <text>              search (or just type the words)")
	a.println("  list [1|15|1101]         list inventory, dept, section, or bin")
	a.println("  low [scope]              items at or below minimum")
	a.println("  info <C-ID|bin>          full detail card")
	a.println("  look [at|in|for] <ref>   shelves / item / bin / search (examine, inspect, x)")
	a.println("  check [on] <ref> [actual] audit stock & count history; actual records a count")
	a.println("  photo <C-ID> [file|rm]   attach/replace/remove a stored component image")
	a.println("  attach <C-ID> [file|rm <id>]  list/add/remove datasheets/files")
	a.println("  move <C-ID> <bin> [qty]  re-bin/consolidate, or move qty from primary")
	a.println("  split <C-ID> <bin> <qty> split stock from primary into another bin")
	a.println("  locations <C-ID>         show per-bin stock (locs/loc)")
	a.println("  alternate [add|rm] <C-ID> [<alt C-ID>]  substitute parts list")
	a.println("  field [list] | field add <key> <label> | field set <C-ID> <key> <value> | field show <C-ID> | field rm <C-ID> <key>")
	a.println("  tag <C-ID> [add|rm <tag>]  custom tags (searchable, undoable)")
	a.println("  edit <C-ID> field=value  change name/bin/dept/section/qty/min/value/pkg/part/supplier/notes")
	a.println("  del <C-ID>               delete (undo puts it back with the same C-ID)")
	a.println("  undo                     reverse the last change")
	a.println("  redo                     reapply the last undone change")
	a.println("  recent [by <name>] [n]   activity log")
	a.println("")
	a.println("Projects:")
	a.println("  project new <name> | project <name> | project list")
	a.println("  project add <name> <C-ID> [need] | project rm <name> <C-ID>")
	a.println("  project component <parent> <child> [qty] | project unlink <parent> <child>")
	a.println("  project doc <name> [file|rm <id>] | project use <name> | build <name> [--partial]")
	a.println("")
	a.println("Stock and data:")
	a.println("  count <C-ID|bin> [actual] | countlog")
	a.println("  map | bins | stats | health | doctor | merge <keep> <drop>")
	a.println("  import <file.csv|tsv|xlsx|paste> | import legacy <file.json> [confirm]")
	a.println("  export [file.csv|xlsx] | template | backup <file> | report [scope] | tutorial")
	a.println("  remind [add <text> --in 2h|--due 2026-12-30T09:00 | done <id> | list]")
	a.println("  cost: edit <C-ID> cost=12.50 or add ... --cost 12.50 (report valuation)")
	a.println("  labels [scope] [--items] [--barcode qr|code128|both] [--size WxH] [-o file.html] | scan [--watch] <code>")
	a.println("  db | who <name|-> | config server <url>")
	a.println("  token [list] | token add <name> [--role readonly|editor|admin] | token revoke <id>")
	a.println("  snapshot [name] | snapshots | snapshot verify <name> | rollback <name> --yes (offline)")
	a.println("  settings [list|get <key>|set <key> <value>]  names, departments, UI tokens")
	a.println("")
	a.println("Updates and hosting:")
	a.println("  station [serve flags]    station app: DB + server + embedded cmd window (default)")
	a.println("  station --attach [URL]   remote client window (no local DB/server; URL from flag or config server)")
	a.println("  station --attach [URL] --kiosk  locked fullscreen client (exit/windowed disabled)")
	a.println("  station --tui            full-screen terminal UI instead of window (SSH/kiosk tty)")
	a.println("  station --no-window      headless server (same as serve); --fullscreen hides the OS bar (Esc returns to a window)")
	a.println("  update status|check|stage <file> --version V|apply")
	a.println("  push-update <file> --to <url> --version V [--token T]")
	a.println("  serve [--addr host:port] [--base-path /invc] [--token T]")
	a.println("")
	a.println("Any unknown word is treated as a search. Quote names with spaces.")
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// stdinIsTTY reports whether the reader is an interactive character device.
func stdinIsTTY(f *os.File) bool {
	if f == nil {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}
