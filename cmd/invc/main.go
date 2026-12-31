// Command invc is the INV.CMD inventory terminal: one binary, typed commands,
// one SQLite file, optional shared hosting and automatic updates.
//
//	invc                         # interactive prompt
//	invc add "10k resistor" x50  # one-shot command
//	invc -db shop.db serve --base-path /invc
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"invc/internal/cli"
	"invc/internal/config"
	"invc/internal/remote"
	"invc/internal/store"
	"invc/internal/update"
)

// version is stamped with: -ldflags "-X main.version=1.2.3"
var version = "dev"

// sourceURL is stamped at build time for AGPL section 13. A build script should
// set this to the repository that corresponds to the binary being served.
var sourceURL = "https://github.com/OopsieLazy/invc"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(argv []string) int {
	// Global options are accepted before the command: invc [--db P] [--server URL]
	// [--token T] [--as NAME] <command> [args...]
	var (
		dbFlag     string
		serverFlag string
		tokenFlag  string
		asFlag     string
		showVer    bool
	)
	args := argv
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		arg := args[0]
		name, eq, hasEq := strings.Cut(arg, "=")
		next := func() (string, bool) {
			if hasEq {
				return eq, true
			}
			if len(args) < 2 {
				return "", false
			}
			args = args[1:]
			return args[0], true
		}
		switch name {
		case "-db", "--db":
			v, ok := next()
			if !ok {
				return fail("--db needs a path")
			}
			dbFlag = v
		case "-server", "--server":
			v, ok := next()
			if !ok {
				return fail("--server needs a URL")
			}
			serverFlag = v
		case "-token", "--token":
			v, ok := next()
			if !ok {
				return fail("--token needs a value")
			}
			tokenFlag = v
		case "-as", "--as":
			v, ok := next()
			if !ok {
				return fail("--as needs a name")
			}
			asFlag = v
		case "-version", "--version":
			showVer = true
		case "-h", "--help":
			args = append([]string{"help"}, args[1:]...)
			goto parsed
		default:
			// A command with its own flags (serve --addr ...) reaches here only if
			// the first command token itself starts with '-', which is an error.
			return fail(fmt.Sprintf("unknown global option %q", arg))
		}
		args = args[1:]
	}
parsed:

	cfg, err := config.Load()
	if err != nil {
		return fail(err.Error())
	}
	if v := os.Getenv("INVC_DB"); v != "" {
		cfg.DBPath = v
	}
	if v := os.Getenv("INVC_SERVER"); v != "" {
		cfg.ServerURL = v
	}
	if v := os.Getenv("INVC_TOKEN"); v != "" {
		cfg.Token = v
	}
	if v := os.Getenv("INVC_AS"); v != "" {
		cfg.Operator = v
	}
	if dbFlag != "" {
		cfg.DBPath = dbFlag
	}
	if serverFlag != "" {
		cfg.ServerURL = serverFlag
	}
	if tokenFlag != "" {
		cfg.Token = tokenFlag
	}
	if asFlag != "" {
		cfg.Operator = store.CleanOperator(asFlag)
	}

	if showVer {
		fmt.Printf("invc %s\nsource: %s\n", version, sourceURL)
		return 0
	}

	dataDir := config.DataDir()
	if cfg.DBPath == "" {
		cfg.DBPath = config.DefaultDBPath()
	}
	// Relative paths stay relative to the invocation directory, which is what a
	// person typing `-db scratch.db` expects.

	firstCmd := ""
	if len(args) > 0 {
		firstCmd = strings.ToLower(args[0])
	}
	// Station --attach/--remote is a pure client: resolve its target before store
	// selection so it never opens or creates a local SQLite database. `kiosk`
	// alias only selects attach mode when an attach URL/config is present.
	attachMode, attachURL := stationAttachFlag(args)
	if attachMode {
		raw := attachURL
		if raw == "" {
			raw = cfg.ServerURL
		}
		norm, err := config.ValidateServerURL(raw)
		if err != nil {
			return fail("station --attach: " + err.Error())
		}
		if norm == "" {
			return fail("station --attach needs a server URL: pass --attach <http(s)://host[:port][/prefix]> or set `config server <url>`")
		}
		cfg.ServerURL = norm
	}
	localOnly := firstCmd == "serve" || firstCmd == "daemon" || firstCmd == "host" ||
		firstCmd == "station" || firstCmd == "app" || firstCmd == "gui" || firstCmd == "window" ||
		firstCmd == "kiosk" || firstCmd == "fullscreen" || firstCmd == "tui"
	if attachMode {
		localOnly = false
	}
	// Apply a previously staged update before doing work. Activation swaps the
	// binary on disk; this process keeps running its current code for the command
	// in progress, and the next invocation uses the new build. `serve`, `station`
	// and their aliases leave activation to their in-process updater loop so the
	// new binary actually serves.
	skipAutoApply := firstCmd == "update" || localOnly || firstCmd == "rollback" || attachMode
	if os.Getenv("INVC_NO_AUTO_APPLY") != "1" && firstCmd != "" && !skipAutoApply {
		mgr := update.New(dataDir, executablePath(), version)
		if ok, err := mgr.Activate(); err == nil && ok {
			fmt.Fprintln(os.Stderr, "invc: staged update activated (takes effect next run)")
		}
	}

	if firstCmd == "rollback" {
		if strings.TrimSpace(cfg.ServerURL) != "" && dbFlag == "" {
			return fail("rollback is offline and local-only: unset config server (config server -) or pass -db <local database> on the database host")
		}
		if err := cli.RunRollbackOffline(cfg.DBPath, dataDir, args[1:], os.Stdout); err != nil {
			return fail(err.Error())
		}
		return 0
	}

	var st store.Store
	// `serve`, `station` and their aliases always own a local SQLite file on this
	// machine, even if the client config points at a remote server.
	serverURL := strings.TrimSpace(cfg.ServerURL)
	if serverURL != "" && !localOnly {
		normalized, err := config.ValidateServerURL(serverURL)
		if err != nil {
			return fail(err.Error())
		}
		st = remote.New(normalized, cfg.Token)
	} else {
		if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0o755); err != nil {
			return fail("create data directory: " + err.Error())
		}
		sq, err := store.OpenSQLite(cfg.DBPath)
		if err != nil {
			return fail(err.Error())
		}
		defer sq.Close()
		st = sq
	}

	isTTY := false
	if fi, err := os.Stdin.Stat(); err == nil {
		isTTY = fi.Mode()&os.ModeCharDevice != 0
	}
	app := cli.New(st, cfg, os.Stdout, os.Stdin, isTTY, version, sourceURL, dataDir)

	var runErr error
	if len(args) == 0 {
		// No arguments: interactive prompt on a terminal, or execute piped lines
		// (useful for scripts and for a USB keyboard-wedge scanner feed).
		runErr = app.RunREPL()
	} else {
		runErr = app.Exec(args)
	}
	if errors.Is(runErr, cli.ErrExit) {
		return 0
	}
	if runErr != nil {
		fmt.Fprintln(os.Stderr, "invc: "+runErr.Error())
		return 1
	}
	return 0
}

func fail(msg string) int {
	fmt.Fprintln(os.Stderr, "invc: "+msg)
	return 1
}

func executablePath() string {
	if p, err := os.Executable(); err == nil {
		return p
	}
	return os.Args[0]
}

// stationAttachFlag detects station/app/kiosk --attach/--remote before store
// selection. It returns the optional URL directly following the flag or after '='.
func stationAttachFlag(args []string) (bool, string) {
	if len(args) == 0 {
		return false, ""
	}
	switch strings.ToLower(args[0]) {
	case "station", "app", "gui", "window", "kiosk", "fullscreen":
	default:
		return false, ""
	}
	for i := 1; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--attach" || arg == "-attach" || arg == "--remote" || arg == "-remote":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				return true, args[i+1]
			}
			return true, ""
		case strings.HasPrefix(arg, "--attach=") || strings.HasPrefix(arg, "-attach=") ||
			strings.HasPrefix(arg, "--remote=") || strings.HasPrefix(arg, "-remote="):
			_, v, _ := strings.Cut(arg, "=")
			return true, v
		}
	}
	return false, ""
}
