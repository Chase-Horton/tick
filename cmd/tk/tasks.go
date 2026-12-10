package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"tk/internal/form"
	"tk/internal/store"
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
		labels[i] = h.Title + "  " + a.paint("2", h.ProjectName)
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
		labels[i] = n.Title + "  " + a.paint("2", v.names[n.Project])
	}
	i, err := a.choose(labels)
	if err != nil {
		return nil, err
	}
	return ns[i], nil
}

func (a *app) ls(args []string) error {
	fs := flag.NewFlagSet("ls", flag.ContinueOnError)
	all := fs.Bool("A", false, "")
	fs.BoolVar(all, "all", false, "")
	done := fs.Bool("d", false, "")
	fs.BoolVar(done, "done", false, "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return errors.New("usage: tk ls [project] [-A] [-d]")
	}
	v, err := a.load()
	if err != nil {
		return err
	}
	spent := a.spent(v)
	var sb strings.Builder
	if len(pos) == 1 {
		for _, pt := range v.trees {
			if pt.Name == pos[0] {
				a.writeProject(&sb, v, pt, spent, *done)
				_, err = fmt.Fprint(a.out, sb.String())
				return err
			}
		}
		return fmt.Errorf("no project %q", pos[0])
	}
	focus, linked := a.linked()
	if linked && !*all {
		for _, pt := range v.trees {
			if pt.Name == focus {
				a.writeProject(&sb, v, pt, spent, *done)
			}
		}
		for _, pt := range v.trees {
			if pt.Name != focus {
				a.writeSummary(&sb, pt)
			}
		}
	} else {
		for _, pt := range v.trees {
			var body strings.Builder
			a.writeTasks(&body, v, pt, spent, *done)
			if body.Len() > 0 {
				sb.WriteString(a.projectHead(pt) + "\n" + body.String())
			}
		}
	}
	_, err = fmt.Fprint(a.out, sb.String())
	return err
}

func (a *app) projectHead(pt *store.ProjectTree) string {
	if pt.Red {
		return a.paint("1;31", pt.Name)
	}
	return a.paint("1", pt.Name)
}

func (a *app) writeProject(sb *strings.Builder, v *view, pt *store.ProjectTree, spent map[store.ID]time.Duration, done bool) {
	sb.WriteString(a.projectHead(pt) + "\n")
	a.writeTasks(sb, v, pt, spent, done)
}

func (a *app) writeSummary(sb *strings.Builder, pt *store.ProjectTree) {
	open, total, blocked := 0, 0, 0
	store.Walk(pt.Roots, func(n *store.Node, _ int) bool {
		total++
		if n.Status.Active() {
			open++
		}
		if n.State.Stopped() {
			blocked++
		}
		return true
	})
	line := a.projectHead(pt) + " " + a.paint("2", fmt.Sprintf("[%d/%d]", open, total))
	if blocked > 0 {
		line += " · " + a.paint("31", fmt.Sprintf("%d blocked", blocked))
	}
	sb.WriteString(line + "\n")
}

// spent sums each task's own sessions plus all its descendants'.
func (a *app) spent(v *view) map[store.ID]time.Duration {
	own := map[store.ID]time.Duration{}
	for _, s := range v.Clock.Sessions {
		end := a.now
		if s.End != nil {
			end = *s.End
		}
		own[s.Task] += end.Sub(s.Start)
	}
	total := map[store.ID]time.Duration{}
	var sum func(n *store.Node) time.Duration
	sum = func(n *store.Node) time.Duration {
		d := own[n.ID]
		for _, c := range n.Children {
			d += sum(c)
		}
		total[n.ID] = d
		return d
	}
	for _, pt := range v.trees {
		for _, n := range pt.Roots {
			sum(n)
		}
	}
	return total
}

var marks = map[store.State]string{
	store.StateOpen:      "☐",
	store.StateBlocked:   "☐",
	store.StateRed:       "☐",
	store.StateDone:      "✔",
	store.StateCancelled: "✖",
	store.StateWaiting:   "⧗",
}

func (a *app) writeTasks(sb *strings.Builder, v *view, pt *store.ProjectTree, spent map[store.ID]time.Duration, done bool) {
	var running store.ID
	if v.Clock.Running != nil {
		running = v.Clock.Running.Task
	}
	today := a.today()
	store.Walk(pt.Roots, func(n *store.Node, depth int) bool {
		if !n.Status.Active() && !done {
			at, ok := v.DoneAt[n.ID]
			if n.Status != store.StatusDone || !ok || store.DateOf(at.In(a.now.Location())) != today {
				return false
			}
		}
		mark, title := marks[n.State], n.Title
		switch {
		case n.ID == running:
			mark = a.paint("32", "▶")
		case n.State == store.StateWaiting:
			mark, title = a.paint("2", mark), a.paint("2", title)
		}
		line := strings.Repeat("  ", depth+1) + mark + " " + title
		if n.Sequential {
			line += " " + a.paint("2", "seq")
		}
		if n.Priority != store.NoPriority {
			line += "  " + a.paint(map[store.Priority]string{store.High: "31", store.Medium: "33", store.Low: "34"}[n.Priority], "!"+string(n.Priority))
		}
		if n.Due != nil {
			code := "2"
			if n.Status.Active() && n.Due.Before(today) {
				code = "31"
			}
			line += "  " + a.paint(code, "due "+n.Due.String())
		}
		if n.Planned != nil {
			line += "  " + a.paint("2", "@"+n.Planned.String())
		}
		for _, tag := range n.Tags {
			line += "  " + a.paint("2", "#"+tag)
		}
		if d := spent[n.ID]; d >= time.Minute {
			line += "  " + a.paint("36", hm(d))
		}
		if n.State.Stopped() {
			label := "blocked"
			if !n.Since.IsZero() { // zero when a blocked row has no block event
				label += fmt.Sprintf(" %dd", today.DaysSince(store.DateOf(n.Since.In(a.now.Location()))))
			}
			line += "  " + a.paint("31", label)
		}
		sb.WriteString(line + "\n")
		return true
	})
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
			if err := a.addToken(&nt, f, &words); err != nil {
				return err
			}
		}
	}
	if len(words) == 0 {
		return errors.New(`usage: tk add title words [-p proj] [-u parent] [!h|!m|!l] [due:<date>] [@<date>] [#tag]...`)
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

func (a *app) addToken(nt *store.NewTask, f string, words *[]string) error {
	date := func(s, tok string) (*store.Date, error) {
		d, ok := store.ParseDate(s, a.today())
		if !ok {
			return nil, fmt.Errorf("bad date %q, want YYYY-MM-DD, today, tomorrow, a weekday or +Nd", tok)
		}
		return &d, nil
	}
	var err error
	switch {
	case strings.HasPrefix(f, "!") && len(f) == 2:
		p, ok := store.ParsePriority(f[1:])
		if !ok {
			return fmt.Errorf("bad priority %q, want !h, !m or !l", f)
		}
		nt.Priority = p
	case strings.HasPrefix(f, "due:"):
		nt.Due, err = date(f[4:], f)
	case strings.HasPrefix(f, "@") && len(f) > 1:
		nt.Planned, err = date(f[1:], f)
	case strings.HasPrefix(f, "#"):
		if len(f) == 1 {
			return errors.New("empty #tag")
		}
		nt.Tags = append(nt.Tags, f[1:])
	default:
		*words = append(*words, f)
	}
	return err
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
	r, ok, err := form.Run(form.Input{Project: defProject, Projects: names, Today: a.today()})
	if err != nil || !ok {
		return err
	}
	nt := store.NewTask{Project: r.Project, Title: r.Name, Priority: r.Priority, Due: r.Due, Description: r.Description}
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
	stopped, err := a.st.Complete(n.ID, a.now)
	if err != nil {
		return err
	}
	a.reportStop(stopped)
	fmt.Fprintf(a.out, "done %s\n", n.Title)
	return nil
}

func (a *app) reportStop(s *store.Session) {
	if s != nil {
		fmt.Fprintf(a.out, "stopped %s after %s\n", a.title(s.Task), hm(s.End.Sub(s.Start)))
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
	editor, err := editorCommand()
	if err != nil {
		return err
	}
	cmd := exec.Command(editor[0], append(editor[1:], a.st.TaskFile(n.ID))...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("editor: %w", err)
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
