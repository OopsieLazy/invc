package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// GitVersion is the version label stamped into a binary built from git.
func GitVersion(rev string) string {
	rev = strings.TrimSpace(rev)
	if len(rev) > 12 {
		rev = rev[:12]
	}
	return "git-" + rev
}

// CheckGit pulls a fast-forward update from a git remote, rebuilds the binary,
// and stages it. It refuses to merge over local uncommitted changes.
//
// If HEAD already matches the remote but the running binary or pending update is
// not that revision (for example the previous build failed), it rebuilds.
func (m *Manager) CheckGit(ctx context.Context, dir, remote, branch string) (bool, string, error) {
	if strings.TrimSpace(dir) == "" {
		return false, "", nil
	}
	if remote == "" {
		remote = "origin"
	}
	if branch == "" {
		branch = "main"
	}
	// Reject option-looking or whitespace-containing git arguments so flags cannot
	// smuggle extra git options through the updater configuration.
	badGitArg := func(s string) bool {
		return s == "" || strings.HasPrefix(s, "-") || strings.ContainsAny(s, " \t\r\n")
	}
	if badGitArg(remote) || badGitArg(branch) {
		return false, "", errors.New("git remote/branch must be plain names (no leading '-', no whitespace)")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return false, "", err
	}
	if st, err := os.Stat(filepath.Join(abs, ".git")); err != nil || !st.IsDir() {
		return false, "", fmt.Errorf("%s is not a git working tree", abs)
	}
	run := m.RunGit
	if run == nil {
		run = defaultGit
	}
	localRev, err := run(ctx, abs, "rev-parse", "HEAD")
	if err != nil {
		return false, "", fmt.Errorf("read local revision: %w", err)
	}
	localRev = strings.TrimSpace(localRev)
	if _, err := run(ctx, abs, "fetch", "--quiet", remote, branch); err != nil {
		return false, "", fmt.Errorf("git fetch: %w", err)
	}
	remoteRev, err := run(ctx, abs, "rev-parse", "FETCH_HEAD")
	if err != nil {
		return false, "", fmt.Errorf("read fetched revision: %w", err)
	}
	remoteRev = strings.TrimSpace(remoteRev)
	if remoteRev == "" {
		return false, "", errors.New("fetched revision was empty")
	}
	targetVersion := GitVersion(remoteRev)

	pending, _, _ := m.Pending()
	haveTarget := m.Version == targetVersion || (pending != nil && pending.Version == targetVersion)

	needMerge := localRev != remoteRev
	if !needMerge && haveTarget {
		return false, "already at " + targetVersion, nil
	}
	// Require a clean working tree whenever we are about to merge OR build from
	// the checkout. Checking only before a merge would let a previous failed build
	// run against leftover/untracked local edits on the next retry.
	status, err := run(ctx, abs, "status", "--porcelain")
	if err != nil {
		return false, "", fmt.Errorf("git status: %w", err)
	}
	if strings.TrimSpace(status) != "" {
		return false, "", errors.New("working tree has local changes; refusing to merge or build an update over them")
	}
	if needMerge {
		if _, err := run(ctx, abs, "merge", "--ff-only", "FETCH_HEAD"); err != nil {
			return false, "", fmt.Errorf("git merge --ff-only: %w", err)
		}
	}

	build := m.BuildFunc
	if build == nil {
		build = defaultBuild
	}
	tmpDir, err := os.MkdirTemp("", "invc-build-*")
	if err != nil {
		return false, "", err
	}
	defer os.RemoveAll(tmpDir)
	outName := "invc"
	if strings.HasSuffix(strings.ToLower(m.ExePath), ".exe") {
		outName += ".exe"
	} else if isWindows() {
		outName += ".exe"
	}
	outPath := filepath.Join(tmpDir, outName)
	if err := build(ctx, abs, targetVersion, outPath); err != nil {
		return false, "", fmt.Errorf("build %s: %w", targetVersion, err)
	}
	if _, err := m.StageFile(outPath, targetVersion, "git:"+remoteRev); err != nil {
		return false, "", err
	}
	return true, "staged " + targetVersion, nil
}

func defaultGit(ctx context.Context, dir string, args ...string) (string, error) {
	all := append([]string{"-C", dir}, args...)
	cmd := exec.CommandContext(ctx, "git", all...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

func defaultBuild(ctx context.Context, dir, version, outPath string) error {
	cmd := exec.CommandContext(ctx, "go", "build",
		"-ldflags", "-X main.version="+version,
		"-o", outPath, "./cmd/invc")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func isWindows() bool { return filepath.Separator == '\\' }

// InboxManifest is the JSON an external system drops into the update inbox
// folder next to the binary it wants to push.
type InboxManifest struct {
	Version string `json:"version"`
	Binary  string `json:"binary"`
	SHA256  string `json:"sha256"`
}

// CheckInbox scans a drop folder for *.json manifests, verifies/stages each
// referenced binary, and moves processed manifests aside. It is the file-based
// alternative when the external system cannot make an authenticated HTTP push.
func (m *Manager) CheckInbox(ctx context.Context, dir string) (bool, string, error) {
	if strings.TrimSpace(dir) == "" {
		return false, "", nil
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	stagedAny := false
	var last string
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(strings.ToLower(ent.Name()), ".json") {
			continue
		}
		if err := ctx.Err(); err != nil {
			return stagedAny, last, err
		}
		manifestPath := filepath.Join(dir, ent.Name())
		data, err := os.ReadFile(manifestPath)
		if err != nil {
			continue
		}
		var im InboxManifest
		if err := json.Unmarshal(data, &im); err != nil {
			continue
		}
		if im.Binary == "" || filepath.Base(im.Binary) != im.Binary || !ValidVersion(im.Version) {
			continue
		}
		binPath := filepath.Join(dir, im.Binary)
		sum, err := fileHash(binPath)
		if err != nil {
			continue
		}
		if im.SHA256 != "" && !strings.EqualFold(sum, im.SHA256) {
			last = "rejected " + im.Binary + ": checksum mismatch"
			_ = os.Rename(manifestPath, manifestPath+".rejected")
			continue
		}
		man, err := m.StageFile(binPath, im.Version, "inbox:"+ent.Name())
		if err != nil {
			last = err.Error()
			_ = os.Rename(manifestPath, manifestPath+".rejected")
			continue
		}
		last = "staged " + man.Version
		stagedAny = true
		_ = os.Rename(manifestPath, manifestPath+".done")
	}
	return stagedAny, last, nil
}
