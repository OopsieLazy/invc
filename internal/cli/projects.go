package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"invc/internal/store"
)

func (a *App) findProject(name string) (store.Project, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return store.Project{}, errors.New("which project? give its name")
	}
	ps, err := a.St.Projects(a.ctx())
	if err != nil {
		return store.Project{}, err
	}
	for _, p := range ps {
		if strings.EqualFold(p.Name, name) {
			return p, nil
		}
	}
	var names []string
	for _, p := range ps {
		names = append(names, p.Name)
	}
	if len(names) == 0 {
		return store.Project{}, fmt.Errorf("no project %q (start one with: project new %q)", name, name)
	}
	return store.Project{}, fmt.Errorf("no project %q (have: %s)", name, strings.Join(names, ", "))
}

func parseNeedToken(tok string) (int, bool) {
	t := strings.ToLower(strings.TrimSpace(tok))
	if strings.HasPrefix(t, "x") && allDigits(t[1:]) {
		n, _ := strconv.Atoi(t[1:])
		return n, true
	}
	if strings.HasSuffix(t, "x") && allDigits(t[:len(t)-1]) {
		n, _ := strconv.Atoi(t[:len(t)-1])
		return n, true
	}
	if allDigits(t) {
		n, _ := strconv.Atoi(t)
		return n, true
	}
	return 0, false
}

func (a *App) cmdProject(args []string) error {
	if len(args) == 0 || strings.EqualFold(args[0], "list") || args[0] == "ls" {
		ps, err := a.St.Projects(a.ctx())
		if err != nil {
			return err
		}
		if len(ps) == 0 {
			a.println("no projects yet — project new <name>")
			return nil
		}
		for _, p := range ps {
			active := ""
			if p.Active {
				active = "  [active]"
			}
			a.printf("%s  %-24s  %-10s  %d parts%s\n", fmtProjectRef(p), p.Name, p.Status, p.Parts, active)
		}
		return nil
	}

	switch strings.ToLower(args[0]) {
	case "new", "create", "start":
		name := strings.TrimSpace(strings.Join(args[1:], " "))
		if name == "" {
			return errors.New("usage: project new <name>")
		}
		p, err := a.St.AddProject(a.ctx(), name)
		if err != nil {
			return err
		}
		_ = a.St.SetActiveProject(a.ctx(), p.PID)
		a.printf("started project %s \"%s\" and marked it active\n", fmtProjectRef(p), p.Name)
		return nil
	case "use", "active":
		if len(args) < 2 {
			return errors.New("usage: project use <name>")
		}
		p, err := a.findProject(strings.Join(args[1:], " "))
		if err != nil {
			return err
		}
		if err := a.St.SetActiveProject(a.ctx(), p.PID); err != nil {
			return err
		}
		a.printf("active project: %s \"%s\"\n", fmtProjectRef(p), p.Name)
		return nil
	case "add", "+":
		if len(args) < 3 {
			return errors.New("usage: project add \"<name>\" <C-ID|bin> [need]")
		}
		p, err := a.findProject(args[1])
		if err != nil {
			return err
		}
		rest := args[2:]
		need := 1
		ref := rest[0]
		if len(rest) >= 2 {
			if n, ok := parseNeedToken(rest[1]); ok {
				need = n
			} else if n, ok := parseNeedToken(rest[0]); ok {
				need, ref = n, rest[1]
			} else {
				return fmt.Errorf("need must be a positive quantity, got %q", rest[1])
			}
		}
		if need < 1 {
			return errors.New("need must be at least 1")
		}
		it, err := a.resolveItem(ref)
		if err != nil {
			return err
		}
		if err := a.St.SetBomLine(a.ctx(), p.PID, it.CID, need); err != nil {
			return err
		}
		a.printf("%s \"%s\": need %d x %s %s\n", fmtProjectRef(p), p.Name, need, cidStr(it.CID), it.Name)
		return nil
	case "sub", "subassembly", "component", "link":
		if len(args) < 3 {
			return errors.New("usage: project component \"<parent>\" \"<child>\" [qty]")
		}
		p, err := a.findProject(args[1])
		if err != nil {
			return err
		}
		rest := args[2:]
		need := 1
		if len(rest) >= 2 {
			if n, ok := parseNeedToken(rest[1]); ok {
				need = n
			} else {
				return fmt.Errorf("qty must be a positive quantity, got %q", rest[1])
			}
		}
		child, err := a.findProject(rest[0])
		if err != nil {
			return err
		}
		if need < 1 {
			return errors.New("qty must be at least 1")
		}
		if err := a.St.SetProjectComponent(a.ctx(), p.PID, child.PID, need); err != nil {
			return err
		}
		a.printf("%s \"%s\": uses %d x subassembly %s \"%s\"\n", fmtProjectRef(p), p.Name, need, fmtProjectRef(child), child.Name)
		return nil
	case "unlink", "uncomponent":
		if len(args) < 3 {
			return errors.New("usage: project unlink \"<parent>\" \"<child>\"")
		}
		p, err := a.findProject(args[1])
		if err != nil {
			return err
		}
		child, err := a.findProject(strings.Join(args[2:], " "))
		if err != nil {
			return err
		}
		if err := a.St.RemoveProjectComponent(a.ctx(), p.PID, child.PID); err != nil {
			return err
		}
		a.printf("removed subassembly %s from %s \"%s\"\n", fmtProjectRef(child), fmtProjectRef(p), p.Name)
		return nil
	case "rm", "remove", "rm-part":
		if len(args) < 3 {
			return errors.New("usage: project rm \"<name>\" <C-ID|bin>")
		}
		p, err := a.findProject(args[1])
		if err != nil {
			return err
		}
		it, err := a.resolveItem(strings.Join(args[2:], " "))
		if err != nil {
			return err
		}
		if err := a.St.RemoveBomLine(a.ctx(), p.PID, it.CID); err != nil {
			return err
		}
		a.printf("removed %s from %s \"%s\"\n", cidStr(it.CID), fmtProjectRef(p), p.Name)
		return nil
	case "del", "delete":
		if len(args) < 2 {
			return errors.New("usage: project del <name>")
		}
		p, err := a.findProject(strings.Join(args[1:], " "))
		if err != nil {
			return err
		}
		if err := a.St.DeleteProject(a.ctx(), p.PID); err != nil {
			return err
		}
		a.printf("deleted project %s \"%s\" — undo restores it and its parts list\n", fmtProjectRef(p), p.Name)
		return nil
	case "done", "finish":
		if len(args) < 2 {
			return errors.New("usage: project done <name>")
		}
		p, err := a.findProject(strings.Join(args[1:], " "))
		if err != nil {
			return err
		}
		out, err := a.St.UpdateProject(a.ctx(), p.PID, map[string]any{"status": "done"})
		if err != nil {
			return err
		}
		a.printf("project %s \"%s\" marked %s\n", fmtProjectRef(out), out.Name, out.Status)
		return nil
	case "rename":
		if len(args) < 3 {
			return errors.New("usage: project rename <old name> <new name>")
		}
		// With quoted names this is exactly two arguments after "rename".
		p, err := a.findProject(args[1])
		if err != nil {
			return err
		}
		newName := strings.TrimSpace(strings.Join(args[2:], " "))
		out, err := a.St.UpdateProject(a.ctx(), p.PID, map[string]any{"name": newName})
		if err != nil {
			return err
		}
		a.printf("renamed project %s to \"%s\"\n", fmtProjectRef(out), out.Name)
		return nil
	case "note", "notes":
		if len(args) < 3 {
			return errors.New("usage: project note <name> <text>")
		}
		p, err := a.findProject(args[1])
		if err != nil {
			return err
		}
		out, err := a.St.UpdateProject(a.ctx(), p.PID, map[string]any{"notes": strings.Join(args[2:], " ")})
		if err != nil {
			return err
		}
		a.printf("notes saved on %s \"%s\"\n", fmtProjectRef(out), out.Name)
		return nil
	case "doc", "docs", "gallery":
		if len(args) < 2 {
			return errors.New("usage: project doc <name> [file | rm <doc-id>]")
		}
		p, err := a.findProject(args[1])
		if err != nil {
			return err
		}
		if len(args) == 2 {
			docs, err := a.St.ProjectDocs(a.ctx(), p.PID)
			if err != nil {
				return err
			}
			if len(docs) == 0 {
				a.printf("%s \"%s\" has no docs \u2014 add: project doc \"%s\" file.pdf\n", fmtProjectRef(p), p.Name, p.Name)
				return nil
			}
			for _, d := range docs {
				a.printf("#%-4d %-28s %-24s %d bytes\n", d.ID, d.Name, d.Mime, d.Bytes)
			}
			return nil
		}
		if strings.EqualFold(args[2], "rm") || strings.EqualFold(args[2], "remove") || strings.EqualFold(args[2], "del") {
			if len(args) != 4 {
				return errors.New("usage: project doc <name> rm <doc-id>")
			}
			id, err := strconv.ParseInt(args[3], 10, 64)
			if err != nil || id <= 0 {
				return fmt.Errorf("doc id must be positive, got %q", args[3])
			}
			if err := a.St.DeleteAttachment(a.ctx(), id); err != nil {
				return err
			}
			a.printf("doc %d removed from %s \u2014 undo restores it\n", id, fmtProjectRef(p))
			return nil
		}
		if len(args) != 3 {
			return errors.New("usage: project doc <name> [file | rm <doc-id>]")
		}
		name, mimeType, data, err := readAttachmentFile(args[2])
		if err != nil {
			return err
		}
		doc, err := a.St.AddProjectDoc(a.ctx(), p.PID, name, mimeType, data)
		if err != nil {
			return err
		}
		a.printf("doc #%d %s (%s, %d bytes) added to %s \u2014 undo to remove\n",
			doc.ID, doc.Name, doc.Mime, doc.Bytes, fmtProjectRef(p))
		return nil
	}

	// Default: `project <name>` shows the readiness report.
	p, err := a.findProject(strings.Join(args, " "))
	if err != nil {
		return err
	}
	bom, err := a.St.Bom(a.ctx(), p.PID)
	if err != nil {
		return err
	}
	active := ""
	if p.Active {
		active = "  [active]"
	}
	a.printf("%s  %s  (%s)%s\n", fmtProjectRef(p), p.Name, p.Status, active)
	if p.Notes != "" {
		a.printf("  %s\n", p.Notes)
	}
	if comps, cerr := a.St.ProjectComponents(a.ctx(), p.PID); cerr == nil && len(comps) > 0 {
		a.println("  subassemblies:")
		for _, c := range comps {
			a.printf("    %d x P-%03d %s\n", c.Qty, c.ChildPID, c.ChildName)
		}
	}
	if docs, derr := a.St.ProjectDocs(a.ctx(), p.PID); derr == nil && len(docs) > 0 {
		a.printf("  docs: %d (project doc \"%s\")\n", len(docs), p.Name)
	}
	if len(bom) == 0 {
		a.println("  no parts yet — project add \"" + p.Name + "\" <C-ID|bin> <need>")
		return nil
	}
	ready := 0
	for _, l := range bom {
		status := "ok"
		if l.Have < l.Need {
			status = fmt.Sprintf("SHORT %d", l.Need-l.Have)
		} else {
			ready++
		}
		a.printf("  need %-4d have %-4d %-10s %04d  %s  %s\n",
			l.Need, l.Have, status, l.Bin, cidStr(l.CID), l.Name)
	}
	a.printf("  ready: %d/%d lines (%d%%)\n", ready, len(bom), ready*100/len(bom))
	return nil
}

func fmtProjectRef(p store.Project) string { return fmt.Sprintf("P-%03d", p.PID) }

func (a *App) cmdBuild(args []string) error {
	rest, partial := takeBoolFlag(args, "partial")
	name := strings.TrimSpace(strings.Join(rest, " "))
	var p store.Project
	var err error
	if name == "" {
		ps, perr := a.St.Projects(a.ctx())
		if perr != nil {
			return perr
		}
		found := false
		for _, candidate := range ps {
			if candidate.Active {
				p, found = candidate, true
				break
			}
		}
		if !found {
			return errors.New("usage: build <project name> [--partial] (or mark one active with: project use <name>)")
		}
	} else {
		p, err = a.findProject(name)
		if err != nil {
			return err
		}
	}
	taken, short, err := a.St.BuildProject(a.ctx(), p.PID, partial)
	if store.ErrShort(err) {
		a.printf("not enough stock for %s \"%s\":\n", fmtProjectRef(p), p.Name)
		for _, l := range short {
			a.printf("  short %-4d need %-4d %04d  %s  %s\n",
				l.Need-l.Have, l.Need, l.Bin, cidStr(l.CID), l.Name)
		}
		return errors.New("build refused — fix shortages, or build --partial to take what is there")
	}
	if err != nil {
		return err
	}
	a.printf("built %s \"%s\": took %d pieces\n", fmtProjectRef(p), p.Name, taken)
	a.println("undo puts every piece back and restores the project status")
	return nil
}

func (a *App) cmdActive() error {
	ps, err := a.St.Projects(a.ctx())
	if err != nil {
		return err
	}
	for _, p := range ps {
		if p.Active {
			a.printf("active: %s  %s  (%s)\n", fmtProjectRef(p), p.Name, p.Status)
			return nil
		}
	}
	a.println("no active project (project use <name>)")
	return nil
}
