package server

import (
	"context"
	_ "embed"
	"errors"
	"net/http"
	"strings"
)

//go:embed app.html
var appHTML string

// CommandExecutor runs a command line through the CLI's own dispatcher. The
// embedded station window uses it so it shares the exact parser/commands with
// the terminal rather than reimplementing the language in JavaScript.
type CommandExecutor interface {
	ExecuteCommand(ctx context.Context, line string) (string, error)
}

func (s *Server) appPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// Never let a stale window profile cache an old embedded UI.
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(appHTML))
}

func (s *Server) runCommand(w http.ResponseWriter, r *http.Request) {
	if s.Commander == nil {
		writeErr(w, http.StatusNotImplemented, errors.New("command execution is not available on this server"))
		return
	}
	var body struct {
		Input string `json:"input"`
	}
	if err := readJSON(w, r, &body, 16<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	input := strings.TrimSpace(body.Input)
	if input == "" {
		writeErr(w, http.StatusBadRequest, errors.New("empty command"))
		return
	}
	output, err := s.Commander.ExecuteCommand(r.Context(), input)
	resp := map[string]any{"ok": err == nil, "output": output}
	if err != nil {
		resp["error"] = err.Error()
	}
	if stats, statErr := s.St.Stats(r.Context()); statErr == nil {
		resp["stats"] = stats
	}
	writeJSON(w, http.StatusOK, resp)
}
