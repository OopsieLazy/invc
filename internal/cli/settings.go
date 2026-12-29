package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"invc/internal/config"
	"invc/internal/store"
)

// Settings is the small editable document shared by the CLI, the station
// settings menu and the vim/nano-style text editor. Database-backed values live
// in meta under "settings.<key>" (or the existing shop_name key), department
// labels live in the depts table, and operator is the local `who` config.

type settingSpec struct {
	key  string
	def  string
	kind string // prompt | page_size | text | color
}

var uiSettingSpecs = []settingSpec{
	{"ui.prompt", "{operator}@{shop}>", "prompt"},
	{"ui.page_size", "100", "page_size"},
	{"ui.title", "Command Prompt - INVC", "text"},
	{"ui.color.bg", "#000000", "color"},
	{"ui.color.fg", "#cccccc", "color"},
	{"ui.color.dim", "#808080", "color"},
	{"ui.color.bright", "#ffffff", "color"},
	{"ui.color.accent", "#f2f2f2", "color"},
	{"ui.color.green", "#9ccc65", "color"},
	{"ui.color.yellow", "#f9f1a5", "color"},
	{"ui.color.red", "#f14c4c", "color"},
	{"ui.color.title_bg", "#0c0c0c", "color"},
	{"ui.color.title_fg", "#cccccc", "color"},
	{"ui.color.title_border", "#333333", "color"},
	{"ui.color.scroll_track", "#1f1f1f", "color"},
	{"ui.color.scroll_thumb", "#7a7a7a", "color"},
}

func findUISetting(key string) (settingSpec, bool) {
	for _, s := range uiSettingSpecs {
		if s.key == key {
			return s, true
		}
	}
	return settingSpec{}, false
}

func validHexColor(s string) bool {
	if len(s) != 4 && len(s) != 7 {
		return false
	}
	if s[0] != '#' {
		return false
	}
	for _, r := range s[1:] {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

func settingsMetaKey(key string) string { return "settings." + key }

func (a *App) cmdSettings(args []string) error {
	if len(args) == 0 || strings.EqualFold(args[0], "list") || strings.EqualFold(args[0], "show") {
		return a.printSettings()
	}
	switch strings.ToLower(args[0]) {
	case "get":
		if len(args) != 2 {
			return errors.New("usage: settings get <key>")
		}
		v, err := a.getSetting(args[1])
		if err != nil {
			return err
		}
		a.println(v)
		return nil
	case "set":
		if len(args) < 2 {
			return errors.New("usage: settings set <key> <value>")
		}
		key := args[1]
		value := strings.Join(args[2:], " ")
		if err := a.setSetting(key, value); err != nil {
			return err
		}
		v, err := a.getSetting(key)
		if err != nil {
			return err
		}
		a.printf("%s = %s\n", key, v)
		return nil
	}
	return errors.New("usage: settings [list] | settings get <key> | settings set <key> <value>")
}

func (a *App) printSettings() error {
	a.println("# INVC settings - edit values after '='; blank lines and # comments are ignored")
	shop, err := a.St.Meta(a.ctx(), "shop_name")
	if err != nil {
		return err
	}
	a.printf("shop_name = %s\n", shop)
	a.printf("operator = %s\n", a.Cfg.Operator)
	for _, sp := range uiSettingSpecs {
		v, err := a.St.Meta(a.ctx(), settingsMetaKey(sp.key))
		if err != nil {
			return err
		}
		if v == "" {
			v = sp.def
		}
		a.printf("%s = %s\n", sp.key, v)
	}
	depts, err := a.St.Depts(a.ctx())
	if err != nil {
		return err
	}
	labels := make([]string, 10)
	for _, d := range depts {
		if d.N >= 0 && d.N < 10 {
			labels[d.N] = d.Label
		}
	}
	for n := 0; n < 10; n++ {
		a.printf("dept.%d = %s\n", n, labels[n])
	}
	return nil
}

func (a *App) getSetting(key string) (string, error) {
	key = strings.TrimSpace(key)
	switch key {
	case "shop_name":
		return a.St.Meta(a.ctx(), "shop_name")
	}
	if key == "operator" {
		return a.Cfg.Operator, nil
	}
	if strings.HasPrefix(key, "dept.") {
		n, err := strconv.Atoi(strings.TrimPrefix(key, "dept."))
		if err != nil || n < 0 || n > 9 {
			return "", fmt.Errorf("department key must be dept.0 .. dept.9, got %q", key)
		}
		depts, err := a.St.Depts(a.ctx())
		if err != nil {
			return "", err
		}
		for _, d := range depts {
			if d.N == n {
				return d.Label, nil
			}
		}
		return "", nil
	}
	sp, ok := findUISetting(key)
	if !ok {
		return "", fmt.Errorf("unknown setting %q (try: settings)", key)
	}
	v, err := a.St.Meta(a.ctx(), settingsMetaKey(key))
	if err != nil {
		return "", err
	}
	if v == "" {
		return sp.def, nil
	}
	return v, nil
}

func (a *App) setSetting(key, value string) error {
	key = strings.TrimSpace(key)
	if strings.ContainsAny(key, "\r\n") {
		return errors.New("invalid setting key")
	}
	value = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(value, "\r", ""), "\n", ""))
	switch key {
	case "shop_name":
		if utf8.RuneCountInString(value) > 80 {
			return errors.New("shop_name is too long (max 80 characters)")
		}
		return a.St.SetMeta(a.ctx(), "shop_name", value)
	case "operator":
		name := store.CleanOperator(value)
		a.Cfg.Operator = name
		if err := config.Save(a.Cfg); err != nil {
			return err
		}
		return nil
	}
	if strings.HasPrefix(key, "dept.") {
		n, err := strconv.Atoi(strings.TrimPrefix(key, "dept."))
		if err != nil || n < 0 || n > 9 {
			return fmt.Errorf("department key must be dept.0 .. dept.9, got %q", key)
		}
		if value == "" {
			return errors.New("department name cannot be empty")
		}
		if utf8.RuneCountInString(value) > 80 {
			return errors.New("department name is too long (max 80 characters)")
		}
		return a.St.SetDept(a.ctx(), n, value)
	}
	sp, ok := findUISetting(key)
	if !ok {
		return fmt.Errorf("unknown setting %q (try: settings)", key)
	}
	switch sp.kind {
	case "prompt":
		if value == "" {
			return errors.New("prompt cannot be empty")
		}
		if utf8.RuneCountInString(value) > 80 {
			return errors.New("prompt is too long (max 80 characters)")
		}
	case "page_size":
		n, err := strconv.Atoi(value)
		if err != nil || n < 10 || n > 500 {
			return fmt.Errorf("ui.page_size must be 10-500, got %q", value)
		}
		value = strconv.Itoa(n)
	case "text":
		if value == "" {
			return fmt.Errorf("%s cannot be empty", key)
		}
		if utf8.RuneCountInString(value) > 80 {
			return fmt.Errorf("%s is too long (max 80 characters)", key)
		}
	case "color":
		if !validHexColor(value) {
			return fmt.Errorf("%s must be a #rgb or #rrggbb color, got %q", key, value)
		}
		value = strings.ToLower(value)
	}
	return a.St.SetMeta(a.ctx(), settingsMetaKey(key), value)
}
