package cli

import (
	"strings"
	"testing"
	"time"
)

func TestParseServeOptions(t *testing.T) {
	o, err := parseServeOptions(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if o.addr != "127.0.0.1:8139" || o.basePath != "" || o.token != "" || o.exitOnUpdate ||
		o.updateInterval != 5*time.Minute || o.noUpdate {
		t.Fatalf("default options = %+v", o)
	}

	o, err = parseServeOptions([]string{
		"--addr", "127.0.0.1:9000", "--port", "9001", "--base-path", "/invc/",
		"--token", "0123456789abcdef", "--exit-on-update", "--update-interval", "1s",
		"--git-dir", "/srv/invc", "--inbox", "/srv/inbox",
		"--backup-dir", "/srv/backups", "--backup-interval", "2h", "--backup-keep", "5",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if o.addr != "127.0.0.1:9001" || o.basePath != "/invc" || o.token != "0123456789abcdef" ||
		!o.exitOnUpdate || o.updateInterval != time.Second || o.gitDir != "/srv/invc" || o.inboxDir != "/srv/inbox" ||
		o.backupDir != "/srv/backups" || o.backupInterval != 2*time.Hour || o.backupKeep != 5 {
		t.Fatalf("parsed options = %+v", o)
	}
	if _, err := parseServeOptions([]string{"--backup-dir", "/tmp/b", "--backup-keep", "0"}, ""); err == nil {
		t.Fatal("backup-keep 0 should error")
	}
	if _, err := parseServeOptions([]string{"--backup-dir", "/tmp/b", "--backup-interval", "10ms"}, ""); err == nil {
		t.Fatal("backup-interval below 1s should error")
	}

	// token fallback comes from client config/env
	o, err = parseServeOptions(nil, "fallback-token-123456")
	if err != nil || o.token != "fallback-token-123456" {
		t.Fatalf("fallback token options = %+v err=%v", o, err)
	}

	// non-loopback binds require a token; known loopback names do not
	if _, err := parseServeOptions([]string{"--addr", "0.0.0.0:8139"}, ""); err == nil || !strings.Contains(err.Error(), "token") {
		t.Fatalf("0.0.0.0 without token err=%v", err)
	}
	if _, err := parseServeOptions([]string{"--lan"}, ""); err == nil || !strings.Contains(err.Error(), "token") {
		t.Fatalf("--lan without token err=%v", err)
	}
	if _, err := parseServeOptions([]string{"--addr", "0.0.0.0:8139", "--token", "0123456789abcdef"}, ""); err != nil {
		t.Fatalf("0.0.0.0 with token err=%v", err)
	}
	if o, err := parseServeOptions([]string{"--addr", "localhost:9000"}, ""); err != nil || o.addr != "localhost:9000" {
		t.Fatalf("localhost loopback options = %+v err=%v", o, err)
	}
	if o, err := parseServeOptions([]string{"--addr", "[::1]:9000"}, ""); err != nil || o.addr != "[::1]:9000" {
		t.Fatalf("ipv6 loopback options = %+v err=%v", o, err)
	}
	if _, err := parseServeOptions([]string{"--require-key"}, ""); err == nil {
		t.Fatal("--require-key without token should error")
	}
	if _, err := parseServeOptions([]string{"--cert", "a.crt"}, ""); err == nil {
		t.Fatal("--cert without --key should error")
	}
	if _, err := parseServeOptions([]string{"--base-path", "invc"}, ""); err == nil {
		t.Fatal("base path without leading slash should error")
	}
	if _, err := parseServeOptions([]string{"--update-interval", "1ms"}, ""); err == nil {
		t.Fatal("update interval below 100ms should error")
	}
	if _, err := parseServeOptions([]string{"--unknown"}, ""); err == nil {
		t.Fatal("unknown option should error")
	}
}

func TestParseServeOptionsGitEnv(t *testing.T) {
	t.Setenv("INVC_GIT_DIR", "/home/shop/.config/invc/src")
	t.Setenv("INVC_GIT_REMOTE", "upstream")
	t.Setenv("INVC_GIT_BRANCH", "release")
	o, err := parseServeOptions(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if o.gitDir != "/home/shop/.config/invc/src" || o.gitRemote != "upstream" || o.gitBranch != "release" {
		t.Fatalf("git env options = %+v", o)
	}
	// Explicit flags override the environment for one-off commands.
	o, err = parseServeOptions([]string{"--git-dir", "/srv/repo", "--git-branch", "main"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if o.gitDir != "/srv/repo" || o.gitBranch != "main" || o.gitRemote != "upstream" {
		t.Fatalf("flag override options = %+v", o)
	}
	t.Setenv("INVC_GIT_REMOTE", "")
	t.Setenv("INVC_GIT_BRANCH", "")
	o, err = parseServeOptions(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if o.gitRemote != "origin" || o.gitBranch != "main" {
		t.Fatalf("git env defaults = %+v", o)
	}
}
