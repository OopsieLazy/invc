package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// cmdToken manages scoped API tokens. The secret is shown exactly once at
// creation; listings only show metadata and revoked state.
//
//	token [list]                         list tokens
//	token add <name> [--role readonly|editor|admin]
//	token revoke <id>
func (a *App) cmdToken(args []string) error {
	if len(args) == 0 || strings.EqualFold(args[0], "list") || strings.EqualFold(args[0], "ls") {
		list, err := a.St.APITokens(a.ctx())
		if err != nil {
			return err
		}
		if len(list) == 0 {
			a.println("no API tokens yet — token add <name> --role readonly|editor|admin")
			return nil
		}
		for _, t := range list {
			state := "active"
			if t.RevokedAt != nil {
				state = "revoked " + fmtTime(*t.RevokedAt)
			}
			a.printf("#%-4d %-8s %-28s %-8s created %s\n",
				t.ID, t.Role, t.Name, state, fmtTime(t.CreatedAt))
		}
		return nil
	}
	switch strings.ToLower(args[0]) {
	case "add", "new", "create":
		if len(args) < 2 {
			return errors.New("usage: token add <name> [--role readonly|editor|admin]")
		}
		rest := args[1:]
		role := "editor"
		var nameParts []string
		for i := 0; i < len(rest); i++ {
			arg := rest[i]
			if arg == "--role" || arg == "-role" {
				if i+1 >= len(rest) {
					return errors.New("--role needs readonly, editor or admin")
				}
				role = rest[i+1]
				i++
				continue
			}
			if strings.HasPrefix(arg, "--role=") {
				role = strings.TrimPrefix(arg, "--role=")
				continue
			}
			nameParts = append(nameParts, arg)
		}
		name := strings.TrimSpace(strings.Join(nameParts, " "))
		if name == "" {
			return errors.New("usage: token add <name> [--role readonly|editor|admin]")
		}
		tok, secret, err := a.St.CreateAPIToken(a.ctx(), name, role)
		if err != nil {
			return err
		}
		a.printf("token #%d %q (%s) created\n", tok.ID, tok.Name, tok.Role)
		a.printf("secret (shown once, save it now): %s\n", secret)
		return nil
	case "revoke", "rm", "del", "delete":
		if len(args) != 2 {
			return errors.New("usage: token revoke <id>")
		}
		id, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil || id <= 0 {
			return fmt.Errorf("token id must be positive, got %q", args[1])
		}
		if err := a.St.RevokeAPIToken(a.ctx(), id); err != nil {
			return err
		}
		a.printf("token #%d revoked — undo restores it\n", id)
		return nil
	}
	return errors.New("usage: token [list] | token add <name> [--role readonly|editor|admin] | token revoke <id>")
}
