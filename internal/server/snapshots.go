package server

import (
	"errors"
	"net/http"

	"invc/internal/store"
)

func (s *Server) snapshotDir() (string, error) {
	if s.DataDir == "" {
		return "", errors.New("snapshots need a server data directory")
	}
	return store.SnapshotDir(s.DataDir), nil
}

func (s *Server) listSnapshots(w http.ResponseWriter, r *http.Request) {
	dir, err := s.snapshotDir()
	if err != nil {
		writeErr(w, http.StatusNotImplemented, err)
		return
	}
	list, err := store.SnapshotList(dir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) createSnapshot(w http.ResponseWriter, r *http.Request) {
	dir, err := s.snapshotDir()
	if err != nil {
		writeErr(w, http.StatusNotImplemented, err)
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := readJSON(w, r, &body, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	info, err := store.SnapshotCreate(r.Context(), dir, body.Name, s.St.Backup)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, info)
}

func (s *Server) verifySnapshot(w http.ResponseWriter, r *http.Request) {
	dir, err := s.snapshotDir()
	if err != nil {
		writeErr(w, http.StatusNotImplemented, err)
		return
	}
	var body struct {
		Ref string `json:"ref"`
	}
	if err := readJSON(w, r, &body, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	path, info, err := store.ResolveSnapshot(dir, body.Ref)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	verified, err := store.VerifySnapshotFile(path, &info)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, verified)
}

func (s *Server) rollbackUnavailable(w http.ResponseWriter, r *http.Request) {
	writeErr(w, http.StatusConflict, errors.New("rollback is offline-only: stop the station, then run `invc -db <db> rollback <snapshot> --yes` on the database host (a safety backup is taken first)"))
}
