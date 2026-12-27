package cli

import (
	"context"
	"errors"
	"fmt"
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
}

func parseServeOptions(args []string, fallbackToken string) (serveOptions, error) {
	o := serveOptions{
		addr: "127.0.0.1:8139", port: 8139, basePath: "", token: fallbackToken,
		gitRemote: "origin", gitBranch: "main", updateInterval: 5 * time.Minute,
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
		case "--no-update", "-no-update":
			o.noUpdate = true
		case "--exit-on-update", "-exit-on-update":
			o.exitOnUpdate = true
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

func (a *App) cmdServe(args []string) error {
	o, err := parseServeOptions(args, a.Cfg.Token)
	if err != nil {
		return err
	}
	// The local HTTP server always owns a SQLite file on this machine. Main
	// forces a local store for `serve`; guard against a mis-wired remote store.
	if strings.HasPrefix(a.St.Path(), "http://") || strings.HasPrefix(a.St.Path(), "https://") {
		return errors.New("serve needs a local database (unset config server first)")
	}

	mgr := update.New(a.DataDir, executablePath(), a.Version)
	activateCh := make(chan struct{}, 1)
	wakeCh := make(chan struct{}, 1)

	srv := server.New(a.St)
	srv.Token = o.token
	srv.RequireKey = o.requireKey
	srv.OpenToInternet = o.openInternet
	srv.BasePath = o.basePath
	srv.Version = a.Version
	if !o.noUpdate {
		srv.UpdateMgr = mgr
		srv.OnUpdateReady = wakeCh
	}

	muxHandler := srv.Handler()
	httpSrv := &http.Server{
		Handler:           muxHandler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	ln, err := net.Listen("tcp", o.addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w (is another copy already running?)", o.addr, err)
	}

	scheme := "http"
	if o.certFile != "" {
		scheme = "https"
	}
	baseForURL := o.basePath
	if baseForURL == "" {
		baseForURL = "/"
	}
	a.printf("invc serve %s\n", a.Version)
	a.printf("  database  %s\n", a.St.Path())
	a.printf("  listening %s://%s%s\n", scheme, o.addr, baseForURL)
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
	if !o.noUpdate {
		a.printf("  updates   interval %s", o.updateInterval)
		if o.exitOnUpdate {
			a.printf(" · exit-on-update (service manager restarts)")
		}
		if o.gitDir != "" {
			a.printf(" · git %s (%s/%s)", o.gitDir, o.gitRemote, o.gitBranch)
		}
		if o.inboxDir != "" {
			a.printf(" · inbox %s", o.inboxDir)
		}
		if o.token != "" {
			a.printf(" · push POST /api/v1/update")
		}
		a.println("")
	}
	a.println("  ctrl+c to stop")

	errCh := make(chan error, 1)
	go func() {
		var serveErr error
		if o.certFile != "" {
			serveErr = httpSrv.ServeTLS(ln, o.certFile, o.keyFile)
		} else {
			serveErr = httpSrv.Serve(ln)
		}
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
	}()

	runCtx, stopUpdater := context.WithCancel(context.Background())
	defer stopUpdater()
	if !o.noUpdate {
		go a.updaterLoop(runCtx, mgr, o, wakeCh, activateCh)
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	for {
		select {
		case err := <-errCh:
			return err
		case <-sigCh:
			a.println("\nshutting down…")
			stopUpdater()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			return httpSrv.Shutdown(ctx)
		case <-activateCh:
			// A verified update is staged. Swap it in, stop this listener, and
			// start the new binary with the same arguments so the station keeps
			// serving without a manual restart.
			ok, err := mgr.Activate()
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
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			_ = httpSrv.Shutdown(ctx)
			cancel()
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

func (a *App) updaterLoop(ctx context.Context, mgr *update.Manager, o serveOptions, wake, activate chan struct{}) {
	mgr.CleanupOld()
	check := func() {
		if o.gitDir != "" {
			if staged, msg, err := mgr.CheckGit(ctx, o.gitDir, o.gitRemote, o.gitBranch); err != nil {
				a.printf("update git: %v\n", err)
			} else if staged {
				a.printf("update git: %s\n", msg)
			}
		}
		if o.inboxDir != "" {
			if staged, msg, err := mgr.CheckInbox(ctx, o.inboxDir); err != nil {
				a.printf("update inbox: %v\n", err)
			} else if staged {
				a.printf("update inbox: %s\n", msg)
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
