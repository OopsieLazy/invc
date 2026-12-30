// Package server exposes the Store over HTTP for shared hosting and scanning.
//
// The command-line app remains the primary interface. The HTTP surface exists for
// three jobs only: letting a phone/camera scan page talk to the same database,
// letting another invc CLI attach to the same store (remote mode), and accepting
// an authenticated binary push for auto-update. It mounts under a configurable
// base path so several apps can share one hostname/reverse proxy without route
// collisions.
package server

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"invc/internal/store"
	"invc/internal/update"
)

// Server wires a Store, an optional update manager, and the scan page together.
type Server struct {
	St             store.Store
	Token          string
	RequireKey     bool
	OpenToInternet bool
	BasePath       string // e.g. "/invc"; empty = root
	Version        string
	UpdateMgr      *update.Manager
	OnUpdateReady  chan struct{} // wakes the updater loop when a push is staged
	Commander      CommandExecutor

	// WindowControl is set only by `invc station` window mode. It switches the
	// dedicated Chromium/Edge app window between fullscreen and normal so the
	// embedded UI can make Esc leave fullscreen (browsers ignore Esc for a
	// browser-level fullscreen window started with --start-fullscreen).
	windowMu      sync.RWMutex
	windowControl func(fullscreen bool) error
	quit          func() error
	pushMu        sync.Mutex
	push          *phonePush
	DataDir       string

	phoneMu     sync.RWMutex
	phoneStatus func() PhoneHostInfo
	phoneStart  func() (PhoneHostInfo, error)
	phoneStop   func() error
	phoneRotate func() (PhoneHostInfo, error)
}

// PhoneURL is one phone-reachable address shown in the station phone panel/QR.
type PhoneURL struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// PhoneHostInfo is the loopback station view of the toggleable phone listener.
type PhoneHostInfo struct {
	Available  bool       `json:"available"`
	Running    bool       `json:"running"`
	Port       int        `json:"port,omitempty"`
	TLS        bool       `json:"tls"`
	URLs       []PhoneURL `json:"urls,omitempty"`
	Passphrase string     `json:"passphrase,omitempty"`
}

// SetPhoneHost wires the toggleable phone connection manager (loopback only).
func (s *Server) SetPhoneHost(status func() PhoneHostInfo, start func() (PhoneHostInfo, error), stop func() error, rotate func() (PhoneHostInfo, error)) {
	s.phoneMu.Lock()
	s.phoneStatus, s.phoneStart, s.phoneStop, s.phoneRotate = status, start, stop, rotate
	s.phoneMu.Unlock()
}

func (s *Server) getPhoneHost() (status func() PhoneHostInfo, start func() (PhoneHostInfo, error), stop func() error, rotate func() (PhoneHostInfo, error)) {
	s.phoneMu.RLock()
	defer s.phoneMu.RUnlock()
	return s.phoneStatus, s.phoneStart, s.phoneStop, s.phoneRotate
}

// New builds a Server with the given store.
func New(st store.Store) *Server { return &Server{St: st} }

// SetWindowControl installs the station window mode callback. It is safe to
// call while the HTTP listener is already serving requests.
func (s *Server) SetWindowControl(fn func(fullscreen bool) error) {
	s.windowMu.Lock()
	s.windowControl = fn
	s.windowMu.Unlock()
}

func (s *Server) getWindowControl() func(fullscreen bool) error {
	s.windowMu.RLock()
	defer s.windowMu.RUnlock()
	return s.windowControl
}

// SetQuit installs the station shutdown callback used by the window's
// exit/quit command and Ctrl+C. Only the dedicated station process sets it;
// headless serve returns 501 so a remote client cannot stop a shared server.
func (s *Server) SetQuit(fn func() error) {
	s.windowMu.Lock()
	s.quit = fn
	s.windowMu.Unlock()
}

func (s *Server) getQuit() func() error {
	s.windowMu.RLock()
	defer s.windowMu.RUnlock()
	return s.quit
}

// NormalizeBasePath turns "", "/", "/invc/" into "" or "/invc".
func NormalizeBasePath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" || p == "/" {
		return "", nil
	}
	if !strings.HasPrefix(p, "/") {
		return "", errors.New("base path must start with /")
	}
	if strings.ContainsAny(p, " ?#\t\r\n\\") || strings.Contains(p, "..") {
		return "", errors.New("base path contains invalid characters")
	}
	p = strings.TrimRight(p, "/")
	if p == "" {
		return "", nil
	}
	return p, nil
}

// Handler returns the routed HTTP handler with security middleware applied.
func (s *Server) Handler() http.Handler {
	base, err := NormalizeBasePath(s.BasePath)
	if err != nil {
		base = ""
	}
	s.BasePath = base

	mux := http.NewServeMux()
	s.routes(mux)

	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if base != "" {
			if path == base || strings.HasPrefix(path, base+"/") {
				path = strings.TrimPrefix(path, base)
				if path == "" {
					path = "/"
				}
			} else if !isAppPath(path) {
				http.NotFound(w, r)
				return
			}
		}
		// Clone the request with the normalized path so the mux sees unprefixed
		// routes. URLs generated by the scan page stay relative.
		r2 := r.Clone(r.Context())
		r2.URL.Path = path
		mux.ServeHTTP(w, r2)
	})

	// Order: recovery -> security headers -> network guard -> rate limit ->
	// same-origin -> auth -> operator context -> handler.
	return s.recoverer(s.headers(s.privateOnly(s.rateLimit(s.sameOrigin(s.auth(s.operator(h)))))))
}

// isAppPath reports whether an unprefixed request belongs to this app (used when
// a reverse proxy strips the base path before forwarding).
func isAppPath(p string) bool {
	return p == "/" || p == "/app" || p == "/scan" || p == "/info" || strings.HasPrefix(p, "/api/")
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic in request", "err", rec, "path", r.URL.Path, "stack", string(debug.Stack()))
				writeErr(w, http.StatusInternalServerError, errors.New("internal server error"))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(self), microphone=(), geolocation=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Content-Security-Policy",
			"default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; "+
				"connect-src 'self'; img-src 'self' data:; media-src 'self'; manifest-src 'self'; worker-src 'self'; "+
				"base-uri 'none'; form-action 'self'; frame-ancestors 'none'; object-src 'none'")
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.Contains(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// privateOnly refuses non-local networks before any work happens. Loopback,
// RFC1918/ULA LAN, and Tailscale/private mesh ranges are allowed. This is why a
// station is not accidentally exposed when it ends up behind a port forward.
func (s *Server) privateOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.OpenToInternet {
			next.ServeHTTP(w, r)
			return
		}
		ip := clientIP(r)
		if ip == nil || !isLocalIP(ip) {
			writeErr(w, http.StatusForbidden, errors.New("this station only answers local and private networks"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func clientIP(r *http.Request) net.IP {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return net.ParseIP(strings.Trim(host, "[]"))
}

func isLocalIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		// 100.64.0.0/10 (Tailscale and carrier-grade NAT mesh).
		if v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
			return true
		}
	}
	// Tailscale IPv6 range fd7a:115c:a1e0::/48.
	tsV6 := &net.IPNet{IP: net.ParseIP("fd7a:115c:a1e0::"), Mask: net.CIDRMask(48, 128)}
	return tsV6.Contains(ip)
}

// rateLimit is a small fixed-window per-IP limiter to blunt request floods and
// online token guessing. Local heavy CLI usage stays far below the ceiling.
type limiterEntry struct {
	windowStart time.Time
	count       int
}

func (s *Server) rateLimit(next http.Handler) http.Handler {
	const (
		window = time.Second
		limit  = 200
	)
	// Keep this tiny and dependency-free; cleanup happens opportunistically.
	var mu sync.Mutex
	entries := map[string]*limiterEntry{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := "?"
		if got := clientIP(r); got != nil {
			ip = got.String()
		}
		now := time.Now()
		mu.Lock()
		e := entries[ip]
		if e == nil || now.Sub(e.windowStart) >= window {
			e = &limiterEntry{windowStart: now}
			entries[ip] = e
			if len(entries) > 4096 {
				for k, v := range entries {
					if now.Sub(v.windowStart) >= 10*window {
						delete(entries, k)
					}
				}
			}
		}
		e.count++
		over := e.count > limit
		mu.Unlock()
		if over {
			writeErr(w, http.StatusTooManyRequests, errors.New("too many requests; slow down"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		origin := r.Header.Get("Origin")
		if origin != "" && origin != "null" {
			u, err := parseOrigin(origin)
			if err != nil || !strings.EqualFold(u, r.Host) {
				writeErr(w, http.StatusForbidden, errors.New("cross-site writes are refused"))
				return
			}
		} else if origin == "null" {
			writeErr(w, http.StatusForbidden, errors.New("cross-site writes are refused"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func parseOrigin(origin string) (string, error) {
	rest := origin
	if i := strings.Index(rest, "://"); i >= 0 {
		rest = rest[i+3:]
	} else {
		return "", errors.New("bad origin")
	}
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	if rest == "" {
		return "", errors.New("bad origin")
	}
	return rest, nil
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Token == "" {
			next.ServeHTTP(w, r)
			return
		}
		// API and update endpoints require the key; the scan page itself contains
		// no data and asks for the key before calling the API.
		isAPI := strings.HasPrefix(r.URL.Path, "/api/") || strings.Contains(r.URL.Path, "/api/")
		if !isAPI {
			next.ServeHTTP(w, r)
			return
		}
		always := s.RequireKey || strings.HasSuffix(r.URL.Path, "/api/v1/update")
		exempt := false
		if !always {
			if ip := clientIP(r); ip != nil && ip.IsLoopback() {
				exempt = true
			}
		}
		if !exempt && !tokenOK(s.Token, r.Header.Get("X-INVC-Token")) &&
			!tokenOK(s.Token, bearer(r.Header.Get("Authorization"))) {
			writeErr(w, http.StatusUnauthorized, errors.New("this station needs a key"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func bearer(h string) string {
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	return ""
}

func tokenOK(want, got string) bool {
	if want == "" || got == "" {
		return false
	}
	// Hash both sides first so ConstantTimeCompare is not length-dependent.
	a := sha256.Sum256([]byte(want))
	b := sha256.Sum256([]byte(got))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

func (s *Server) operator(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if who := r.Header.Get("X-INVC-Operator"); who != "" {
			r = r.WithContext(store.WithOperator(r.Context(), who))
		}
		next.ServeHTTP(w, r)
	})
}

// ── JSON plumbing ──────────────────────────────────────────────────────────

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Debug("encode response", "err", err)
	}
}

func writeErr(w http.ResponseWriter, code int, err error) {
	if errors.Is(err, store.ErrNotFound) {
		code = http.StatusNotFound
	}
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any, limit int64) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}
