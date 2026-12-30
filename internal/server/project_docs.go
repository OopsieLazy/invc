package server

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"invc/internal/store"
)

func (s *Server) listProjectDocs(w http.ResponseWriter, r *http.Request) {
	pid, err := pathInt(r, "pid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	list, err := s.St.ProjectDocs(r.Context(), pid)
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

func (s *Server) addProjectDoc(w http.ResponseWriter, r *http.Request) {
	pid, err := pathInt(r, "pid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		Name string `json:"name"`
		Mime string `json:"mime"`
		Data string `json:"data"`
	}
	if err := readJSON(w, r, &body, 12<<20); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	data, err := base64.StdEncoding.DecodeString(body.Data)
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("data must be base64"))
		return
	}
	sniff := strings.TrimSpace(strings.Split(http.DetectContentType(data), ";")[0])
	if sniff == "text/html" || strings.Contains(sniff, "svg") || strings.Contains(sniff, "javascript") || strings.Contains(sniff, "xml") {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("unsupported active attachment type %q", sniff))
		return
	}
	mimeType := strings.TrimSpace(body.Mime)
	if mimeType == "" {
		mimeType = sniff
	}
	a, err := s.St.AddProjectDoc(r.Context(), pid, body.Name, mimeType, data)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, a)
}
