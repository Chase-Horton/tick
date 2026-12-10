package main

import (
	"errors"
	"flag"
	"fmt"

	"github.com/Chase-Horton/tick/internal/store"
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
	elapsed := store.HM(a.now.Sub(r.Start))
	if *short {
		fmt.Fprintf(a.out, "%s %s\n", truncate(title, 14), elapsed)
		return nil
	}
	fmt.Fprintf(a.out, "%s (%s)  %s since %s\n", title, project, elapsed, r.Start.In(a.now.Location()).Format("15:04"))
	return nil
}
