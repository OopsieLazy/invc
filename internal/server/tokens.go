package server

import (
	"errors"
	"net/http"
	"strconv"

	"invc/internal/store"
)

func (s *Server) listTokens(w http.ResponseWriter, r *http.Request) {
	list, err := s.St.APITokens(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) createToken(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
		Role string `json:"role"`
	}
	if err := readJSON(w, r, &body, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	tok, secret, err := s.St.CreateAPIToken(r.Context(), body.Name, body.Role)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": tok.ID, "name": tok.Name, "role": tok.Role,
		"created_at": tok.CreatedAt, "secret": secret,
	})
}

func (s *Server) revokeToken(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, errors.New("token id must be positive"))
		return
	}
	if err := s.St.RevokeAPIToken(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, err)
		} else {
			writeErr(w, http.StatusBadRequest, err)
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}
