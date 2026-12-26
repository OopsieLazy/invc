package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func fakeValidator(t *testing.T) func(path, version string) error {
	t.Helper()
	return func(path, version string) error {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if string(data) != "payload-"+version {
			return errors.New("wrong payload")
		}
		return nil
	}
}

func TestStageVerifyActivateAndRollback(t *testing.T) {
	dataDir := t.TempDir()
	exe := filepath.Join(t.TempDir(), "invc.exe")
	if err := os.WriteFile(exe, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	mgr := New(dataDir, exe, "v1")
	mgr.Validate = fakeValidator(t)

	// invalid versions and rejected binaries never become pending
	if _, err := mgr.StageReader(strings.NewReader("payload-bad"), "bad version!", "test"); err == nil {
		t.Fatal("invalid version should fail")
	}
	if _, err := mgr.StageReader(strings.NewReader("not-the-payload"), "v2", "test"); err == nil {
		t.Fatal("validator rejection should fail")
	}
	if man, _, err := mgr.Pending(); err != nil || man != nil {
		t.Fatalf("rejected stage left pending=%+v err=%v", man, err)
	}

	man, err := mgr.StageReader(strings.NewReader("payload-v2"), "v2", "push:test")
	if err != nil {
		t.Fatal(err)
	}
	wantSum := sha256.Sum256([]byte("payload-v2"))
	if man.Version != "v2" || man.SHA256 != hex.EncodeToString(wantSum[:]) || man.Source != "push:test" {
		t.Fatalf("manifest = %+v", man)
	}
	pendingMan, pendingBin, err := mgr.Pending()
	if err != nil || pendingMan == nil || pendingMan.Version != "v2" {
		t.Fatalf("pending = %+v path=%s err=%v", pendingMan, pendingBin, err)
	}
	if _, err := os.Stat(pendingBin); err != nil {
		t.Fatalf("pending binary missing: %v", err)
	}

	// Tampering with the staged binary is caught at activation; current binary
	// must remain untouched.
	if err := os.WriteFile(pendingBin, []byte("tampered-v2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if ok, err := mgr.Activate(); err == nil || ok {
		t.Fatalf("tampered activate ok=%v err=%v", ok, err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "old-binary" {
		t.Fatalf("tampered activate replaced current binary: %q", got)
	}

	// Re-stage cleanly and activate.
	if _, err := mgr.StageReader(strings.NewReader("payload-v2"), "v2", "test"); err != nil {
		t.Fatal(err)
	}
	ok, err := mgr.Activate()
	if err != nil || !ok {
		t.Fatalf("activate ok=%v err=%v", ok, err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "payload-v2" {
		t.Fatalf("activated exe = %q", got)
	}
	if old, err := os.ReadFile(exe + ".old"); err != nil || string(old) != "old-binary" {
		t.Fatalf("old binary backup = %q err=%v", old, err)
	}
	if man, _, err := mgr.Pending(); err != nil || man != nil {
		t.Fatalf("pending after activate = %+v err=%v", man, err)
	}
	mgr.CleanupOld()
	if _, err := os.Stat(exe + ".old"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old binary should be cleaned: %v", err)
	}
	// Activating again is a no-op.
	if ok, err := mgr.Activate(); err != nil || ok {
		t.Fatalf("second activate ok=%v err=%v", ok, err)
	}
}

func TestCheckInbox(t *testing.T) {
	inbox := t.TempDir()
	payload := "payload-v2"
	writeInbox := func(version, binary, body, sha string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(inbox, binary), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		m := InboxManifest{Version: version, Binary: binary, SHA256: sha}
		data, _ := json.Marshal(m)
		if err := os.WriteFile(filepath.Join(inbox, version+".json"), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	sum := sha256.Sum256([]byte(payload))
	writeInbox("v2", "invc-v2.bin", payload, hex.EncodeToString(sum[:]))
	writeInbox("v3", "invc-v3.bin", "tampered", strings.Repeat("0", 64))

	mgr := New(t.TempDir(), filepath.Join(t.TempDir(), "invc.exe"), "v1")
	mgr.Validate = fakeValidator(t)
	staged, _, err := mgr.CheckInbox(context.Background(), inbox)
	if err != nil || !staged {
		t.Fatalf("CheckInbox staged=%v err=%v", staged, err)
	}
	if man, _, _ := mgr.Pending(); man == nil || man.Version != "v2" {
		t.Fatalf("pending = %+v", man)
	}
	if _, err := os.Stat(filepath.Join(inbox, "v2.json.done")); err != nil {
		t.Fatalf("processed manifest not marked done: %v", err)
	}
	if _, err := os.Stat(filepath.Join(inbox, "v3.json.rejected")); err != nil {
		t.Fatalf("bad checksum manifest not marked rejected: %v", err)
	}
}

func TestCheckGitRealRepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	remote := filepath.Join(root, "remote.git")
	seed := filepath.Join(root, "seed")
	worker := filepath.Join(root, "worker")
	run := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		if dir != "" {
			cmd = exec.Command("git", append([]string{"-C", dir}, args...)...)
		}
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v in %s: %v: %s", args, dir, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("", "init", "--bare", remote)
	run(remote, "symbolic-ref", "HEAD", "refs/heads/main")
	run("", "init", "-b", "main", seed)
	run(seed, "remote", "add", "origin", remote)
	if err := os.WriteFile(filepath.Join(seed, "VERSION"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(seed, "add", ".")
	run(seed, "commit", "-m", "v1")
	run(seed, "push", "-u", "origin", "main")
	run("", "clone", remote, worker)

	// A second commit lands on the remote.
	if err := os.WriteFile(filepath.Join(seed, "VERSION"), []byte("v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(seed, "add", ".")
	run(seed, "commit", "-m", "v2")
	run(seed, "push", "origin", "main")
	remoteRev := run(seed, "rev-parse", "HEAD")

	dataDir := t.TempDir()
	mgr := New(dataDir, filepath.Join(t.TempDir(), "invc.exe"), "v1")
	mgr.Validate = func(path, version string) error {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if string(data) != "built-"+version {
			return errors.New("wrong built payload")
		}
		return nil
	}
	var builtVersion string
	mgr.BuildFunc = func(_ context.Context, _ string, version, outPath string) error {
		builtVersion = version
		return os.WriteFile(outPath, []byte("built-"+version), 0o755)
	}
	staged, msg, err := mgr.CheckGit(context.Background(), worker, "origin", "main")
	if err != nil || !staged {
		t.Fatalf("CheckGit staged=%v msg=%q err=%v", staged, msg, err)
	}
	wantVersion := GitVersion(remoteRev)
	if builtVersion != wantVersion {
		t.Fatalf("built version = %q, want %q", builtVersion, wantVersion)
	}
	if run(worker, "rev-parse", "HEAD") != remoteRev {
		t.Fatal("worker HEAD did not fast-forward to remote")
	}
	man, _, err := mgr.Pending()
	if err != nil || man == nil || man.Version != wantVersion || man.Source != "git:"+remoteRev {
		t.Fatalf("pending manifest = %+v err=%v", man, err)
	}
	// Second check is a no-op (already at target version).
	staged, msg, err = mgr.CheckGit(context.Background(), worker, "origin", "main")
	if err != nil || staged || !strings.Contains(msg, "already at") {
		t.Fatalf("second CheckGit staged=%v msg=%q err=%v", staged, msg, err)
	}
	// Dirty working tree refuses to merge a new remote commit.
	if err := os.WriteFile(filepath.Join(seed, "VERSION"), []byte("v3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(seed, "add", ".")
	run(seed, "commit", "-m", "v3")
	run(seed, "push", "origin", "main")
	if err := os.WriteFile(filepath.Join(worker, "LOCAL"), []byte("uncommitted"), 0o644); err != nil {
		t.Fatal(err)
	}
	if staged, _, err := mgr.CheckGit(context.Background(), worker, "origin", "main"); err == nil || staged ||
		!strings.Contains(err.Error(), "local changes") {
		t.Fatalf("dirty CheckGit staged=%v err=%v", staged, err)
	}
}

func TestCheckGitRefusesDirtyTreeBeforeRebuildAndBadArgs(t *testing.T) {
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	mgr := New(t.TempDir(), filepath.Join(t.TempDir(), "invc.exe"), "v1")
	mgr.RunGit = func(_ context.Context, _ string, args ...string) (string, error) {
		switch strings.Join(args, " ") {
		case "rev-parse HEAD":
			return "aaaaaaaaaaaa", nil
		case "fetch --quiet origin main":
			return "", nil
		case "rev-parse FETCH_HEAD":
			return "aaaaaaaaaaaa", nil
		case "status --porcelain":
			return " M local-edit.go", nil
		}
		return "", errors.New("unexpected git " + strings.Join(args, " "))
	}
	buildCalled := false
	mgr.BuildFunc = func(_ context.Context, _ string, version, outPath string) error {
		buildCalled = true
		return os.WriteFile(outPath, []byte("built-"+version), 0o755)
	}
	mgr.Validate = func(path, version string) error {
		data, _ := os.ReadFile(path)
		if string(data) != "built-"+version {
			return errors.New("bad build")
		}
		return nil
	}
	// HEAD matches FETCH_HEAD and no target is staged, so this is the retry/build
	// path; a dirty tree must refuse before building.
	staged, _, err := mgr.CheckGit(context.Background(), repo, "origin", "main")
	if err == nil || staged || !strings.Contains(err.Error(), "local changes") {
		t.Fatalf("dirty rebuild staged=%v err=%v", staged, err)
	}
	if buildCalled {
		t.Fatal("BuildFunc ran on a dirty working tree")
	}
	// Option-looking or whitespace-containing git arguments are rejected.
	for _, pair := range [][2]string{
		{"--upload-pack=evil", "main"},
		{"origin", "--upload-pack=evil"},
		{"origin", "main branch"},
	} {
		if staged, _, err := mgr.CheckGit(context.Background(), repo, pair[0], pair[1]); err == nil || staged {
			t.Errorf("CheckGit(%q,%q) should be rejected, staged=%v err=%v", pair[0], pair[1], staged, err)
		}
	}
}

func TestCheckGitRetriesAfterBuildFailure(t *testing.T) {
	head := "aaaaaaaaaaaa"
	const remoteRev = "bbbbbbbbbbbbbbbb"
	mgr := New(t.TempDir(), filepath.Join(t.TempDir(), "invc.exe"), "v1")
	mgr.RunGit = func(_ context.Context, _ string, args ...string) (string, error) {
		switch strings.Join(args, " ") {
		case "rev-parse HEAD":
			return head, nil
		case "fetch --quiet origin main":
			return "", nil
		case "rev-parse FETCH_HEAD":
			return remoteRev, nil
		case "status --porcelain":
			return "", nil
		case "merge --ff-only FETCH_HEAD":
			head = remoteRev
			return "", nil
		}
		return "", errors.New("unexpected git " + strings.Join(args, " "))
	}
	mgr.Validate = func(path, version string) error {
		data, _ := os.ReadFile(path)
		if string(data) != "built-"+version {
			return errors.New("bad build")
		}
		return nil
	}
	fail := true
	mgr.BuildFunc = func(_ context.Context, _ string, version, outPath string) error {
		if fail {
			return errors.New("compiler exploded")
		}
		return os.WriteFile(outPath, []byte("built-"+version), 0o755)
	}
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if staged, _, err := mgr.CheckGit(context.Background(), repo, "origin", "main"); err == nil || staged {
		t.Fatalf("build failure should surface: staged=%v err=%v", staged, err)
	}
	if man, _, _ := mgr.Pending(); man != nil {
		t.Fatal("failed build must not stage anything")
	}
	fail = false
	head = "aaaaaaaaaaaa"
	staged, msg, err := mgr.CheckGit(context.Background(), repo, "origin", "main")
	man, _, pendingErr := mgr.Pending()
	if err != nil || !staged || pendingErr != nil || man == nil || man.Version != GitVersion(remoteRev) {
		t.Fatalf("retry after build failure staged=%v msg=%q err=%v pending=%+v", staged, msg, err, man)
	}
}
