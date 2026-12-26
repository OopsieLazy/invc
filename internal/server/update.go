package server

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strings"

	"invc/internal/update"
)

const maxUpdateBytes = 128 << 20 // 128 MiB ceiling for a pushed binary

func (s *Server) updateStatus(w http.ResponseWriter, r *http.Request) {
	body := map[string]any{"version": s.Version, "pending": false}
	if s.UpdateMgr != nil {
		man, _, err := s.UpdateMgr.Pending()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if man != nil {
			body["pending"] = true
			body["pendingVersion"] = man.Version
			body["pendingSHA256"] = man.SHA256
			body["pendingSource"] = man.Source
			body["pendingStagedAt"] = man.StagedAt
		}
	}
	writeJSON(w, http.StatusOK, body)
}

// pushUpdate accepts an externally pushed binary. It is intentionally the most
// locked-down route: a token must be configured (loopback is not exempt), the
// SHA-256 header must match the body, and the candidate must execute `version`
// with the requested version before it is staged. Activation happens in the
// daemon loop after this returns.
func (s *Server) pushUpdate(w http.ResponseWriter, r *http.Request) {
	if s.Token == "" {
		writeErr(w, http.StatusForbidden, errors.New("update push is disabled until the server is started with -token"))
		return
	}
	if s.UpdateMgr == nil {
		writeErr(w, http.StatusNotImplemented, errors.New("this server was started without an update manager"))
		return
	}
	version := strings.TrimSpace(r.Header.Get("X-Invc-Version"))
	wantSum := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Invc-Sha256")))
	if !update.ValidVersion(version) {
		writeErr(w, http.StatusBadRequest, errors.New("X-Invc-Version must be 1-64 safe version characters"))
		return
	}
	if len(wantSum) != 64 {
		writeErr(w, http.StatusBadRequest, errors.New("X-Invc-Sha256 must be the 64-character hex SHA-256 of the body"))
		return
	}
	if _, err := hex.DecodeString(wantSum); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("X-Invc-Sha256 is not valid hex"))
		return
	}

	// Stream the upload to a temp file while hashing; never buffer a binary in RAM.
	tmp, err := os.CreateTemp("", "invc-push-*")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	limited := http.MaxBytesReader(w, r.Body, maxUpdateBytes)
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(tmp, h), limited)
	closeErr := tmp.Close()
	if copyErr != nil {
		var maxErr *http.MaxBytesError
		if errors.As(copyErr, &maxErr) {
			writeErr(w, http.StatusRequestEntityTooLarge, errors.New("update binary exceeds the 128 MiB limit"))
			return
		}
		writeErr(w, http.StatusBadRequest, copyErr)
		return
	}
	if closeErr != nil {
		writeErr(w, http.StatusInternalServerError, closeErr)
		return
	}
	if n == 0 {
		writeErr(w, http.StatusBadRequest, errors.New("empty update body"))
		return
	}
	gotSum := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(gotSum, wantSum) {
		writeErr(w, http.StatusBadRequest, errors.New("X-Invc-Sha256 does not match the uploaded binary"))
		return
	}

	man, err := s.UpdateMgr.StageFile(tmpPath, version, "push:"+remoteLabel(r))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if s.OnUpdateReady != nil {
		select {
		case s.OnUpdateReady <- struct{}{}:
		default:
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"status": "staged", "version": man.Version, "sha256": man.SHA256,
		"stagedAt": man.StagedAt,
	})
}

func remoteLabel(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return "unknown"
	}
	return host
}
