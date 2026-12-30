package server

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"invc/internal/store"
)

// phonePush holds a VAPID P-256 key pair. Web Push without a payload (an empty
// tickle) needs only VAPID JWT authentication, so INVC can wake the phone's
// service worker with zero third-party libraries; the service worker then shows
// the notification and opens the phone PWA. iOS requires the PWA to be installed
// from an HTTPS origin (Tailscale/Caddy/trusted cert).
type phonePush struct {
	key  *ecdsa.PrivateKey
	pub  string // base64url uncompressed public key (applicationServerKey)
	data string
}

func (s *Server) loadPushKeys() (*phonePush, error) {
	s.pushMu.Lock()
	defer s.pushMu.Unlock()
	if s.push != nil {
		return s.push, nil
	}
	dir := s.DataDir
	if dir == "" {
		return nil, errors.New("push requires a data directory")
	}
	keyPath := filepath.Join(dir, "vapid-private.key")
	var key *ecdsa.PrivateKey
	if raw, err := os.ReadFile(keyPath); err == nil {
		if block, _ := pem.Decode(raw); block != nil {
			if k, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
				key = k
			}
		}
	}
	if key == nil {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		der, err := x509.MarshalECPrivateKey(k)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
		tmp := keyPath + ".tmp"
		if err := os.WriteFile(tmp, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), 0o600); err != nil {
			return nil, err
		}
		if err := os.Rename(tmp, keyPath); err != nil {
			_ = os.Remove(tmp)
			return nil, err
		}
		key = k
	}
	x := key.PublicKey.X.FillBytes(make([]byte, 32))
	y := key.PublicKey.Y.FillBytes(make([]byte, 32))
	pub := base64.RawURLEncoding.EncodeToString(append([]byte{4}, append(x, y...)...))
	s.push = &phonePush{key: key, pub: pub, data: dir}
	return s.push, nil
}

func (s *Server) vapidJWT(endpoint string) (string, string, error) {
	p, err := s.loadPushKeys()
	if err != nil {
		return "", "", err
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", "", errors.New("bad push endpoint")
	}
	aud := u.Scheme + "://" + u.Host
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	claims, _ := json.Marshal(map[string]any{
		"aud": aud, "exp": time.Now().Add(12 * time.Hour).Unix(),
		"sub": "mailto:invc@localhost",
	})
	payload := base64.RawURLEncoding.EncodeToString(claims)
	unsigned := header + "." + payload
	sum := sha256.Sum256([]byte(unsigned))
	r, ss, err := ecdsa.Sign(rand.Reader, p.key, sum[:])
	if err != nil {
		return "", "", err
	}
	sig := append(r.FillBytes(make([]byte, 32)), ss.FillBytes(make([]byte, 32))...)
	jwt := unsigned + "." + base64.RawURLEncoding.EncodeToString(sig)
	return jwt, p.pub, nil
}

func (s *Server) sendPush(ctx context.Context, endpoint string) error {
	jwt, pub, err := s.vapidJWT(endpoint)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "vapid t="+jwt+", k="+pub)
	req.Header.Set("TTL", "60")
	req.Header.Set("Urgency", "normal")
	client := &http.Client{Timeout: 8 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return errors.New("push service returned HTTP " + res.Status)
	}
	return nil
}

// PushLoop wakes every 30s and notifies due reminders (once each) to every
// subscribed phone; it also rechecks reminders created while the station runs.
func (s *Server) PushLoop(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.notifyDue(ctx)
		}
	}
}

func (s *Server) notifyDue(ctx context.Context) {
	due, err := s.St.DueReminders(ctx, time.Now().UnixMilli())
	if err != nil || len(due) == 0 {
		return
	}
	subs, err := s.St.PushSubscriptions(ctx)
	if err != nil || len(subs) == 0 {
		return
	}
	for _, r := range due {
		ok := false
		for _, sub := range subs {
			if err := s.sendPush(ctx, sub.Endpoint); err == nil {
				ok = true
			}
		}
		if ok {
			_ = s.St.MarkReminderNotified(ctx, r.ID)
		}
	}
}

func (s *Server) listReminders(w http.ResponseWriter, r *http.Request) {
	if rawDue := r.URL.Query().Get("due"); rawDue != "" {
		now, err := strconv.ParseInt(rawDue, 10, 64)
		if err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("due must be a millisecond timestamp"))
			return
		}
		list, err := s.St.DueReminders(r.Context(), now)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
		return
	}
	list, err := s.St.Reminders(r.Context(), r.URL.Query().Get("all") == "1")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) addReminder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text  string `json:"text"`
		DueAt int64  `json:"due_at"`
		CID   *int64 `json:"cid"`
	}
	if err := readJSON(w, r, &body, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	rem, err := s.St.AddReminder(r.Context(), body.Text, body.DueAt, body.CID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, rem)
}

func (s *Server) doneReminder(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.St.DoneReminder(r.Context(), id); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) pushKey(w http.ResponseWriter, r *http.Request) {
	p, err := s.loadPushKeys()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"publicKey": p.pub})
}

func (s *Server) pushSubscribe(w http.ResponseWriter, r *http.Request) {
	var sub store.PushSubscription
	if err := readJSON(w, r, &sub, 16<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.St.SavePushSubscription(r.Context(), sub); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true})
}

func (s *Server) pushUnsubscribe(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Endpoint string `json:"endpoint"`
	}
	if err := readJSON(w, r, &body, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.St.DeletePushSubscription(r.Context(), strings.TrimSpace(body.Endpoint)); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) pushTest(w http.ResponseWriter, r *http.Request) {
	subs, err := s.St.PushSubscriptions(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	sent, failed := 0, 0
	for _, sub := range subs {
		if err := s.sendPush(r.Context(), sub.Endpoint); err == nil {
			sent++
		} else {
			failed++
		}
	}
	writeJSON(w, http.StatusOK, map[string]int{"sent": sent, "failed": failed})
}
