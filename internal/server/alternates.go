package server

import (
	"errors"
	"net/http"

	"invc/internal/store"
)

func (s *Server) listAlternates(w http.ResponseWriter, r *http.Request) {
	cid, err := pathInt(r, "cid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	list, err := s.St.Alternates(r.Context(), cid)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, err)
		} else {
			writeErr(w, http.StatusInternalServerError, err)
		}
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) addAlternate(w http.ResponseWriter, r *http.Request) {
	cid, err := pathInt(r, "cid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	alt, err := pathInt(r, "alt")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.St.AddAlternate(r.Context(), cid, alt); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	list, err := s.St.Alternates(r.Context(), cid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) removeAlternate(w http.ResponseWriter, r *http.Request) {
	cid, err := pathInt(r, "cid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	alt, err := pathInt(r, "alt")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.St.RemoveAlternate(r.Context(), cid, alt); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, err)
		} else {
			writeErr(w, http.StatusBadRequest, err)
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
