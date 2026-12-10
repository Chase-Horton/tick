package main

import (
	"errors"
	"flag"
	"fmt"
	"path/filepath"

	"github.com/Chase-Horton/tick/internal/store"
)

func (a *app) project(args []string) error {
	fs := flag.NewFlagSet("project", flag.ContinueOnError)
	yes := fs.Bool("y", false, "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	const use = "usage: tk project add <name> | rename <old> <new> | rm <name> [-y]"
	if len(pos) == 0 {
		return errors.New(use)
	}
	switch {
	case pos[0] == "add" && len(pos) == 2:
		if !store.ValidProjectName(pos[1]) {
			return fmt.Errorf("bad project name %q", pos[1])
		}
		if _, err := a.st.AddProject(pos[1]); err != nil {
			return err
		}
		fmt.Fprintf(a.out, "added project %s\n", pos[1])
	case pos[0] == "rename" && len(pos) == 3:
		if err := a.st.RenameProject(pos[1], pos[2]); err != nil {
			return err
		}
		if err := a.relink(pos[1], pos[2]); err != nil {
			return err
		}
		fmt.Fprintf(a.out, "renamed project %s to %s\n", pos[1], pos[2])
	case pos[0] == "rm" && len(pos) == 2:
		return a.removeProject(pos[1], *yes)
	default:
		return errors.New(use)
	}
	return nil
}

func (a *app) removeProject(name string, yes bool) error {
	v, err := a.load()
	if err != nil {
		return err
	}
	open := 0
	for _, pt := range v.trees {
		if pt.Name == name {
			store.Walk(pt.Roots, func(n *store.Node, _ int) bool {
				if n.Status.Active() {
					open++
				}
				return true
			})
		}
	}
	if open > 0 && !yes {
		if !a.tty {
			return fmt.Errorf("project %s has %d open tasks; pass -y to delete it", name, open)
		}
		if !a.confirm(fmt.Sprintf("delete project %s with %d open tasks?", name, open)) {
			fmt.Fprintln(a.out, "nothing changed")
			return nil
		}
	}
	r, err := a.st.RemoveProject(name)
	if err != nil {
		return err
	}
	n := len(r.Tasks)
	if err := a.relink(name, ""); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "removed project %s; %d task files moved to trash/\n", name, n)
	return nil
}

// relink points links at a renamed project, or drops them when name is "".
func (a *app) relink(old, name string) error {
	found := false
	for _, p := range a.cfg.Links {
		found = found || p == old
	}
	if !found {
		return nil
	}
	return store.UpdateLinks(func(links map[string]string) {
		for k, p := range links {
			switch {
			case p != old:
			case name == "":
				delete(links, k)
			default:
				links[k] = name
			}
		}
	})
}

func (a *app) link(args []string) error {
	if len(args) > 1 {
		return errors.New("usage: tk link [project]")
	}
	sn, err := a.st.Load()
	if err != nil {
		return err
	}
	var name string
	if len(args) == 1 {
		if _, ok := sn.ProjectNamed(args[0]); !ok {
			return fmt.Errorf("no project %q (tk project add %s)", args[0], args[0])
		}
		name = args[0]
	} else {
		if len(sn.Projects) == 0 {
			return errors.New("no projects yet")
		}
		labels := make([]string, len(sn.Projects))
		for i, p := range sn.Projects {
			labels[i] = p.Name
		}
		i, err := a.choose(labels)
		if err != nil {
			return err
		}
		name = labels[i]
	}
	cwd := a.cwd
	err = store.UpdateLinks(func(links map[string]string) {
		for k := range links {
			if a.samePath(k, cwd) {
				delete(links, k)
			}
		}
		links[cwd] = name
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "linked %s to %s\n", cwd, name)
	return nil
}

func (a *app) unlink(args []string) error {
	if len(args) > 0 {
		return errors.New("usage: tk unlink")
	}
	found := false
	for k := range a.cfg.Links {
		found = found || a.samePath(k, a.cwd)
	}
	if !found {
		fmt.Fprintf(a.out, "%s has no link\n", a.cwd)
		return nil
	}
	err := store.UpdateLinks(func(links map[string]string) {
		for k := range links {
			if a.samePath(k, a.cwd) {
				delete(links, k)
			}
		}
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "unlinked %s\n", a.cwd)
	return nil
}

// samePath reports whether a link key names dir; keys may start with ~.
func (a *app) samePath(key, dir string) bool { return store.LinkPath(key) == filepath.Clean(dir) }

func (a *app) export(args []string) error {
	if len(args) > 0 {
		return errors.New("usage: tk export")
	}
	b, err := a.st.Export()
	if err != nil {
		return err
	}
	_, err = a.out.Write(b)
	return err
}
