package cli

import (
	"errors"
	"fmt"
	"strings"
)

func (a *App) cmdField(args []string) error {
	if len(args) == 0 || strings.EqualFold(args[0], "list") || strings.EqualFold(args[0], "ls") {
		fields, err := a.St.CustomFields(a.ctx())
		if err != nil {
			return err
		}
		if len(fields) == 0 {
			a.println("no custom fields yet — field add <key> <label>")
			return nil
		}
		for _, f := range fields {
			a.printf("%-16s %s\n", f.Key, f.Label)
		}
		return nil
	}
	switch strings.ToLower(args[0]) {
	case "add", "new", "define":
		if len(args) < 3 {
			return errors.New("usage: field add <key> <label>")
		}
		key := args[1]
		label := strings.TrimSpace(strings.Join(args[2:], " "))
		if err := a.St.SetCustomField(a.ctx(), key, label); err != nil {
			return err
		}
		a.printf("custom field %s = %s\n", strings.ToLower(key), label)
		return nil
	case "show", "get", "for":
		if len(args) != 2 {
			return errors.New("usage: field show <C-ID>")
		}
		return a.showItemFields(args[1])
	case "set":
		if len(args) < 4 {
			return errors.New("usage: field set <C-ID> <key> <value>")
		}
		it, err := a.resolveItem(args[1])
		if err != nil {
			return err
		}
		key := args[2]
		value := strings.Join(args[3:], " ")
		if err := a.St.SetItemField(a.ctx(), it.CID, key, value); err != nil {
			return err
		}
		a.printf("%s %s: %s = %s\n", cidStr(it.CID), it.Name, strings.ToLower(key), value)
		return nil
	case "rm", "remove", "clear", "del", "delete":
		if len(args) != 3 {
			return errors.New("usage: field rm <C-ID> <key>")
		}
		it, err := a.resolveItem(args[1])
		if err != nil {
			return err
		}
		if err := a.St.SetItemField(a.ctx(), it.CID, args[2], ""); err != nil {
			return err
		}
		a.printf("cleared field %s on %s \u2014 undo restores it\n", strings.ToLower(args[2]), cidStr(it.CID))
		return nil
	}
	// Convenience: field <C-ID> shows that item's values.
	if len(args) == 1 {
		return a.showItemFields(args[0])
	}
	return errors.New("usage: field [list] | field add <key> <label> | field show <C-ID> | field set <C-ID> <key> <value> | field rm <C-ID> <key>")
}

func (a *App) showItemFields(ref string) error {
	it, err := a.resolveItem(ref)
	if err != nil {
		return err
	}
	list, err := a.St.ItemFields(a.ctx(), it.CID)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		a.printf("%s %s has no custom fields\n", cidStr(it.CID), it.Name)
		return nil
	}
	for _, f := range list {
		a.printf("%s %s: %s\n", f.Label, "("+f.Key+")", f.Value)
	}
	return nil
}

func (a *App) cmdTag(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: tag <C-ID> [add|rm <tag>]")
	}
	verb := ""
	var ref, tag string
	switch strings.ToLower(args[0]) {
	case "add", "rm", "remove", "del", "delete":
		if len(args) != 3 {
			return fmt.Errorf("usage: tag %s <C-ID> <tag>", args[0])
		}
		verb, ref, tag = strings.ToLower(args[0]), args[1], args[2]
	default:
		if len(args) == 1 {
			ref = args[0]
		} else if len(args) == 3 && (strings.EqualFold(args[1], "add") || strings.EqualFold(args[1], "rm") || strings.EqualFold(args[1], "remove") || strings.EqualFold(args[1], "del") || strings.EqualFold(args[1], "delete")) {
			ref, verb, tag = args[0], strings.ToLower(args[1]), args[2]
		} else {
			return errors.New("usage: tag <C-ID> | tag <C-ID> add|rm <tag>")
		}
	}
	it, err := a.resolveItem(ref)
	if err != nil {
		return err
	}
	switch verb {
	case "":
		tags, err := a.St.Tags(a.ctx(), it.CID)
		if err != nil {
			return err
		}
		if len(tags) == 0 {
			a.printf("%s %s has no tags \u2014 tag %s add <tag>\n", cidStr(it.CID), it.Name, cidStr(it.CID))
			return nil
		}
		a.printf("%s %s: %s\n", cidStr(it.CID), it.Name, strings.Join(tags, " "))
		return nil
	case "add":
		if err := a.St.AddTag(a.ctx(), it.CID, tag); err != nil {
			return err
		}
		a.printf("tagged %s with %s\n", cidStr(it.CID), strings.ToLower(strings.TrimPrefix(tag, "#")))
		return nil
	default:
		if err := a.St.RemoveTag(a.ctx(), it.CID, tag); err != nil {
			return err
		}
		a.printf("removed tag %s from %s \u2014 undo restores it\n", strings.ToLower(strings.TrimPrefix(tag, "#")), cidStr(it.CID))
		return nil
	}
}
