package cli

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"invc/internal/server"
	"invc/internal/update"
)

type serveOptions struct {
	addr           string
	port           int
	lan            bool
	basePath       string
	token          string
	requireKey     bool
	openInternet   bool
	certFile       string
	keyFile        string
	gitDir         string
	gitRemote      string
	gitBranch      string
	inboxDir       string
	updateInterval time.Duration
	noUpdate       bool
	exitOnUpdate   bool
	backupDir      string
	backupInterval time.Duration
	backupKeep     int
	accessLog      bool
}

func parseServeOptions(args []string, fallbackToken string) (serveOptions, error) {
	// Git auto-update settings may come from the environment so a service unit
	// can enable GitHub updates by setting INVC_GIT_DIR in its env file without
	// rewriting ExecStart; explicit flags still win.
	envGitDir := strings.TrimSpace(os.Getenv("INVC_GIT_DIR"))
	envGitRemote := strings.TrimSpace(os.Getenv("INVC_GIT_REMOTE"))
	if envGitRemote == "" {
		envGitRemote = "origin"
	}
	envGitBranch := strings.TrimSpace(os.Getenv("INVC_GIT_BRANCH"))
	if envGitBranch == "" {
		envGitBranch = "main"
	}
	o := serveOptions{
		addr: "127.0.0.1:8139", port: 8139, basePath: "", token: fallbackToken,
		gitDir: envGitDir, gitRemote: envGitRemote, gitBranch: envGitBranch,
		updateInterval: 5 * time.Minute,
		backupInterval: 24 * time.Hour, backupKeep: 7,
		accessLog: os.Getenv("INVC_ACCESS_LOG") == "1",
	}
	value := func(i *int, flag string, eq string) (string, error) {
		if eq != "" {
			return eq, nil
		}
		if *i+1 >= len(args) {
			return "", fmt.Errorf("%s needs a value", flag)
		}
		*i++
		return args[*i], nil
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, eq, _ := strings.Cut(arg, "=")
		switch name {
		case "--addr", "-addr":
			v, err := value(&i, name, eq)
			if err != nil {
				return o, err
			}
			o.addr = v
		case "--port", "-port":
			v, err := value(&i, name, eq)
			if err != nil {
				return o, err
			}
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 65535 {
				return o, fmt.Errorf("port must be 1-65535, got %q", v)
			}
			o.port = n
		case "--lan", "-lan":
			o.lan = true
		case "--base-path", "-base-path":
			v, err := value(&i, name, eq)
			if err != nil {
				return o, err
			}
			o.basePath = v
		case "--token", "-token":
			v, err := value(&i, name, eq)
			if err != nil {
				return o, err
			}
			o.token = v
		case "--require-key", "-require-key":
			o.requireKey = true
		case "--open-to-internet", "-open-to-internet":
			o.openInternet = true
		case "--cert", "-cert":
			v, err := value(&i, name, eq)
			if err != nil {
				return o, err
			}
			o.certFile = v
		case "--key", "-key":
			v, err := value(&i, name, eq)
			if err != nil {
				return o, err
			}
			o.keyFile = v
		case "--git-dir", "-git-dir":
			v, err := value(&i, name, eq)
			if err != nil {
				return o, err
			}
			o.gitDir = v
		case "--git-remote", "-git-remote":
			v, err := value(&i, name, eq)
			if err != nil {
				return o, err
			}
			o.gitRemote = v
		case "--git-branch", "-git-branch":
			v, err := value(&i, name, eq)
			if err != nil {
				return o, err
			}
			o.gitBranch = v
		case "--inbox", "-inbox":
			v, err := value(&i, name, eq)
			if err != nil {
				return o, err
			}
			o.inboxDir = v
		case "--update-interval", "-update-interval":
			v, err := value(&i, name, eq)
			if err != nil {
				return o, err
			}
			d, err := time.ParseDuration(v)
			if err != nil || d < 100*time.Millisecond {
				return o, fmt.Errorf("update-interval must be a duration >= 100ms, got %q", v)
			}
			o.updateInterval = d
		case "--access-log", "-access-log":
			o.accessLog = true
		case "--no-update", "-no-update":
			o.noUpdate = true
		case "--exit-on-update", "-exit-on-update":
			o.exitOnUpdate = true
		case "--backup-dir", "-backup-dir":
			v, err := value(&i, name, eq)
			if err != nil {
				return o, err
			}
			o.backupDir = v
		case "--backup-interval", "-backup-interval":
			v, err := value(&i, name, eq)
			if err != nil {
				return o, err
			}
			d, err := time.ParseDuration(v)
			if err != nil || d < time.Second {
				return o, fmt.Errorf("backup-interval must be a duration >= 1s, got %q", v)
			}
			o.backupInterval = d
		case "--backup-keep", "-backup-keep":
			v, err := value(&i, name, eq)
			if err != nil {
				return o, err
			}
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 365 {
				return o, fmt.Errorf("backup-keep must be 1-365, got %q", v)
			}
			o.backupKeep = n
		default:
			return o, fmt.Errorf("unknown serve option %q", arg)
		}
	}
	if o.lan {
		o.addr = "0.0.0.0:" + strconv.Itoa(o.port)
	} else if !strings.Contains(o.addr, ":") {
		o.addr = net.JoinHostPort(o.addr, strconv.Itoa(o.port))
	} else if o.port != 8139 {
		host, _, err := net.SplitHostPort(o.addr)
		if err != nil {
			return o, fmt.Errorf("addr must be host:port, got %q", o.addr)
		}
		o.addr = net.JoinHostPort(host, strconv.Itoa(o.port))
	}
	if _, _, err := net.SplitHostPort(o.addr); err != nil {
		return o, fmt.Errorf("addr must be host:port, got %q", o.addr)
	}
	if (o.certFile == "") != (o.keyFile == "") {
		return o, errors.New("--cert and --key go together: give both or neither")
	}
	base, err := server.NormalizeBasePath(o.basePath)
	if err != nil {
		return o, err
	}
	o.basePath = base
	if !isLoopbackHost(hostOnly(o.addr)) && strings.TrimSpace(o.token) == "" {
		return o, errors.New("binding a non-loopback address requires --token (use a long random value; or keep the default 127.0.0.1 and put a reverse proxy with auth in front)")
	}
	if o.requireKey && strings.TrimSpace(o.token) == "" {
		return o, errors.New("--require-key needs --token")
	}
	return o, nil
}

func isLoopbackHost(host string) bool {
	host = strings.TrimSpace(host)
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func hostOnly(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	return host
}

// localServer is the shared HTTP + updater runtime behind `serve` and the
// full-screen `station` application. After the listener is bound and the serve
// goroutine is running, command output is no longer used for its own lifecycle
// except through Close; station owns the terminal.
type localServer struct {
	srv     *server.Server
	httpSrv *http.Server
	ln      net.Listener
	mgr     *update.Manager
	wakeCh  chan struct{}
	scheme  string
	errCh   chan error
	o       serveOptions

	backupCancel context.CancelFunc
	pushCancel   context.CancelFunc
	phone        *phoneHostManager
}

func (a *App) startLocalServer(o serveOptions) (*localServer, error) {
	if strings.HasPrefix(a.St.Path(), "http://") || strings.HasPrefix(a.St.Path(), "https://") {
		return nil, errors.New("server needs a local database (unset config server first)")
	}
	mgr := update.New(a.DataDir, executablePath(), a.Version)
	wakeCh := make(chan struct{}, 1)
	srv := server.New(a.St)
	srv.Token = o.token
	srv.RequireKey = o.requireKey
	srv.OpenToInternet = o.openInternet
	srv.BasePath = o.basePath
	srv.Version = a.Version
	srv.Commander = a
	srv.DataDir = a.DataDir
	srv.AccessLog = o.accessLog
	if !o.noUpdate {
		srv.UpdateMgr = mgr
		srv.OnUpdateReady = wakeCh
	}
	handler := srv.Handler()
	phoneMgr := newPhoneHostManager(a.DataDir, o.basePath, o.token, handler)
	srv.SetPhoneHost(phoneMgr.Status, phoneMgr.Start, phoneMgr.Stop, phoneMgr.Rotate)
	// Reopen the phone listener when the user had left it enabled so installed
	// phone PWAs keep working across service restarts/auto-updates.
	if _, err := phoneMgr.AutoStart(); err != nil {
		log.Printf("phone connection autostart: %v", err)
	}
	httpSrv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	ln, netErr := net.Listen("tcp", o.addr)
	if netErr != nil {
		return nil, fmt.Errorf("listen on %s: %w (is another copy already running?)", o.addr, netErr)
	}
	if o.certFile == "" && !isLoopbackHost(hostOnly(o.addr)) {
		certPath, keyPath, err := ensureSelfSignedCert(a.DataDir)
		if err != nil {
			_ = ln.Close()
			return nil, fmt.Errorf("self-signed TLS for LAN: %w", err)
		}
		o.certFile, o.keyFile = certPath, keyPath
	}
	scheme := "http"
	if o.certFile != "" {
		scheme = "https"
	}
	ls := &localServer{
		srv: srv, httpSrv: httpSrv, ln: ln, mgr: mgr, wakeCh: wakeCh,
		scheme: scheme, errCh: make(chan error, 1), o: o, phone: phoneMgr,
	}
	if o.backupDir != "" {
		bctx, bcancel := context.WithCancel(context.Background())
		ls.backupCancel = bcancel
		go a.backupLoop(bctx, o)
	}
	pctx, pcancel := context.WithCancel(context.Background())
	ls.pushCancel = pcancel
	go srv.PushLoop(pctx)
	go func() {
		var serveErr error
		if o.certFile != "" {
			serveErr = httpSrv.ServeTLS(ln, o.certFile, o.keyFile)
		} else {
			serveErr = httpSrv.Serve(ln)
		}
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			ls.errCh <- serveErr
		}
	}()
	return ls, nil
}

func (ls *localServer) baseURL() string {
	base := ls.o.basePath
	if base == "" {
		base = "/"
	}
	return ls.scheme + "://" + ls.o.addr + base
}

func (ls *localServer) shutdown() error {
	if ls.backupCancel != nil {
		ls.backupCancel()
	}
	if ls.pushCancel != nil {
		ls.pushCancel()
	}
	if ls.phone != nil {
		_ = ls.phone.Close()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return ls.httpSrv.Shutdown(ctx)
}

func (a *App) cmdServe(args []string) error {
	o, err := parseServeOptions(args, a.Cfg.Token)
	if err != nil {
		return err
	}
	return a.runServeOptions(o)
}

// runServeOptions is the headless server loop shared by `serve`, `station
// --no-window`, and testable server paths.
func (a *App) runServeOptions(o serveOptions) error {
	ls, err := a.startLocalServer(o)
	if err != nil {
		return err
	}
	activateCh := make(chan struct{}, 1)

	a.printf("invc serve %s\n", a.Version)
	a.printf("  database  %s\n", a.St.Path())
	a.printf("  listening %s\n", ls.baseURL())
	if o.basePath != "" {
		a.printf("  base path %s (routes are under %s/api/v1/... and %s/scan)\n", o.basePath, o.basePath, o.basePath)
	} else {
		a.println("  routes    /api/v1/health  /api/v1/scan?code=...  /scan")
	}
	if o.token == "" {
		a.println("  token     none (loopback only; set --token before exposing to a network)")
	} else {
		a.println("  token     required for non-loopback API calls")
	}
	if o.requireKey {
		a.println("  require-key on (token required even from loopback, for proxies/tunnels)")
	}
	if o.openInternet {
		a.println("  WARNING   --open-to-internet is on: this station answers ANY address")
	}
	if o.accessLog {
		a.println("  access log JSON to stderr (--access-log / INVC_ACCESS_LOG=1)")
	}
	if !o.noUpdate {
		a.printf("  updates   interval %s", o.updateInterval)
		if o.exitOnUpdate {
			a.printf(" | exit-on-update (service manager restarts)")
		}
		if o.gitDir != "" {
			a.printf(" | git %s (%s/%s)", o.gitDir, o.gitRemote, o.gitBranch)
		}
		if o.inboxDir != "" {
			a.printf(" | inbox %s", o.inboxDir)
		}
		if o.token != "" {
			a.printf(" | push POST /api/v1/update")
		}
		a.println("")
	}
	a.println("  ctrl+c to stop")

	runCtx, stopUpdater := context.WithCancel(context.Background())
	defer stopUpdater()
	if !o.noUpdate {
		go a.updaterLoop(runCtx, ls.mgr, o, ls.wakeCh, activateCh, a.printf)
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	for {
		select {
		case err := <-ls.errCh:
			return err
		case <-sigCh:
			a.println("\nshutting down…")
			stopUpdater()
			return ls.shutdown()
		case <-activateCh:
			// A verified update is staged. Swap it in, stop this listener, and
			// start the new binary with the same arguments so the station keeps
			// serving without a manual restart.
			ok, err := ls.mgr.Activate()
			if err != nil || !ok {
				a.printf("update activation failed: %v (still serving current version)\n", err)
				continue
			}
			if o.exitOnUpdate {
				a.println("update activated - closing listener for the service manager to restart")
			} else {
				a.println("update activated - restarting invc serve")
			}
			stopUpdater()
			_ = ls.shutdown()
			if o.exitOnUpdate {
				// Service-manager mode: exit cleanly and let systemd/Task
				// Scheduler (Restart=always) start the new binary.
				return nil
			}
			return spawnSelf()
		}
	}
}

func spawnSelf() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start updated invc: %w", err)
	}
	return nil
}

func (a *App) updaterLoop(ctx context.Context, mgr *update.Manager, o serveOptions, wake, activate chan struct{}, logf func(string, ...any)) {
	if logf == nil {
		logf = a.printf
	}
	mgr.CleanupOld()
	check := func() {
		if o.gitDir != "" {
			if staged, msg, err := mgr.CheckGit(ctx, o.gitDir, o.gitRemote, o.gitBranch); err != nil {
				logf("update git: %v\n", err)
			} else if staged {
				logf("update git: %s\n", msg)
			}
		}
		if o.inboxDir != "" {
			if staged, msg, err := mgr.CheckInbox(ctx, o.inboxDir); err != nil {
				logf("update inbox: %v\n", err)
			} else if staged {
				logf("update inbox: %s\n", msg)
			}
		}
		if man, _, err := mgr.Pending(); err == nil && man != nil {
			select {
			case activate <- struct{}{}:
			default:
			}
		}
	}
	// Check immediately for a staged update from a previous run.
	check()
	t := time.NewTicker(o.updateInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			check()
		case <-wake:
			check()
		}
	}
}
