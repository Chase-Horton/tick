package main

import (
	"errors"
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/Chase-Horton/tick/internal/board"
	"github.com/Chase-Horton/tick/internal/store"
)

// board prints a layout: "" is the one named in config.
func (a *app) board(layout string) func([]string) error {
	return func(args []string) error {
		fs := flag.NewFlagSet("board", flag.ContinueOnError)
		all := fs.Bool("A", false, "")
		fs.BoolVar(all, "all", false, "")
		done := fs.Bool("d", false, "")
		fs.BoolVar(done, "done", false, "")
		pos, err := parseArgs(fs, args)
		if err != nil {
			return err
		}
		if len(pos) > 1 {
			return errors.New("usage: tk [tree|agenda] [project] [-A] [-d]")
		}
		if layout == "" {
			layout = a.cfg.UI.Board
		}
		sn, err := a.st.Load()
		if err != nil {
			return err
		}
		sc := board.Scope{Done: *done}
		if len(pos) == 1 {
			if _, ok := sn.ProjectNamed(pos[0]); !ok {
				return fmt.Errorf("no project %q", pos[0])
			}
			sc.Focus = pos[0]
		} else if focus, ok := a.linked(); ok && !*all {
			sc.Focus, sc.Summary = focus, true
		}
		p := board.Painter{T: a.th, D: board.Build(sn, a.now, a.st.HasText)}
		var out string
		if layout == "agenda" {
			out = p.Agenda(sc, a.width())
		} else {
			out = p.Tree(sc, a.width())
		}
		_, err = fmt.Fprintln(a.out, out)
		return err
	}
}

// est sets or clears a task's estimate: tk est <task> <duration|->.
func (a *app) est(args []string) error {
	const use = "usage: tk est <id|query> <duration>  (90m, 1h30, 2h; - clears)"
	if len(args) < 2 {
		return errors.New(use)
	}
	spec := args[len(args)-1]
	var mins *int
	if spec != "-" {
		m, ok := store.ParseEstimate(spec)
		if !ok {
			return fmt.Errorf("bad estimate %q, want 90m, 1h30 or 2h", spec)
		}
		mins = &m
	}
	_, n, err := a.pick([]string{strings.Join(args[:len(args)-1], " ")})
	if err != nil {
		return err
	}
	if err := a.st.Update(n.ID, store.Patch{Estimate: store.Some(mins)}, a.now); err != nil {
		return err
	}
	if mins == nil {
		fmt.Fprintf(a.out, "cleared the estimate of %s\n", n.Title)
		return nil
	}
	fmt.Fprintf(a.out, "estimate %s: %s\n", store.HM(time.Duration(*mins)*time.Minute), n.Title)
	return nil
}
