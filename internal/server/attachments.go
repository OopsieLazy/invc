package server

import (
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"strings"

	"invc/internal/store"
)

func (s *Server) listAttachments(w http.ResponseWriter, r *http.Request) {
	cid, err := pathInt(r, "cid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	list, err := s.St.Attachments(r.Context(), cid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) addAttachment(w http.ResponseWriter, r *http.Request) {
	cid, err := pathInt(r, "cid")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		Name string `json:"name"`
		Mime string `json:"mime"`
		Data string `json:"data"` // base64 bytes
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
	if !store.AttachmentAllowedMime(mimeType) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("unsupported attachment type %q", mimeType))
		return
	}
	a, err := s.St.AddAttachment(r.Context(), cid, body.Name, mimeType, data)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

func (s *Server) getAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	a, data, err := s.St.Attachment(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, errors.New("attachment not found"))
		} else {
			writeErr(w, http.StatusInternalServerError, err)
		}
		return
	}
	cd := mime.FormatMediaType("attachment", map[string]string{"filename": a.Name})
	w.Header().Set("Content-Type", a.Mime)
	w.Header().Set("Content-Disposition", cd)
	w.Header().Set("X-Invc-Name", a.Name)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
	_, _ = w.Write(data)
}

func (s *Server) deleteAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.St.DeleteAttachment(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, errors.New("attachment not found"))
		} else {
			writeErr(w, http.StatusInternalServerError, err)
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
