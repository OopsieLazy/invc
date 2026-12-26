package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"invc/internal/config"
)

func TestDataDirLoadSaveAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("INVC_DATA_DIR", dir)
	if got := config.DataDir(); got != dir {
		t.Fatalf("DataDir() = %q, want %q", got, dir)
	}
	if got := config.Path(); got != filepath.Join(dir, "config.json") {
		t.Fatalf("Path() = %q", got)
	}
	if got := config.DefaultDBPath(); got != filepath.Join(dir, "invc.db") {
		t.Fatalf("DefaultDBPath() = %q", got)
	}
	// missing file = defaults, no error, no file created
	c, err := config.Load()
	if err != nil || c.ServerURL != "" || c.Token != "" || c.DBPath != "" {
		t.Fatalf("Load missing = %+v err=%v", c, err)
	}
	if _, err := os.Stat(config.Path()); !os.IsNotExist(err) {
		t.Fatalf("Load should not create config file: %v", err)
	}
	want := config.Config{
		ServerURL: "https://host.example/invc",
		Token:     "0123456789abcdef0123456789abcdef",
		Operator:  "dave",
		DBPath:    filepath.Join(dir, "shop.db"),
	}
	if err := config.Save(want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got != want {
		t.Fatalf("round trip = %+v, want %+v", got, want)
	}
	// malformed config is an error, never a silent reset
	if err := os.WriteFile(config.Path(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := config.Load(); err == nil {
		t.Fatal("Load malformed config should fail")
	}
}

func TestValidateServerURL(t *testing.T) {
	valid := map[string]string{
		"":                                "",
		"  ":                              "",
		"http://127.0.0.1:8139":           "http://127.0.0.1:8139",
		"https://shop.example.com/invc/":  "https://shop.example.com/invc",
		"https://shop.example.com":        "https://shop.example.com",
		"http://[::1]:8139/invc":          "http://[::1]:8139/invc",
		"https://host.ts.net:8139/invc//": "https://host.ts.net:8139/invc",
	}
	for in, want := range valid {
		got, err := config.ValidateServerURL(in)
		if err != nil || got != want {
			t.Errorf("ValidateServerURL(%q) = (%q, %v), want (%q, nil)", in, got, err, want)
		}
	}
	invalid := []string{
		"ftp://host",
		"host.example",
		"http://",
		"http:///path",
		"http://:8139",
		"http://user:pass@host.example/invc",
		"http://user@host.example",
		"https://host.example/invc?x=1",
		"https://host.example/invc#frag",
		"https://host example.com",
		"https://host.example\n/invc",
	}
	for _, in := range invalid {
		if got, err := config.ValidateServerURL(in); err == nil {
			t.Errorf("ValidateServerURL(%q) should fail, got %q", in, got)
		}
	}
}
