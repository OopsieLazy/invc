package cli

import (
	"bytes"
	"context"
	"fmt"
	"strings"
)

// ExecuteCommand runs one command line through the normal CLI dispatcher and
// returns its captured text output. It is the bridge used by the embedded
// station app window (`POST /api/v1/command`), so the graphical command window
// and the terminal share exactly the same parser/behaviour rather than a second
// reimplementation in JavaScript.
func (a *App) ExecuteCommand(ctx context.Context, line string) (string, error) {
	line = strings.TrimSpace(line)
	if line == "" {
		return "", nil
	}
	args, err := SplitArgs(line)
	if err != nil {
		return "", err
	}
	if len(args) == 0 {
		return "", nil
	}
	switch strings.ToLower(args[0]) {
	case "exit", "quit", ":q":
		return "", fmt.Errorf("close the station window or press Ctrl+C in the station process to stop")
	case "serve", "daemon", "host", "station", "app", "gui", "window", "kiosk",
		"fullscreen", "tui", "shell", "repl":
		return "", fmt.Errorf("%s is not available inside the station window (it already owns the server)", args[0])
	}

	a.execMu.Lock()
	defer a.execMu.Unlock()

	oldOut, oldIn, oldTTY, oldCtx := a.Out, a.In, a.IsTTY, a.reqCtx
	var buf bytes.Buffer
	a.Out = &buf
	a.reqCtx = ctx
	// Interactive commands such as bare `scan` must not block on the server's
	// stdin; tell them this is an interactive UI so they return a usage message.
	a.IsTTY = true
	defer func() {
		a.Out, a.In, a.IsTTY, a.reqCtx = oldOut, oldIn, oldTTY, oldCtx
	}()

	execErr := a.Exec(args)
	out := strings.TrimRight(buf.String(), "\r\n")
	return out, execErr
}
