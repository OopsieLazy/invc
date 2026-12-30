package cli

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"invc/internal/server"
)

// phoneHostManager owns the toggleable phone-facing HTTPS listener. The station's
// normal loopback server is always on; this second listener is started/stopped
// from the /phone toggle. Phone clients authenticate with a locally displayed
// word passphrase, stored per browser (invc.phone), while the station token never
// leaves the desktop. QR contains only the phone URL, never the passphrase.
type phoneHostManager struct {
	mu           sync.Mutex
	dataDir      string
	basePath     string
	stationToken string
	inner        http.Handler
	server       *http.Server
	ln           net.Listener
	port         int
	urls         []server.PhoneURL
	pass         string
}

func newPhoneHostManager(dataDir, basePath, stationToken string, inner http.Handler) *phoneHostManager {
	return &phoneHostManager{dataDir: dataDir, basePath: basePath, stationToken: stationToken, inner: inner}
}

var phoneWords = []string{
	"amber", "anchor", "apple", "arrow", "atlas", "badge", "baker", "beach",
	"berry", "birch", "blade", "bloom", "board", "brave", "bread", "brick",
	"brook", "brush", "cabin", "cable", "camel", "candle", "cedar", "chalk",
	"charm", "chess", "chime", "cloud", "clover", "coast", "coral", "crane",
	"cream", "creek", "crown", "delta", "denim", "diner", "dolphin", "draft",
	"dream", "drift", "eagle", "earth", "ember", "fable", "feather", "field",
	"flame", "flint", "flora", "forge", "frost", "garden", "glass", "globe",
	"grain", "grape", "grove", "haven", "hazel", "honey", "ivory", "jolly",
	"karma", "kayak", "laugh", "lemon", "linen", "lucky", "mango", "maple",
	"marsh", "melon", "minty", "mocha", "moon", "mossy", "noble", "north",
	"oasis", "olive", "onyx", "opal", "orbit", "otter", "paint", "panda",
	"paper", "pearl", "peppy", "petal", "pilot", "pine", "plain", "plum",
	"pocket", "polar", "pond", "poppy", "prism", "proud", "pulse", "quartz",
	"quiet", "quilt", "raven", "reed", "ridge", "river", "robin", "rocket",
	"rosey", "sable", "sail", "salt", "sandy", "scale", "scout", "shade",
	"shell", "shine", "shore", "silk", "silver", "sketch", "slate", "smile",
	"snap", "solar", "spark", "spice", "spiral", "spring", "spruce", "star",
	"steam", "stone", "storm", "sugar", "sunny", "swan", "sweet", "tango",
	"thorn", "tiger", "timber", "toast", "topaz", "trail", "tulip", "turtle",
	"umber", "unity", "valley", "vapor", "velvet", "violet", "vivid", "wagon",
	"water", "whale", "wheat", "willow", "windy", "winter", "wizard", "wolf",
	"wood", "wool", "world", "yacht", "yarn", "yellow", "zenith", "zinnia",
}

func generatePhonePassphrase() string {
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	words := make([]string, 8)
	for i, b := range buf {
		words[i] = phoneWords[int(b)%len(phoneWords)]
	}
	return strings.Join(words, "-")
}

func normalizePhonePass(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return r == '-' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	})
	return strings.Join(fields, "-")
}

func (m *phoneHostManager) passphraseLocked() (string, error) {
	if m.pass != "" {
		return m.pass, nil
	}
	path := filepath.Join(m.dataDir, "phone-passphrase.txt")
	if raw, err := os.ReadFile(path); err == nil {
		if p := normalizePhonePass(string(raw)); p != "" {
			m.pass = p
			return p, nil
		}
	}
	p := generatePhonePassphrase()
	if err := os.MkdirAll(m.dataDir, 0o700); err != nil {
		return "", err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(p+"\n"), 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	m.pass = p
	return p, nil
}

func (m *phoneHostManager) passphrase() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, _ := m.passphraseLocked()
	return p
}

func (m *phoneHostManager) checkPass(got string) bool {
	want := m.passphrase()
	got = normalizePhonePass(got)
	if want == "" || got == "" {
		return false
	}
	a := sha256.Sum256([]byte(want))
	b := sha256.Sum256([]byte(got))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

func (m *phoneHostManager) infoLocked() server.PhoneHostInfo {
	p, _ := m.passphraseLocked()
	return server.PhoneHostInfo{
		Available: true, Running: m.server != nil, Port: m.port, TLS: m.port != 0,
		URLs: append([]server.PhoneURL(nil), m.urls...), Passphrase: p,
	}
}

func phoneInterfaceURLs(port int, basePath, scheme string, path string) []server.PhoneURL {
	seen := map[string]bool{}
	var out []server.PhoneURL
	add := func(label, ip string) {
		if ip == "" || seen[ip] {
			return
		}
		seen[ip] = true
		out = append(out, server.PhoneURL{Label: label, URL: scheme + "://" + net.JoinHostPort(ip, strconv.Itoa(port)) + basePath + path})
	}
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipn.IP.To4()
			if ip4 == nil {
				continue
			}
			s := ip4.String()
			if strings.HasPrefix(s, "100.") {
				add("Tailscale", s)
			} else if ipn.IP.IsPrivate() {
				add("Wi-Fi / LAN", s)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Label != out[j].Label {
			return out[i].Label == "Tailscale"
		}
		return out[i].URL < out[j].URL
	})
	return out
}

func (m *phoneHostManager) startLocked() (server.PhoneHostInfo, error) {
	if m.server != nil {
		return m.infoLocked(), nil
	}
	if m.dataDir == "" {
		return server.PhoneHostInfo{}, errors.New("phone host needs a data directory")
	}
	if _, err := m.passphraseLocked(); err != nil {
		return server.PhoneHostInfo{}, err
	}
	cert, key, err := ensureSelfSignedCert(m.dataDir)
	if err != nil {
		return server.PhoneHostInfo{}, err
	}
	var ln net.Listener
	port := 0
	for p := 8140; p <= 8149; p++ {
		l, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", p))
		if err == nil {
			ln, port = l, p
			break
		}
	}
	if ln == nil {
		return server.PhoneHostInfo{}, errors.New("no free phone port in 8140-8149")
	}
	srv := &http.Server{
		Handler:           m.wrap(m.inner),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	m.server, m.ln, m.port = srv, ln, port
	m.urls = phoneInterfaceURLs(port, m.basePath, "https", "/phone")
	go func(s *http.Server, l net.Listener) {
		err := s.ServeTLS(l, cert, key)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			// Leave state to the next start/stop; port closed means stopped.
		}
	}(srv, ln)
	return m.infoLocked(), nil
}

func (m *phoneHostManager) stopLocked() error {
	if m.server == nil {
		return nil
	}
	srv, ln := m.server, m.ln
	m.server, m.ln, m.port, m.urls = nil, nil, 0, nil
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err := srv.Shutdown(ctx)
	if err != nil {
		_ = srv.Close()
	}
	if ln != nil {
		_ = ln.Close()
	}
	return nil
}

func (m *phoneHostManager) Start() (server.PhoneHostInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.startLocked()
}

func (m *phoneHostManager) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stopLocked()
}

func (m *phoneHostManager) Rotate() (server.PhoneHostInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	was := m.server != nil
	if was {
		_ = m.stopLocked()
	}
	path := filepath.Join(m.dataDir, "phone-passphrase.txt")
	p := generatePhonePassphrase()
	if err := os.MkdirAll(m.dataDir, 0o700); err != nil {
		return server.PhoneHostInfo{}, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(p+"\n"), 0o600); err != nil {
		return server.PhoneHostInfo{}, err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return server.PhoneHostInfo{}, err
	}
	m.pass = p
	if was {
		return m.startLocked()
	}
	return m.infoLocked(), nil
}

func (m *phoneHostManager) Status() server.PhoneHostInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.infoLocked()
}

func stripBaseForPhone(path, base string) string {
	if base != "" {
		if path == base {
			return "/"
		}
		if strings.HasPrefix(path, base+"/") {
			return strings.TrimPrefix(path, base)
		}
	}
	return path
}

func (m *phoneHostManager) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := stripBaseForPhone(r.URL.Path, m.basePath)
		r.Header.Set("X-Invc-Phone-Listener", "1")
		if strings.HasPrefix(p, "/api/v1/phone/host") {
			writePhoneJSON(w, http.StatusForbidden, map[string]string{"error": "phone connection controls are only available on the station"})
			return
		}
		if p == "/api/v1/phone/login" {
			if r.Method != http.MethodPost {
				writePhoneJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
				return
			}
			var body struct {
				Passphrase string `json:"passphrase"`
			}
			dec := json.NewDecoder(io.LimitReader(r.Body, 4096))
			if err := dec.Decode(&body); err != nil {
				writePhoneJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
				return
			}
			if !m.checkPass(body.Passphrase) {
				writePhoneJSON(w, http.StatusUnauthorized, map[string]string{"error": "incorrect passphrase"})
				return
			}
			writePhoneJSON(w, http.StatusOK, map[string]any{"ok": true})
			return
		}
		public := p == "/phone" || p == "/manifest.webmanifest" || p == "/sw.js" ||
			strings.HasPrefix(p, "/icons/") || p == "/phone/qr.svg" ||
			p == "/api/v1/phone/status" || p == "/api/v1/health" || p == "/info"
		if !public {
			got := r.Header.Get("X-Invc-Phone")
			if !m.checkPass(got) {
				if strings.HasPrefix(p, "/api/") {
					writePhoneJSON(w, http.StatusUnauthorized, map[string]string{"error": "phone passphrase required"})
				} else {
					http.Error(w, "phone passphrase required", http.StatusUnauthorized)
				}
				return
			}
		}
		if m.stationToken != "" && strings.HasPrefix(p, "/api/") {
			r.Header.Set("X-INVC-Token", m.stationToken)
		}
		next.ServeHTTP(w, r)
	})
}

func writePhoneJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
