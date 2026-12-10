package main

import (
	"errors"
	"flag"
	"fmt"
	"time"

	"tk/internal/store"
)

func (a *app) start(args []string) error {
	v, n, err := a.pick(args)
	if err != nil {
		return err
	}
	if n, err = a.leaf(v, n); err != nil {
		return err
	}
	if n.State == store.StateWaiting {
		fmt.Fprintf(a.errw, "tk: warning: %s is waiting on an earlier step\n", n.Title)
	}
	if err := a.st.Start(n.ID, a.now); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "started %s (%s)\n", n.Title, v.names[n.Project])
	return nil
}

// leaf resolves a parent to the task its timer should run on: a sequence's
// current step, or a chosen open, unblocked child of an unordered group.
func (a *app) leaf(v *view, n *store.Node) (*store.Node, error) {
	for len(n.ActiveChildren()) > 0 {
		if step := store.CurrentStep(n); step != nil {
			n = step
			continue
		}
		var ready []*store.Node
		for _, c := range n.ActiveChildren() {
			if !c.State.Stopped() {
				ready = append(ready, c)
			}
		}
		switch len(ready) {
		case 0:
			return nil, fmt.Errorf("every open subtask of %s is blocked", n.Title)
		case 1:
			n = ready[0]
		default:
			fmt.Fprintf(a.errw, "%s has subtasks:\n", n.Title)
			c, err := a.chooseNode(v, ready)
			if err != nil {
				return nil, err
			}
			n = c
		}
	}
	return n, nil
}

func (a *app) stop(args []string) error {
	if len(args) > 0 {
		return errors.New("usage: tk stop")
	}
	s, err := a.st.Stop(a.now)
	if err != nil {
		return err
	}
	if s == nil {
		fmt.Fprintln(a.out, "idle")
		return nil
	}
	a.reportStop(s)
	return nil
}

func (a *app) resume(args []string) error {
	if len(args) > 0 {
		return errors.New("usage: tk resume")
	}
	id, err := a.st.Resume(a.now)
	if err != nil {
		return err
	}
	if id == "" {
		return errors.New("nothing to resume")
	}
	fmt.Fprintf(a.out, "started %s\n", a.title(id))
	return nil
}

func (a *app) status(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	short := fs.Bool("short", false, "")
	if pos, err := parseArgs(fs, args); err != nil || len(pos) > 0 {
		return errors.New("usage: tk status [--short]")
	}
	c, err := a.st.Timer()
	if err != nil {
		return err
	}
	r := c.Running
	if r == nil {
		if !*short {
			fmt.Fprintln(a.out, "idle")
		}
		return nil
	}
	title, project := "(deleted)", "deleted"
	if t, name, err := a.st.Task(r.Task); err == nil {
		title, project = t.Title, name
	}
	elapsed := hm(a.now.Sub(r.Start))
	if *short {
		fmt.Fprintf(a.out, "%s %s\n", truncate(title, 14), elapsed)
		return nil
	}
	fmt.Fprintf(a.out, "%s (%s)  %s since %s\n", title, project, elapsed, r.Start.In(a.now.Location()).Format("15:04"))
	return nil
}

func (a *app) timeReport(args []string) error {
	fs := flag.NewFlagSet("time", flag.ContinueOnError)
	week := fs.Bool("week", false, "")
	month := fs.Bool("month", false, "")
	byName := fs.String("by", "project", "")
	if pos, err := parseArgs(fs, args); err != nil || len(pos) > 0 || *week && *month {
		return errors.New("usage: tk time [--week|--month] [--by task|project|day]")
	}
	by, ok := map[string]store.By{"task": store.ByTask, "project": store.ByProject, "day": store.ByDay}[*byName]
	if !ok {
		return fmt.Errorf("--by takes task, project or day, not %q", *byName)
	}
	y, m, d := a.now.Date()
	loc := a.now.Location()
	from := time.Date(y, m, d, 0, 0, 0, 0, loc)
	to := from.AddDate(0, 0, 1)
	label := from.Format("Mon 2006-01-02")
	switch {
	case *week:
		from = from.AddDate(0, 0, -(int(from.Weekday())+6)%7)
		to = from.AddDate(0, 0, 7)
		label = "week of " + from.Format("2006-01-02")
	case *month:
		from = time.Date(y, m, 1, 0, 0, 0, 0, loc)
		to = from.AddDate(0, 1, 0)
		label = from.Format("January 2006")
	}
	v, err := a.load()
	if err != nil {
		return err
	}
	rows := store.TimeReport(v.Clock.Sessions, v.Owners(), from, to, by, a.now)
	fmt.Fprintln(a.out, a.paint("1", label))
	var total time.Duration
	for _, r := range rows {
		key := r.Key
		if by == store.ByTask {
			key = "(deleted)"
			if t, ok := v.Find(store.ID(r.Key)); ok {
				key = t.Title
			}
		}
		fmt.Fprintf(a.out, "%7s  %s\n", hm(r.Dur), key)
		total += r.Dur
	}
	fmt.Fprintf(a.out, "%7s  %s\n", hm(total), a.paint("1", "total"))
	return nil
}
