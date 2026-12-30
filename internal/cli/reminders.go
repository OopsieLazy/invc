package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func (a *App) cmdRemind(args []string) error {
	if len(args) == 0 || strings.EqualFold(args[0], "list") {
		list, err := a.St.Reminders(a.ctx(), false)
		if err != nil {
			return err
		}
		if len(list) == 0 {
			a.println("no reminders (add: remind add \"reorder solder\" --due 2026-12-30T09:00)")
			return nil
		}
		now := time.Now().UnixMilli()
		for _, r := range list {
			mark := " "
			if r.DueAt <= now {
				mark = "!"
			}
			a.printf("%s #%d  %s  %s\n", mark, r.ID, time.UnixMilli(r.DueAt).Format("2006-01-02 15:04"), r.Text)
		}
		return nil
	}
	switch strings.ToLower(args[0]) {
	case "done", "complete":
		if len(args) != 2 {
			return errors.New("usage: remind done <id>")
		}
		id, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil || id <= 0 {
			return fmt.Errorf("reminder id must be a positive number, got %q", args[1])
		}
		if err := a.St.DoneReminder(a.ctx(), id); err != nil {
			return err
		}
		a.printf("reminder %d done (undo restores it)\n", id)
		return nil
	case "add":
		rest := args[1:]
		due := time.Now()
		var words []string
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--due", "-d":
				if i+1 >= len(rest) {
					return errors.New("--due needs a timestamp like 2026-12-30T09:00")
				}
				i++
				t, err := parseReminderTime(rest[i])
				if err != nil {
					return err
				}
				due = t
			case "--in":
				if i+1 >= len(rest) {
					return errors.New("--in needs a duration like 2h or 30m")
				}
				i++
				d, err := time.ParseDuration(rest[i])
				if err != nil || d < 0 {
					return fmt.Errorf("--in must be a duration like 2h, got %q", rest[i])
				}
				due = time.Now().Add(d)
			default:
				words = append(words, rest[i])
			}
		}
		text := strings.TrimSpace(strings.Join(words, " "))
		if text == "" {
			return errors.New("usage: remind add <text> [--due 2026-12-30T09:00 | --in 2h]")
		}
		r, err := a.St.AddReminder(a.ctx(), text, due.UnixMilli(), nil)
		if err != nil {
			return err
		}
		a.printf("reminder #%d due %s: %s (phone PWA notifications notify when installed over HTTPS)\n",
			r.ID, time.UnixMilli(r.DueAt).Format("2006-01-02 15:04"), r.Text)
		return nil
	}
	return errors.New("usage: remind [list] | remind add <text> [--due timestamp|--in duration] | remind done <id>")
}

func parseReminderTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid reminder time %q (use 2026-12-30T09:00 or RFC3339)", s)
}
