package cli

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"invc/internal/config"
	"invc/internal/server"
	"invc/internal/update"
)

// resolveScanCode shares the server's scanner decoder so CLI and phone agree on
// exactly what a code means.
func resolveScanCode(a *App, code string) (server.ScanResult, error) {
	return server.ResolveCode(a.ctx(), a.St, code)
}

func (a *App) cmdConfig(args []string) error {
	if len(args) == 0 || strings.EqualFold(args[0], "show") {
		mode := "local database"
		if a.Cfg.ServerURL != "" {
			mode = a.Cfg.ServerURL
		}
		token := "not set"
		if a.Cfg.Token != "" {
			token = "set (" + strconv.Itoa(len(a.Cfg.Token)) + " chars)"
		}
		who := a.Cfg.Operator
		if who == "" {
			who = "not set"
		}
		a.printf("store     %s\n", mode)
		a.printf("token     %s\n", token)
		a.printf("who       %s\n", who)
		a.printf("db        %s\n", a.Cfg.DBPath)
		a.printf("config    %s\n", config.Path())
		a.printf("data dir  %s\n", a.DataDir)
		return nil
	}
	switch strings.ToLower(args[0]) {
	case "server":
		if len(args) < 2 {
			return errors.New("usage: config server <http(s)://host[:port][/prefix] | ->")
		}
		raw := strings.Join(args[1:], " ")
		if raw == "-" || raw == "local" {
			raw = ""
		}
		normalized, err := config.ValidateServerURL(raw)
		if err != nil {
			return err
		}
		a.Cfg.ServerURL = normalized
		if err := config.Save(a.Cfg); err != nil {
			return err
		}
		if normalized == "" {
			a.println("config: using the local database again")
		} else {
			a.printf("config: server set to %s (next invc command uses it)\n", normalized)
		}
		return nil
	case "token":
		if len(args) != 2 {
			return errors.New("usage: config token <secret | ->")
		}
		tok := strings.TrimSpace(args[1])
		if tok == "-" {
			tok = ""
		}
		if strings.ContainsAny(tok, " \t\r\n\x00") {
			return errors.New("token cannot contain whitespace or control characters")
		}
		a.Cfg.Token = tok
		if err := config.Save(a.Cfg); err != nil {
			return err
		}
		if tok == "" {
			a.println("config: token cleared")
		} else if len(tok) < 16 {
			a.println("config: token saved (warning: shorter than 16 characters; use a long random value)")
		} else {
			a.println("config: token saved")
		}
		return nil
	case "as", "who", "operator":
		return a.cmdWho(args[1:])
	case "db":
		if len(args) != 2 {
			return errors.New("usage: config db <path | ->")
		}
		p := args[1]
		if p == "-" {
			p = ""
		}
		a.Cfg.DBPath = p
		if err := config.Save(a.Cfg); err != nil {
			return err
		}
		if p == "" {
			a.printf("config: database reset to default %s (next invc command)\n", config.DefaultDBPath())
		} else {
			a.printf("config: database set to %s (next invc command)\n", p)
		}
		return nil
	case "path":
		a.println(config.Path())
		return nil
	}
	return errors.New("usage: config [show] · config server <url|-> · config token <secret|-> · config as <name|-> · config db <path|->")
}

func executablePath() string {
	if p, err := os.Executable(); err == nil {
		return p
	}
	return os.Args[0]
}

func (a *App) cmdUpdate(args []string) error {
	if len(args) == 0 || strings.EqualFold(args[0], "status") {
		mgr := update.New(a.DataDir, executablePath(), a.Version)
		a.printf("version  %s\n", a.Version)
		man, _, err := mgr.Pending()
		if err != nil {
			return err
		}
		if man == nil {
			a.println("pending  none")
		} else {
			a.printf("pending  %s  source %s  sha256 %s  staged %s\n",
				man.Version, man.Source, man.SHA256, fmtTime(man.StagedAt))
		}
		a.printf("staged   %s\n", mgr.StageDir)
		return nil
	}
	sub := strings.ToLower(args[0])
	rest := args[1:]
	mgr := update.New(a.DataDir, executablePath(), a.Version)
	ctx := a.ctx()
	switch sub {
	case "check":
		gitDir, rest, _, err := takeFlag(rest, "git")
		if err != nil {
			return err
		}
		remote, rest, _, err := takeFlag(rest, "remote")
		if err != nil {
			return err
		}
		branch, rest, _, err := takeFlag(rest, "branch")
		if err != nil {
			return err
		}
		inbox, _, _, err := takeFlag(rest, "inbox")
		if err != nil {
			return err
		}
		if gitDir == "" && inbox == "" {
			if v, _ := a.St.Meta(ctx, "update.gitDir"); v != "" {
				gitDir = v
			}
			if remote == "" {
				remote, _ = a.St.Meta(ctx, "update.gitRemote")
			}
			if branch == "" {
				branch, _ = a.St.Meta(ctx, "update.gitBranch")
			}
			if v, _ := a.St.Meta(ctx, "update.inbox"); inbox == "" && v != "" {
				inbox = v
			}
		}
		if gitDir == "" && inbox == "" {
			return errors.New("nothing configured: use `update check --git <dir>` or set meta update.gitDir")
		}
		did := false
		if gitDir != "" {
			staged, msg, err := mgr.CheckGit(ctx, gitDir, remote, branch)
			if err != nil {
				return err
			}
			if staged {
				did = true
			}
			a.printf("git: %s\n", msg)
		}
		if inbox != "" {
			staged, msg, err := mgr.CheckInbox(ctx, inbox)
			if err != nil {
				return err
			}
			if staged {
				did = true
			}
			a.printf("inbox: %s\n", msg)
		}
		if did {
			a.println("update staged — run `update apply` or restart `serve` to activate")
		}
		return nil
	case "stage":
		if len(rest) != 1 {
			return errors.New("usage: update stage <binary> --version <version>")
		}
		ver, rest2, _, err := takeFlag(rest, "version")
		if err != nil || ver == "" {
			return errors.New("usage: update stage <binary> --version <version>")
		}
		_ = rest2
		man, err := mgr.StageFile(rest[0], ver, "manual")
		if err != nil {
			return err
		}
		a.printf("staged %s sha256 %s\n", man.Version, man.SHA256)
		return nil
	case "apply":
		ok, err := mgr.Activate()
		if err != nil {
			return err
		}
		if !ok {
			a.println("nothing staged")
			return nil
		}
		a.println("update activated — restart invc (or serve already restarts itself)")
		return nil
	case "inbox":
		if len(rest) != 1 {
			return errors.New("usage: update inbox <dir>")
		}
		staged, msg, err := mgr.CheckInbox(ctx, rest[0])
		if err != nil {
			return err
		}
		_ = staged
		a.printf("inbox: %s\n", msg)
		return nil
	}
	return errors.New("usage: update [status|check|stage|apply|inbox]")
}

func (a *App) cmdPushUpdate(args []string) error {
	to, rest, _, err := takeFlag(args, "to")
	if err != nil {
		return err
	}
	version, rest, _, err := takeFlag(rest, "version")
	if err != nil {
		return err
	}
	token, rest, _, err := takeFlag(rest, "token")
	if err != nil {
		return err
	}
	if token == "" {
		token = a.Cfg.Token
	}
	if to == "" || version == "" || len(rest) != 1 {
		return errors.New("usage: push-update <file> --to <http(s)://server[:port][/prefix]> --version <version> [--token T]")
	}
	if token == "" {
		return errors.New("a token is required to push an update (server must be started with -token)")
	}
	to, err = config.ValidateServerURL(to)
	if err != nil {
		return err
	}
	path := rest[0]
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	sum, err := hashReader(f)
	if err != nil {
		return err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, to+"/api/v1/update", f)
	if err != nil {
		return err
	}
	req.ContentLength = fi.Size()
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-Invc-Version", version)
	req.Header.Set("X-Invc-Sha256", sum)
	req.Header.Set("X-INVC-Token", token)
	req.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("server rejected update (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	a.printf("pushed %s: %s\n", version, strings.TrimSpace(string(body)))
	return nil
}

// hashReader is sha256 over a reader, hex encoded.
func hashReader(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

var _ = context.Background
