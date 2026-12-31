package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"invc/internal/config"
)

// openAppWindowHook is overridable in tests so attach-mode paths can be
// exercised without launching a real browser.
var openAppWindowHook = openAppWindow

// cmdStation is the station application. By default it owns the local SQLite
// database, starts the embedded HTTP/scan/update server in-process, and opens the
// embedded command window page in Chromium/Edge app mode (the same dedicated
// window approach the original INV.OS used). `--tui` keeps the previous
// full-screen terminal UI for SSH/kiosk terminals; `--no-window` is headless
// serve mode.
func (a *App) cmdStation(args []string) error {
	o, so, err := parseStationOptions(args, a.Cfg.Token)
	if err != nil {
		return err
	}
	if so.attachSet {
		return a.runAttachStation(o, so)
	}
	if so.noWindow {
		return a.runServeOptions(o)
	}
	ls, err := a.startLocalServer(o)
	if err != nil {
		return err
	}
	activateCh := make(chan struct{}, 1)
	runCtx, stopUpdater := context.WithCancel(context.Background())
	defer stopUpdater()

	if so.tui {
		return a.runStationTUIWithServer(ls, o, activateCh, runCtx, stopUpdater)
	}
	// Window mode is the default station experience.
	windowURL := strings.TrimRight(ls.baseURL(), "/") + "/app"
	if so.kiosk {
		windowURL += "?kiosk=1"
	}
	profileDir := ""
	if a.DataDir != "" {
		profileDir = filepath.Join(a.DataDir, "window")
	}
	win, winErr := openAppWindowHook(windowURL, profileDir, so.fullscreen)
	if winErr != nil {
		if a.IsTTY && isTerminalWriter(a.Out) {
			a.printf("app window unavailable (%v); falling back to terminal UI\n", winErr)
			return a.runStationTUIWithServer(ls, o, activateCh, runCtx, stopUpdater)
		}
		_ = ls.shutdown()
		return winErr
	}
	ls.srv.SetWindowControl(win.SetFullscreen)
	quitCh := make(chan struct{}, 1)
	ls.srv.SetQuit(func() error {
		select {
		case quitCh <- struct{}{}:
		default:
		}
		return nil
	})
	return a.runStationWindowLoop(ls, o, win, windowURL, activateCh, quitCh, runCtx, stopUpdater)
}

type stationOptions struct {
	tui        bool
	noWindow   bool
	fullscreen bool
	kiosk      bool
	attachSet  bool
	attachURL  string
}

func parseStationOptions(args []string, fallbackToken string) (serveOptions, stationOptions, error) {
	var rest []string
	var so stationOptions
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--tui" || arg == "-tui":
			so.tui = true
		case arg == "--no-window" || arg == "-no-window":
			so.noWindow = true
		case arg == "--fullscreen" || arg == "-fullscreen":
			so.fullscreen = true
		case arg == "--kiosk" || arg == "-kiosk":
			so.kiosk = true
			so.fullscreen = true
		case arg == "--attach" || arg == "-attach" || arg == "--remote" || arg == "-remote":
			so.attachSet = true
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				so.attachURL = args[i]
			}
		case strings.HasPrefix(arg, "--attach=") || strings.HasPrefix(arg, "-attach=") ||
			strings.HasPrefix(arg, "--remote=") || strings.HasPrefix(arg, "-remote="):
			so.attachSet = true
			if _, v, ok := strings.Cut(arg, "="); ok {
				so.attachURL = v
			}
		default:
			rest = append(rest, arg)
		}
	}
	if so.tui && so.noWindow {
		return serveOptions{}, so, errors.New("--tui and --no-window cannot be combined")
	}
	if so.attachSet && (so.tui || so.noWindow) {
		return serveOptions{}, so, errors.New("--attach cannot be combined with --tui or --no-window")
	}
	if so.kiosk && so.tui {
		return serveOptions{}, so, errors.New("--kiosk cannot be combined with --tui")
	}
	o, err := parseServeOptions(rest, fallbackToken)
	return o, so, err
}

// attachTarget resolves the validated remote server URL for station --attach.
func (a *App) attachTarget(so stationOptions) (string, error) {
	raw := strings.TrimSpace(so.attachURL)
	if raw == "" {
		raw = strings.TrimSpace(a.Cfg.ServerURL)
	}
	if raw == "" {
		return "", errors.New("station --attach needs a server URL: pass --attach <http(s)://host[:port][/prefix]> or set `config server <url>`")
	}
	norm, err := config.ValidateServerURL(raw)
	if err != nil {
		return "", err
	}
	if norm == "" {
		return "", errors.New("station --attach needs a server URL")
	}
	return norm, nil
}

// runAttachStation is the M35 remote-client mode: it opens the dedicated app
// window against an already-running server and never opens local SQLite, starts
// a local HTTP server, updater, backup loop or phone host.
func (a *App) runAttachStation(_ serveOptions, so stationOptions) error {
	target, err := a.attachTarget(so)
	if err != nil {
		return err
	}
	base := strings.TrimRight(target, "/")
	windowURL := base + "/app?attach=1"
	if so.kiosk {
		windowURL += "&kiosk=1"
	}
	profileDir := ""
	if a.DataDir != "" {
		profileDir = filepath.Join(a.DataDir, "window-attach")
	}
	win, err := openAppWindowHook(windowURL, profileDir, so.fullscreen || so.kiosk)
	if err != nil {
		return err
	}
	a.printf("invc attach %s\n", a.Version)
	a.printf("  server    %s\n", target)
	if win.appMode {
		a.printf("  window    %s (dedicated app window)\n", windowURL)
	} else {
		a.printf("  window    %s (default browser fallback)\n", windowURL)
	}
	if so.kiosk {
		a.println("  kiosk mode: fullscreen locked; exit/quit/windowed are disabled")
	} else {
		a.println("  enter the API token once in the window (key <token>); this profile keeps it")
	}
	a.println("  no local database or server is started by --attach")
	a.println("  press ctrl+c in this terminal to close the client window")
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	select {
	case <-sigCh:
		win.Close()
		return nil
	case <-win.Done():
		return nil
	}
}

func (a *App) activateStationUpdate(ls *localServer, o serveOptions) error {
	ok, actErr := ls.mgr.Activate()
	if actErr != nil || !ok {
		_ = ls.shutdown()
		if actErr != nil {
			return fmt.Errorf("update activation failed: %w", actErr)
		}
		return nil
	}
	_ = ls.shutdown()
	if o.exitOnUpdate {
		a.println("update activated - closing for the service manager to restart")
		return nil
	}
	a.println("update activated - restarting invc station")
	return spawnSelf()
}

func (a *App) runStationWindowLoop(ls *localServer, o serveOptions, win *appWindow, windowURL string, activateCh chan struct{}, quitCh <-chan struct{}, runCtx context.Context, stopUpdater context.CancelFunc) error {
	if !o.noUpdate {
		go a.updaterLoop(runCtx, ls.mgr, o, ls.wakeCh, activateCh, a.printf)
	}
	a.printf("invc station %s\n", a.Version)
	a.printf("  database  %s\n", a.St.Path())
	a.printf("  server    %s\n", ls.baseURL())
	a.printf("  scan page %s/scan\n", strings.TrimRight(ls.baseURL(), "/"))
	if win.appMode {
		a.printf("  window    %s (dedicated app window)\n", windowURL)
	} else {
		a.printf("  window    %s (default browser fallback)\n", windowURL)
	}
	a.println("  press ctrl+c in this terminal to stop")

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	for {
		select {
		case err := <-ls.errCh:
			win.Close()
			return err
		case <-sigCh:
			a.println("\nshutting down…")
			stopUpdater()
			win.Close()
			return ls.shutdown()
		case <-quitCh:
			stopUpdater()
			win.Close()
			return ls.shutdown()
		case <-activateCh:
			ok, actErr := ls.mgr.Activate()
			if actErr != nil || !ok {
				a.printf("update activation failed: %v (still serving current version)\n", actErr)
				continue
			}
			stopUpdater()
			win.Close()
			_ = ls.shutdown()
			if o.exitOnUpdate {
				a.println("update activated - closing for the service manager to restart")
				return nil
			}
			a.println("update activated - restarting invc station")
			return spawnSelf()
		}
	}
}

func (a *App) runStationTUIWithServer(ls *localServer, o serveOptions, activateCh chan struct{}, runCtx context.Context, stopUpdater context.CancelFunc) error {
	interactive := a.IsTTY && isTerminalWriter(a.Out)
	if !interactive {
		// Piped/non-tty use (scripts, tests, CI): same server + commands, plain
		// output instead of ANSI full-screen redraws.
		if !o.noUpdate {
			go a.updaterLoop(runCtx, ls.mgr, o, ls.wakeCh, activateCh, a.printf)
		}
		a.printf("invc station %s\n", a.Version)
		a.printf("  database  %s\n", a.St.Path())
		a.printf("  server    %s\n", ls.baseURL())
		a.printf("  scan page %s/scan\n", strings.TrimRight(ls.baseURL(), "/"))
		a.println("  type help for commands; exit to stop")
		err := a.RunREPL()
		stopUpdater()
		_ = ls.shutdown()
		return err
	}

	bgLog := make(chan string, 64)
	logf := func(format string, args ...any) {
		msg := strings.TrimRight(fmt.Sprintf(format, args...), "\r\n")
		if msg == "" {
			return
		}
		select {
		case bgLog <- msg:
		default:
		}
	}
	if !o.noUpdate {
		go a.updaterLoop(runCtx, ls.mgr, o, ls.wakeCh, activateCh, logf)
	}
	activate, err := a.runStationTUI(ls, activateCh, bgLog)
	stopUpdater()
	if err != nil {
		_ = ls.shutdown()
		return err
	}
	if !activate {
		return ls.shutdown()
	}
	return a.activateStationUpdate(ls, o)
}

func isTerminalWriter(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func envTermSize() (int, int) {
	w, h := 80, 24
	if v := strings.TrimSpace(os.Getenv("COLUMNS")); v != "" {
		if n, err := parseIntPositive(v); err == nil {
			w = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("LINES")); v != "" {
		if n, err := parseIntPositive(v); err == nil {
			h = n
		}
	}
	if w < 40 {
		w = 40
	}
	if h < 10 {
		h = 10
	}
	return w, h
}

func parseIntPositive(s string) (int, error) {
	var n int
	if _, err := fmt.Sscanf(s, "%d", &n); err != nil {
		return 0, err
	}
	if n <= 0 {
		return 0, errors.New("not positive")
	}
	return n, nil
}

// stationTUI holds the scrollback and rendering state. All mutations happen on
// the main station loop; command output is captured into a buffer.
type stationTUI struct {
	app       *App
	ls        *localServer
	lines     []string
	width     int
	height    int
	lastStats string
}

func (a *App) runStationTUI(ls *localServer, activateCh <-chan struct{}, bgLog <-chan string) (bool, error) {
	w, h := terminalSize()
	st := &stationTUI{app: a, ls: ls, width: w, height: h}
	st.addLines([]string{
		fmt.Sprintf("INVC %s station", a.Version),
		fmt.Sprintf("server: %s   scan: %s/scan", ls.baseURL(), strings.TrimRight(ls.baseURL(), "/")),
		fmt.Sprintf("database: %s", a.St.Path()),
		"type help for commands, clear to clear scrollback, exit or Ctrl+C to stop",
		"",
	})

	out := a.Out
	// Alternate screen + redraws; restored on every exit path so a crash/quit
	// never leaves the user's shell on a blank alt buffer.
	fmt.Fprint(out, "\x1b[?1049h\x1b[?25h\x1b[2J\x1b[H")
	defer fmt.Fprint(out, "\x1b[0m\x1b[?1049l")

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	lineCh := make(chan string)
	eofCh := make(chan error, 1)
	go func() {
		sc := bufio.NewScanner(a.In)
		sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for sc.Scan() {
			lineCh <- sc.Text()
		}
		eofCh <- sc.Err()
		close(lineCh)
	}()

	for {
		st.width, st.height = terminalSize()
		st.draw(out)
		select {
		case <-sigCh:
			return false, nil
		case err := <-eofCh:
			return false, err
		case line, ok := <-lineCh:
			if !ok {
				return false, nil
			}
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			lower := strings.ToLower(line)
			if lower == "exit" || lower == "quit" || lower == ":q" {
				return false, nil
			}
			if lower == "clear" || lower == "cls" {
				st.lines = nil
				continue
			}
			st.add("invc> " + line)
			fields := strings.Fields(lower)
			if len(fields) > 0 && isNestedServerCommand(fields[0]) {
				st.add("server is already running inside station (use status/health; exit to stop)")
				continue
			}
			var buf bytes.Buffer
			a.Out = &buf
			execErr := a.Exec(fieldsArgs(line))
			a.Out = out
			for _, l := range splitOutputLines(buf.String()) {
				st.add(l)
			}
			if execErr != nil && !errors.Is(execErr, ErrExit) {
				st.add("error: " + execErr.Error())
			}
			if len(st.lines) > 2000 {
				st.lines = st.lines[len(st.lines)-2000:]
			}
		case msg := <-bgLog:
			st.add(msg)
		case <-activateCh:
			return true, nil
		}
	}
}

func isNestedServerCommand(word string) bool {
	switch word {
	case "serve", "daemon", "host", "station", "app", "kiosk", "fullscreen":
		return true
	}
	return false
}

func fieldsArgs(line string) []string {
	args, err := SplitArgs(line)
	if err != nil {
		return []string{line}
	}
	return args
}

func splitOutputLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func (st *stationTUI) add(line string) {
	st.lines = append(st.lines, line)
	if len(st.lines) > 2000 {
		st.lines = st.lines[len(st.lines)-2000:]
	}
}

func (st *stationTUI) addLines(lines []string) {
	for _, l := range lines {
		st.add(l)
	}
}

func (st *stationTUI) header() string {
	stats := "stats ?"
	if s, err := st.app.St.Stats(st.app.ctx()); err == nil {
		stats = fmt.Sprintf("%d items / %d pcs / %d low", s.Items, s.Pieces, s.Low)
	}
	db := st.app.St.Path()
	if i := strings.LastIndexAny(db, `/\`); i >= 0 && i+1 < len(db) {
		db = db[i+1:]
	}
	return fmt.Sprintf(" INVC %s | %s | %s | %s ", st.app.Version, stats, st.ls.baseURL(), db)
}

func (st *stationTUI) hint() string {
	return " type help for commands | clear | exit or Ctrl+C to stop | server + database running "
}

func (st *stationTUI) draw(out io.Writer) {
	w, h := st.width, st.height
	if w < 40 {
		w = 40
	}
	if h < 10 {
		h = 10
	}
	header := st.header()
	if n := len([]rune(header)); n > w {
		header = string([]rune(header)[:w])
	} else {
		header += strings.Repeat(" ", w-n)
	}
	hint := st.hint()
	if n := len([]rune(hint)); n > w {
		hint = string([]rune(hint)[:w])
	}
	// body rows: 3..h-2 inclusive (row 1 header, row 2 rule, h-1 prompt, h hint)
	bodyRows := h - 4
	if bodyRows < 1 {
		bodyRows = 1
	}
	var wrapped []string
	for _, line := range st.lines {
		wrapped = append(wrapped, wrapText(line, w)...)
	}
	if len(wrapped) > bodyRows {
		wrapped = wrapped[len(wrapped)-bodyRows:]
	}
	var b strings.Builder
	b.WriteString("\x1b[2J\x1b[H")
	fmt.Fprintf(&b, "\x1b[1;1H\x1b[7m%s\x1b[0m", header)
	fmt.Fprintf(&b, "\x1b[2;1H\x1b[2m%s\x1b[0m", strings.Repeat("-", w))
	for i, line := range wrapped {
		row := 3 + i
		if row > h-2 {
			break
		}
		fmt.Fprintf(&b, "\x1b[%d;1H\x1b[K%s", row, line)
	}
	fmt.Fprintf(&b, "\x1b[%d;1H\x1b[K\x1b[1minvc> \x1b[0m", h-1)
	fmt.Fprintf(&b, "\x1b[%d;1H\x1b[2m%s\x1b[0m", h, hint)
	fmt.Fprintf(&b, "\x1b[%d;7H", h-1)
	_, _ = io.WriteString(out, b.String())
}

func wrapText(line string, width int) []string {
	line = strings.ReplaceAll(line, "\t", "    ")
	line = strings.ReplaceAll(line, "\r", "")
	if width < 1 {
		width = 1
	}
	if line == "" {
		return []string{""}
	}
	runes := []rune(line)
	var out []string
	for len(runes) > width {
		out = append(out, string(runes[:width]))
		runes = runes[width:]
	}
	if len(runes) > 0 || len(out) == 0 {
		out = append(out, string(runes))
	}
	return out
}
