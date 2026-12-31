package update

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestMain lets the test binary act as a tiny candidate executable for
// TestValidateBinaryIgnoresPendingAutoApply (like the classic helper-process
// pattern), so the regression test does not need a second Go build.
func TestMain(m *testing.M) {
	if os.Getenv("INVC_UPDATE_TEST_HELPER") == "1" && len(os.Args) > 1 && os.Args[1] == "version" {
		version := os.Getenv("INVC_UPDATE_TEST_FAKE_VERSION")
		if os.Getenv("INVC_NO_AUTO_APPLY") != "1" {
			fmt.Println("invc: staged update activated (takes effect next run)")
			os.Exit(0)
		}
		fmt.Println("invc " + version)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestValidateBinaryIgnoresPendingAutoApply(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	name := "invc-candidate"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	candidate := filepath.Join(t.TempDir(), name)
	out, err := os.Create(candidate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(candidate, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("INVC_UPDATE_TEST_HELPER", "1")
	t.Setenv("INVC_UPDATE_TEST_FAKE_VERSION", "git-abcdef123456")
	// ValidateBinary must force INVC_NO_AUTO_APPLY=1 so the helper prints the
	// version instead of simulating auto-apply; otherwise this fails.
	if err := ValidateBinary(candidate, "git-abcdef123456"); err != nil {
		t.Fatalf("ValidateBinary rejected valid candidate: %v", err)
	}
}
