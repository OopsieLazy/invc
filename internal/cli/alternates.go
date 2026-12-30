package cli

import (
	"errors"
	"fmt"
	"strings"
)

// cmdAlternate manages explicit substitute parts for shortages:
//
//	alternate <C-ID>                    list alternates
//	alternate add <C-ID> <alt C-ID>     link a substitute
//	alternate rm <C-ID> <alt C-ID>      unlink (undo restores)
func (a *App) cmdAlternate(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: alternate <C-ID> | alternate add|rm <C-ID> <alt C-ID>")
	}
	if len(args) == 1 {
		it, err := a.resolveItem(args[0])
		if err != nil {
			return err
		}
		alts, err := a.St.Alternates(a.ctx(), it.CID)
		if err != nil {
			return err
		}
		if len(alts) == 0 {
			a.printf("%s %s has no alternates \u2014 alternate add %s <C-ID>\n", cidStr(it.CID), it.Name, cidStr(it.CID))
			return nil
		}
		a.printf("%s %s alternates:\n", cidStr(it.CID), it.Name)
		for _, alt := range alts {
			a.printf("  %s  %04d  qty %-4d  %s\n", cidStr(alt.CID), alt.Bin, alt.Qty, alt.Name)
		}
		return nil
	}
	if len(args) != 3 {
		return errors.New("usage: alternate <C-ID> | alternate add|rm <C-ID> <alt C-ID>")
	}
	verb := strings.ToLower(args[0])
	it, err := a.resolveItem(args[1])
	if err != nil {
		return err
	}
	alt, err := a.resolveItem(args[2])
	if err != nil {
		return err
	}
	switch verb {
	case "add", "+":
		if err := a.St.AddAlternate(a.ctx(), it.CID, alt.CID); err != nil {
			return err
		}
		a.printf("%s %s is now an alternate for %s %s\n", cidStr(alt.CID), alt.Name, cidStr(it.CID), it.Name)
		return nil
	case "rm", "remove", "del":
		if err := a.St.RemoveAlternate(a.ctx(), it.CID, alt.CID); err != nil {
			return err
		}
		a.printf("removed alternate %s from %s \u2014 undo restores it\n", cidStr(alt.CID), cidStr(it.CID))
		return nil
	default:
		return fmt.Errorf("unknown alternate action %q (use add or rm)", args[0])
	}
}
