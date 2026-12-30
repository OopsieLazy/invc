package server

import (
	"errors"
	"net/http"
	"strings"
)

func loopbackRequest(r *http.Request) bool {
	ip := clientIP(r)
	return ip != nil && ip.IsLoopback()
}

func (s *Server) phoneModeStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"phone_listener": r.Header.Get("X-Invc-Phone-Listener") == "1",
		"tls":            r.TLS != nil,
	})
}

func (s *Server) phoneLogin(w http.ResponseWriter, r *http.Request) {
	if !loopbackRequest(r) {
		// Phone-listener logins are handled by the phone host wrapper before
		// reaching the main handler; a direct remote login is not valid here.
		writeErr(w, http.StatusForbidden, errors.New("phone login is handled by the phone connection listener"))
		return
	}
	var body struct {
		Passphrase string `json:"passphrase"`
	}
	if err := readJSON(w, r, &body, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	status, _, _, _ := s.getPhoneHost()
	if status == nil {
		writeErr(w, http.StatusNotImplemented, errors.New("phone connection is not available"))
		return
	}
	info := status()
	if info.Passphrase == "" || !tokenOK(info.Passphrase, strings.TrimSpace(body.Passphrase)) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "incorrect passphrase"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) requirePhoneHost(w http.ResponseWriter, r *http.Request) (func() PhoneHostInfo, func() (PhoneHostInfo, error), func() error, func() (PhoneHostInfo, error), bool) {
	if !loopbackRequest(r) {
		writeErr(w, http.StatusForbidden, errors.New("phone host controls are only available on the station loopback"))
		return nil, nil, nil, nil, false
	}
	status, start, stop, rotate := s.getPhoneHost()
	if status == nil || start == nil || stop == nil || rotate == nil {
		writeErr(w, http.StatusNotImplemented, errors.New("this process has no toggleable phone host"))
		return nil, nil, nil, nil, false
	}
	return status, start, stop, rotate, true
}

func (s *Server) phoneHostStatus(w http.ResponseWriter, r *http.Request) {
	status, _, _, onlyStatus := s.getPhoneHost()
	if !loopbackRequest(r) {
		writeErr(w, http.StatusForbidden, errors.New("phone host status is only available on the station loopback"))
		return
	}
	if status == nil || onlyStatus == nil {
		writeJSON(w, http.StatusOK, PhoneHostInfo{Available: false})
		return
	}
	writeJSON(w, http.StatusOK, status())
}

func (s *Server) phoneHostStart(w http.ResponseWriter, r *http.Request) {
	_, start, _, _, ok := s.requirePhoneHost(w, r)
	if !ok {
		return
	}
	info, err := start()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) phoneHostStop(w http.ResponseWriter, r *http.Request) {
	_, _, stop, _, ok := s.requirePhoneHost(w, r)
	if !ok {
		return
	}
	if err := stop(); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) phoneHostRotate(w http.ResponseWriter, r *http.Request) {
	_, _, _, rotate, ok := s.requirePhoneHost(w, r)
	if !ok {
		return
	}
	info, err := rotate()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}
