// Package update stages, verifies, and atomically activates new invc binaries.
//
// Two sources are supported: a git checkout (fetch/ff-only merge + rebuild) and
// an externally pushed binary (authenticated HTTP endpoint or inbox drop). Both
// land in the same staged "pending" folder, are checksum-verified, and are tested
// by running `version` before the current executable is replaced. Activation is
// deliberate: rename the running binary aside (allowed on Windows and Unix), move
// the verified binary into place, and roll back the rename if anything fails.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Manifest describes one verified staged binary.
type Manifest struct {
	Version  string `json:"version"`
	SHA256   string `json:"sha256"`
	Source   string `json:"source"`
	StagedAt int64  `json:"stagedAt"`
	Binary   string `json:"binary"`
}

// Manager owns the stage directory and the running executable path.
type Manager struct {
	ExePath   string
	StageDir  string
	Version   string
	Now       func() time.Time
	Validate  func(path, version string) error
	BuildFunc func(ctx context.Context, dir, version, outPath string) error
	RunGit    func(ctx context.Context, dir string, args ...string) (string, error)
}

// New builds a Manager rooted at dataDir/updates.
func New(dataDir, exePath, currentVersion string) *Manager {
	return &Manager{
		ExePath:  exePath,
		StageDir: filepath.Join(dataDir, "updates"),
		Version:  currentVersion,
		Now:      time.Now,
		Validate: ValidateBinary,
	}
}

// PendingDir is where a verified update waits for activation.
func (m *Manager) PendingDir() string { return filepath.Join(m.StageDir, "pending") }

// ManifestPath is the pending manifest location.
func (m *Manager) ManifestPath() string { return filepath.Join(m.PendingDir(), "manifest.json") }

// Pending returns the pending manifest and binary path, or (nil, "", nil) when
// nothing is staged.
func (m *Manager) Pending() (*Manifest, string, error) {
	data, err := os.ReadFile(m.ManifestPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("read pending manifest: %w", err)
	}
	var man Manifest
	if err := json.Unmarshal(data, &man); err != nil {
		return nil, "", fmt.Errorf("pending manifest is invalid: %w", err)
	}
	if man.Binary == "" || filepath.Base(man.Binary) != man.Binary {
		return nil, "", errors.New("pending manifest has an unsafe binary name")
	}
	path := filepath.Join(m.PendingDir(), man.Binary)
	if _, err := os.Stat(path); err != nil {
		return nil, "", fmt.Errorf("pending binary is missing: %w", err)
	}
	return &man, path, nil
}

// ValidVersion keeps version strings usable in manifests and filenames.
func ValidVersion(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" || len(v) > 64 {
		return false
	}
	for _, r := range v {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' || r == '+' {
			continue
		}
		return false
	}
	return true
}

// StageFile copies a candidate binary into the pending folder, verifies its
// SHA-256 and that it answers `version` with the claimed version, then publishes
// the manifest.
func (m *Manager) StageFile(src, version, source string) (Manifest, error) {
	f, err := os.Open(src)
	if err != nil {
		return Manifest{}, fmt.Errorf("open update binary: %w", err)
	}
	defer f.Close()
	return m.StageReader(f, version, source)
}

// StageReader is StageFile for an upload stream.
func (m *Manager) StageReader(r io.Reader, version, source string) (Manifest, error) {
	version = strings.TrimSpace(version)
	if !ValidVersion(version) {
		return Manifest{}, errors.New("version must be 1-64 letters, digits, or . _ + -")
	}
	// Create a temp directory beside pending, then swap it in only after every
	// check passed. A half-uploaded binary can never become the pending update.
	root := filepath.Join(m.StageDir, fmt.Sprintf("stage-%d", m.now().UnixNano()))
	if err := os.MkdirAll(root, 0o700); err != nil {
		return Manifest{}, fmt.Errorf("create stage dir: %w", err)
	}
	defer os.RemoveAll(root)

	binaryName := filepath.Base(m.ExePath)
	if binaryName == "" || binaryName == "." || binaryName == string(filepath.Separator) {
		binaryName = "invc"
		if runtime.GOOS == "windows" {
			binaryName += ".exe"
		}
	}
	binPath := filepath.Join(root, binaryName)
	out, err := os.OpenFile(binPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700)
	if err != nil {
		return Manifest{}, fmt.Errorf("create staged binary: %w", err)
	}
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(out, h), r)
	closeErr := out.Close()
	if copyErr != nil {
		return Manifest{}, fmt.Errorf("write staged binary: %w", copyErr)
	}
	if closeErr != nil {
		return Manifest{}, fmt.Errorf("close staged binary: %w", closeErr)
	}
	if n == 0 {
		return Manifest{}, errors.New("update binary is empty")
	}
	sum := hex.EncodeToString(h.Sum(nil))

	validate := m.Validate
	if validate == nil {
		validate = ValidateBinary
	}
	if err := validate(binPath, version); err != nil {
		return Manifest{}, fmt.Errorf("rejected update binary: %w", err)
	}

	man := Manifest{
		Version:  version,
		SHA256:   sum,
		Source:   source,
		StagedAt: m.now().UnixMilli(),
		Binary:   binaryName,
	}
	data, _ := json.MarshalIndent(man, "", "  ")
	if err := os.WriteFile(filepath.Join(root, "manifest.json"), data, 0o600); err != nil {
		return Manifest{}, fmt.Errorf("write pending manifest: %w", err)
	}

	// Replace the pending folder. Remove the old one first rather than merging
	// into it so a previous update's files cannot linger.
	_ = os.RemoveAll(m.PendingDir())
	if err := os.MkdirAll(filepath.Dir(m.PendingDir()), 0o700); err != nil {
		return Manifest{}, err
	}
	if err := os.Rename(root, m.PendingDir()); err != nil {
		return Manifest{}, fmt.Errorf("publish pending update: %w", err)
	}
	return man, nil
}

// ValidateBinary runs the candidate's own `version` command and requires its
// first output line to be exactly `invc <version>`. This catches truncated
// downloads, wrong-architecture binaries, and unrelated executables before
// activation, and avoids substring false positives on short version labels.
func ValidateBinary(path, version string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "version")
	// Validation must be a pure read of the candidate's version line. Without
	// INVC_NO_AUTO_APPLY, a candidate launched while an older pending update is
	// still staged would auto-apply that update to itself and print the activation
	// notice instead of its version, rejecting a valid build.
	cmd.Env = append(os.Environ(), "INVC_NO_AUTO_APPLY=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("candidate does not run (version failed): %v: %s", err, oneLine(out))
	}
	first := oneLine(out)
	if first != "invc "+version {
		return fmt.Errorf("candidate reports %q, expected first line %q", first, "invc "+version)
	}
	return nil
}

func oneLine(b []byte) string {
	s := strings.TrimSpace(string(b))
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	if len(s) > 200 {
		s = s[:200]
	}
	return strings.TrimSpace(s)
}

// Activate swaps the verified pending binary into place. The previous executable
// is kept as <exe>.old and rolled back if the second rename fails.
func (m *Manager) Activate() (bool, error) {
	man, pendingBin, err := m.Pending()
	if err != nil || man == nil {
		return false, err
	}
	// Re-verify the hash at activation: a flipped bit between stage and apply must
	// never replace the working binary.
	sum, err := fileHash(pendingBin)
	if err != nil {
		return false, err
	}
	if !strings.EqualFold(sum, man.SHA256) {
		return false, fmt.Errorf("pending binary checksum changed (want %s, get %s)", man.SHA256, sum)
	}

	dir := filepath.Dir(m.ExePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, err
	}
	// Copy beside the target so the final rename is same-filesystem and atomic.
	newPath := m.ExePath + ".new"
	if err := copyFile(pendingBin, newPath, 0o755); err != nil {
		return false, fmt.Errorf("stage beside executable: %w", err)
	}
	oldPath := m.ExePath + ".old"
	if _, err := os.Stat(m.ExePath); err == nil {
		_ = os.Remove(oldPath)
		if err := os.Rename(m.ExePath, oldPath); err != nil {
			os.Remove(newPath)
			return false, fmt.Errorf("move current binary aside: %w", err)
		}
	}
	if err := os.Rename(newPath, m.ExePath); err != nil {
		// Put the working binary back; keep pending so the next tick can retry.
		if _, statErr := os.Stat(oldPath); statErr == nil {
			_ = os.Rename(oldPath, m.ExePath)
		}
		os.Remove(newPath)
		return false, fmt.Errorf("install new binary: %w", err)
	}
	_ = os.RemoveAll(m.PendingDir())
	return true, nil
}

// CleanupOld removes the previous executable left by a successful activation.
// Failure is ignored (Windows may keep it locked briefly during startup).
func (m *Manager) CleanupOld() {
	if m.ExePath == "" {
		return
	}
	_ = os.Remove(m.ExePath + ".old")
	_ = os.Remove(m.ExePath + ".new")
}

func (m *Manager) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

func fileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dst)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(dst)
		return err
	}
	_ = os.Chmod(dst, mode)
	return nil
}
