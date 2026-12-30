package server

import (
	"errors"
	"net/http"

	"invc/internal/store"
)

func (s *Server) projectComponents(w http.ResponseWriter, r *http.Request) {
	pid, err := pathInt(r, "pid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	list, err := s.St.ProjectComponents(r.Context(), pid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) putProjectComponent(w http.ResponseWriter, r *http.Request) {
	pid, err := pathInt(r, "pid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	child, err := pathInt(r, "child")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		Qty int `json:"qty"`
	}
	if err := readJSON(w, r, &body, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.St.SetProjectComponent(r.Context(), pid, child, body.Qty); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	list, err := s.St.ProjectComponents(r.Context(), pid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) deleteProjectComponent(w http.ResponseWriter, r *http.Request) {
	pid, err := pathInt(r, "pid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	child, err := pathInt(r, "child")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.St.RemoveProjectComponent(r.Context(), pid, child); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, err)
		} else {
			writeErr(w, http.StatusBadRequest, err)
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
