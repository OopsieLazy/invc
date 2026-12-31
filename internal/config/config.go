// Package config stores per-user client preferences for the invc command.
//
// Local-only settings (which server to talk to, the access token, the claimed
// operator name, and the SQLite path) live in one JSON file under the OS config
// directory. Nothing here is needed for standalone local use; missing files mean
// "defaults". Environment variables and flags override the file.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Config is the small amount of local state the CLI keeps between runs.
type Config struct {
	ServerURL string `json:"serverUrl,omitempty"` // empty = local SQLite database
	Token     string `json:"token,omitempty"`     // sent as X-INVC-Token when set
	Operator  string `json:"operator,omitempty"`  // attribution name, not a login
	DBPath    string `json:"dbPath,omitempty"`    // empty = default under DataDir
}

// PortableMarker next to the executable switches DataDir to <exe dir>/data, so
// a portable folder carries its own config/window profile without touching the
// per-user config. Environment INVC_DATA_DIR still wins.
const PortableMarker = "invc.portable"

// DataDir is the per-user folder for the database, updates, and config file.
// INVC_DATA_DIR overrides it for tests, portable profiles, and service accounts.
// A portable build with an invc.portable marker beside the binary uses ./data.
func DataDir() string {
	if dir := strings.TrimSpace(os.Getenv("INVC_DATA_DIR")); dir != "" {
		return dir
	}
	if dir, ok := portableDataDir(); ok {
		return dir
	}
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		return filepath.Join(dir, "invc")
	}
	return ".invc"
}

func portableDataDir() (string, bool) {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return "", false
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil && real != "" {
		exe = real
	}
	dir := filepath.Dir(exe)
	fi, err := os.Stat(filepath.Join(dir, PortableMarker))
	if err != nil || fi.IsDir() {
		return "", false
	}
	return filepath.Join(dir, "data"), true
}

// DefaultDBPath is where a fresh local inventory database lives.
func DefaultDBPath() string { return filepath.Join(DataDir(), "invc.db") }

// Path is the config file location.
func Path() string { return filepath.Join(DataDir(), "config.json") }

// Load reads the config file, returning defaults when it does not exist. A
// malformed file is an error rather than a silent reset so a typo cannot quietly
// point the CLI at the wrong server.
func Load() (Config, error) {
	var c Config
	data, err := os.ReadFile(Path())
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, fmt.Errorf("read config: %w", err)
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("config %s is not valid JSON: %w", Path(), err)
	}
	return c, nil
}

// Save writes the config atomically with owner-only permissions.
func Save(c Config) error {
	if err := os.MkdirAll(filepath.Dir(Path()), 0o700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := Path() + ".tmp"
	if err := writePrivate(tmp, data); err != nil {
		return err
	}
	if err := os.Rename(tmp, Path()); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("replace config: %w", err)
	}
	return nil
}

func writePrivate(path string, data []byte) error {
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	// Best effort on Unix; Windows relies on the user profile ACL.
	_ = os.Chmod(path, 0o600)
	return nil
}

// ValidateServerURL checks a server base address. It accepts http(s) URLs with a
// host, optional path prefix (for shared hosting), and no credentials/query/fragment.
func ValidateServerURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		return "", errors.New("server URL must start with http:// or https://")
	}
	if strings.ContainsAny(raw, " \t\r\n") {
		return "", errors.New("server URL cannot contain whitespace")
	}
	if strings.ContainsAny(raw, "?#") {
		return "", errors.New("server URL cannot include a query or fragment")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", errors.New("server URL is not valid")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("server URL must start with http:// or https://")
	}
	if u.Host == "" || u.Hostname() == "" {
		return "", errors.New("server URL needs a host name or IP address")
	}
	if u.User != nil {
		return "", errors.New("do not put credentials in the server URL")
	}
	return strings.TrimRight(raw, "/"), nil
}
