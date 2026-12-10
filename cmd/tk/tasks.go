package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/Chase-Horton/tick/internal/form"
	"github.com/Chase-Horton/tick/internal/store"
)

// view is one load of the database with its trees, for listing and lookups.
type view struct {
	*store.Snapshot
	trees []*store.ProjectTree
	nodes map[store.ID]*store.Node
	names map[store.ID]string // project id to name
}

func (a *app) load() (*view, error) { return a.view(a.st.Load()) }

func (a *app) loadProject(id store.ID) (*view, error) { return a.view(a.st.LoadProject(id)) }

func (a *app) view(sn *store.Snapshot, err error) (*view, error) {
	if err != nil {
		return nil, err
	}
	v := &view{Snapshot: sn, trees: sn.Trees(), nodes: map[store.ID]*store.Node{}, names: map[store.ID]string{}}
	for _, pt := range v.trees {
		v.names[pt.ID] = pt.Name
		store.Walk(pt.Roots, func(n *store.Node, _ int) bool {
			v.nodes[n.ID] = n
			return true
		})
	}
	return v, nil
}

// title names a task for output, or "(deleted)".
func (a *app) title(id store.ID) string {
	t, _, err := a.st.Task(id)
	if err != nil {
		return "(deleted)"
	}
	return t.Title
}

// pick finds a task (exact id first, else a case-insensitive substring of an
// open task's title, else the numbered picker) and loads its project.
func (a *app) pick(args []string) (*view, *store.Node, error) {
	q := strings.Join(args, " ")
	if id, ok := store.ParseID(q); ok {
		t, _, err := a.st.Task(id)
		if err == nil {
			return a.within(t.Project, id)
		}
		if !errors.Is(err, store.ErrNotFound) {
			return nil, nil, err
		}
	}
	all, err := a.st.ActiveTasks()
	if err != nil {
		return nil, nil, err
	}
	var hits []store.Hit
	lq := strings.ToLower(q)
	for _, h := range all {
		if strings.Contains(strings.ToLower(h.Title), lq) {
			hits = append(hits, h)
		}
	}
	switch {
	case len(hits) == 0 && q == "":
		return nil, nil, errors.New("no open tasks")
	case len(hits) == 0:
		return nil, nil, fmt.Errorf("no open task matches %q", q)
	case len(hits) == 1 && q != "":
		return a.within(hits[0].Project, hits[0].ID)
	}
	labels := make([]string, len(hits))
	for i, h := range hits {
		labels[i] = h.Title + "  " + a.dim(h.ProjectName)
	}
	i, err := a.choose(labels)
	if err != nil {
		return nil, nil, err
	}
	return a.within(hits[i].Project, hits[i].ID)
}

func (a *app) within(project, id store.ID) (*view, *store.Node, error) {
	v, err := a.loadProject(project)
	if err != nil {
		return nil, nil, err
	}
	return v, v.nodes[id], nil
}

func (a *app) chooseNode(v *view, ns []*store.Node) (*store.Node, error) {
	labels := make([]string, len(ns))
	for i, n := range ns {
		labels[i] = n.Title + "  " + a.dim(v.names[n.Project])
	}
	i, err := a.choose(labels)
	if err != nil {
		return nil, err
	}
	return ns[i], nil
}

func (a *app) add(args []string) error {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	project := fs.String("p", "", "")
	parent := fs.String("u", "", "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	defProject, ok := a.linked()
	if !ok {
		defProject = "inbox"
	}
	if len(pos) == 0 && *project == "" && *parent == "" {
		if !a.tty {
			return errors.New(`usage: tk add title words [-p proj] [!h] [due:<date>] [@<date>] [#tag]... (the form needs a terminal)`)
		}
		return a.addForm(defProject)
	}
	nt := store.NewTask{Project: *project}
	if nt.Project == "" {
		nt.Project = defProject
	}
	var words []string
	for _, arg := range pos {
		if strings.ContainsAny(arg, "\r\n") {
			return errors.New("a title cannot span lines")
		}
		for _, f := range strings.Fields(arg) {
			if err := store.AddToken(&nt, f, a.today(), &words); err != nil {
				return err
			}
		}
	}
	if len(words) == 0 {
		return errors.New(`usage: tk add title words [-p proj] [-u parent] [!h|!m|!l] [due:<date>] [@<date>] [est:<duration>] [#tag]...`)
	}
	nt.Title = strings.Join(words, " ")
	if *parent != "" {
		v, p, err := a.pick([]string{*parent})
		if err != nil {
			return err
		}
		if *project != "" && v.names[p.Project] != *project {
			return fmt.Errorf("%q is in %s, not %s", p.Title, v.names[p.Project], *project)
		}
		nt.Parent, nt.Project = p.ID, v.names[p.Project]
	}
	if !store.ValidProjectName(nt.Project) {
		return fmt.Errorf("bad project name %q", nt.Project)
	}
	if _, err := a.st.Add(nt, a.now); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "added %s (%s)\n", nt.Title, nt.Project)
	return nil
}

func (a *app) addForm(defProject string) error {
	sn, err := a.st.Load()
	if err != nil {
		return err
	}
	names := make([]string, len(sn.Projects))
	for i, p := range sn.Projects {
		names[i] = p.Name
	}
	r, ok, err := form.Run(form.Input{Fields: form.AddFields, Project: defProject, Projects: names, Today: a.today(), Theme: a.th})
	if err != nil || !ok {
		return err
	}
	nt := store.NewTask{Project: r.Project, Title: r.Name, Priority: r.Priority, Due: r.Due, Estimate: r.Estimate, Description: r.Description}
	if _, err := a.st.Add(nt, a.now); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "added %s (%s)\n", nt.Title, nt.Project)
	return nil
}

func (a *app) done(args []string) error {
	fs := flag.NewFlagSet("done", flag.ContinueOnError)
	yes := fs.Bool("y", false, "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	_, n, err := a.pick(pos)
	if err != nil {
		return err
	}
	open := 0
	store.Walk(n.Children, func(c *store.Node, _ int) bool {
		if c.Status.Active() {
			open++
		}
		return true
	})
	if open > 0 && !*yes {
		q := fmt.Sprintf("also complete %d open subtasks?", open)
		if !a.tty {
			return fmt.Errorf("%q has %d open subtasks; pass -y to complete them too", n.Title, open)
		}
		if !a.confirm(q) {
			fmt.Fprintln(a.out, "nothing changed")
			return nil
		}
	}
	stopped, _, err := a.st.Complete(n.ID, a.now)
	if err != nil {
		return err
	}
	a.reportStop(stopped)
	fmt.Fprintf(a.out, "done %s\n", n.Title)
	return nil
}

func (a *app) reportStop(s *store.Session) {
	if s != nil {
		fmt.Fprintf(a.out, "stopped %s after %s\n", a.title(s.Task), store.HM(s.End.Sub(s.Start)))
	}
}

func (a *app) block(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: tk block <id|query> [reason...]")
	}
	_, n, err := a.pick(args[:1])
	if err != nil {
		return err
	}
	reason := strings.Join(args[1:], " ")
	stopped, err := a.st.Block(n.ID, reason, a.now)
	if err != nil {
		return err
	}
	a.reportStop(stopped)
	if reason != "" {
		reason = ": " + reason
	}
	fmt.Fprintf(a.out, "blocked %s%s\n", n.Title, reason)
	return nil
}

func (a *app) unblock(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: tk unblock <id|query>")
	}
	_, n, err := a.pick(args)
	if err != nil {
		return err
	}
	was, err := a.st.Unblock(n.ID, a.now)
	if err != nil {
		return err
	}
	if !was {
		fmt.Fprintf(a.out, "%s was not blocked\n", n.Title)
		return nil
	}
	fmt.Fprintf(a.out, "unblocked %s\n", n.Title)
	return nil
}

func (a *app) seq(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: tk seq <id|query>")
	}
	_, n, err := a.pick(args)
	if err != nil {
		return err
	}
	on, err := a.st.ToggleSequential(n.ID)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "sequence %s: %s\n", map[bool]string{true: "on", false: "off"}[on], n.Title)
	return nil
}

func (a *app) edit(args []string) error {
	c, err := a.st.Timer()
	if err != nil {
		return err
	}
	var n *store.Node
	if len(args) == 0 && c.Running != nil {
		if t, _, err := a.st.Task(c.Running.Task); err == nil {
			_, n, err = a.within(t.Project, t.ID)
			if err != nil {
				return err
			}
		}
	}
	if n == nil {
		if _, n, err = a.pick(args); err != nil {
			return err
		}
	}
	if err := a.st.EnsureTaskFile(n.Task); err != nil {
		return err
	}
	if err := a.openEditor(a.st.TaskFile(n.ID)); err != nil {
		return err
	}
	title, ok, err := a.st.FileTitle(n.ID)
	if err != nil || !ok || title == "" || title == n.Title {
		return err
	}
	if err := a.st.Rename(n.ID, title, time.Now()); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "renamed %s to %s\n", n.Title, title)
	return nil
}

func editorCommand() ([]string, error) {
	for _, env := range []string{"VISUAL", "EDITOR"} {
		if f := strings.Fields(os.Getenv(env)); len(f) > 0 {
			return f, nil
		}
	}
	for _, name := range []string{"nvim", "vi"} {
		if path, err := exec.LookPath(name); err == nil {
			return []string{path}, nil
		}
	}
	return nil, errors.New("no editor: set $VISUAL or $EDITOR")
}
