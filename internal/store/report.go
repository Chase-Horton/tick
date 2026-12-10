package store

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

// Filter is the report filter language, parsed once at the CLI boundary:
// project:<name>, +tag, -tag, pri:h, due:<date>, due.before:<date>.
type Filter struct {
	Projects  []string // any of these names
	TagsIn    []string // every one of these
	TagsOut   []string // none of these
	Priority  Priority
	DueOn     *Date
	DueBefore *Date
}

// ParseFilter splits filter terms from other arguments.
func ParseFilter(args []string, today Date) (Filter, []string, error) {
	var f Filter
	var rest []string
	date := func(term, s string) (*Date, error) {
		d, ok := ParseDate(s, today)
		if !ok {
			return nil, fmt.Errorf("bad date in %q", term)
		}
		return &d, nil
	}
	for _, a := range args {
		var err error
		switch {
		case strings.HasPrefix(a, "project:") && len(a) > len("project:"):
			f.Projects = append(f.Projects, a[len("project:"):])
		case strings.HasPrefix(a, "+") && len(a) > 1:
			f.TagsIn = append(f.TagsIn, a[1:])
		case strings.HasPrefix(a, "-") && len(a) > 1 && !strings.HasPrefix(a, "--") && !isFlag(a):
			f.TagsOut = append(f.TagsOut, a[1:])
		case strings.HasPrefix(a, "pri:"):
			p, ok := ParsePriority(a[4:])
			if !ok {
				return f, nil, fmt.Errorf("bad priority in %q, want pri:h, pri:m or pri:l", a)
			}
			f.Priority = p
		case strings.HasPrefix(a, "due.before:"):
			f.DueBefore, err = date(a, a[len("due.before:"):])
		case strings.HasPrefix(a, "due:"):
			f.DueOn, err = date(a, a[4:])
		default:
			rest = append(rest, a)
		}
		if err != nil {
			return f, nil, err
		}
	}
	return f, rest, nil
}

// isFlag keeps single-letter flags such as -A out of the -tag filter.
func isFlag(a string) bool { return len(a) == 2 }

func (f Filter) Empty() bool {
	return len(f.Projects) == 0 && len(f.TagsIn) == 0 && len(f.TagsOut) == 0 && f.Priority == NoPriority && f.DueOn == nil && f.DueBefore == nil
}

// Match reports whether a task in the named project passes the filter.
func (f Filter) Match(t Task, project string) bool {
	if len(f.Projects) > 0 && !slices.Contains(f.Projects, project) {
		return false
	}
	for _, tag := range f.TagsIn {
		if !slices.Contains(t.Tags, tag) {
			return false
		}
	}
	for _, tag := range f.TagsOut {
		if slices.Contains(t.Tags, tag) {
			return false
		}
	}
	switch {
	case f.Priority != NoPriority && t.Priority != f.Priority:
		return false
	case f.DueOn != nil && (t.Due == nil || *t.Due != *f.DueOn):
		return false
	case f.DueBefore != nil && (t.Due == nil || !t.Due.Before(*f.DueBefore)):
		return false
	}
	return true
}

// Urgency follows taskwarrior's coefficients: priority h, m, l add 6.0, 3.9,
// 1.8; a due date up to 12, full once overdue; being the current step of a
// sequence with later steps 8; a running timer 4; age up to 2 at one year.
func Urgency(n *Node, parent *Node, running bool, now time.Time) float64 {
	u := map[Priority]float64{High: 6.0, Medium: 3.9, Low: 1.8}[n.Priority]
	if n.Due != nil {
		days := DateOf(now).DaysSince(*n.Due) // days overdue; negative before the due date
		switch {
		case days > 0:
			u += 12
		case days >= -14:
			u += 12 * (float64(days+14)*0.8/21 + 0.2)
		default:
			u += 12 * 0.2
		}
	}
	if parent != nil && CurrentStep(parent) == n && len(parent.ActiveChildren()) > 1 {
		u += 8
	}
	if running {
		u += 4
	}
	age := now.Sub(n.Created).Hours() / 24 / 365
	return u + 2*min(max(age, 0), 1)
}

// Ranked is a task with its urgency.
type Ranked struct {
	Node    *Node
	Project *ProjectTree
	Urgency float64
}

// Next ranks the tasks you can work on now: active, with no active children,
// not red and not waiting, highest urgency first.
func Next(trees []*ProjectTree, running ID, f Filter, now time.Time) []Ranked {
	var out []Ranked
	for _, pt := range trees {
		var walk func(ns []*Node, parent *Node)
		walk = func(ns []*Node, parent *Node) {
			for _, n := range ns {
				if len(n.ActiveChildren()) > 0 {
					walk(n.Children, n)
					continue
				}
				if n.Status.Active() && !n.State.Stopped() && n.State != StateWaiting && f.Match(n.Task, pt.Name) {
					out = append(out, Ranked{n, pt, Urgency(n, parent, n.ID == running, now)})
				}
			}
		}
		walk(pt.Roots, nil)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Urgency > out[j].Urgency })
	return out
}

// Hold is a blocked task and every red group and project it holds up.
type Hold struct {
	Node    *Node
	Project *ProjectTree
	Groups  []*Node // red ancestors it stops, innermost first
	HoldsUp bool    // the project is red because of it
}

// Holds lists every blocked task that is not waiting, with what it holds up.
func Holds(trees []*ProjectTree, f Filter) []Hold {
	var out []Hold
	for _, pt := range trees {
		var walk func(ns []*Node, path []*Node)
		walk = func(ns []*Node, path []*Node) {
			for _, n := range ns {
				if n.State == StateBlocked && f.Match(n.Task, pt.Name) {
					h := Hold{Node: n, Project: pt}
					child := n
					stops := true
					for i := len(path) - 1; i >= 0 && stops; i-- {
						p := path[i]
						if stops = p.State == StateRed && contributes(p.Children, p.Sequential, child); stops {
							h.Groups = append(h.Groups, p)
						}
						child = p
					}
					h.HoldsUp = stops && pt.Red && contributes(pt.Roots, false, child)
					out = append(out, h)
				}
				walk(n.Children, append(path, n))
			}
		}
		walk(pt.Roots, nil)
	}
	return out
}

// contributes reports whether child is one of the stopped children that make
// a group red: its current step in a sequence, any active child otherwise.
func contributes(children []*Node, sequential bool, child *Node) bool {
	if sequential {
		for _, c := range children {
			if c.Status.Active() {
				return c == child
			}
		}
		return false
	}
	return child.Status.Active()
}

// Week is one row of the history report.
type Week struct {
	Start         Date
	Created, Done int
}

// History counts tasks created and completed in each of the last n weeks,
// oldest first. Weeks start on Monday.
func History(tasks []Task, doneAt map[ID]time.Time, names map[ID]string, f Filter, now time.Time, n int) []Week {
	today := DateOf(now)
	monday := today.AddDays(-((int(today.time().Weekday()) + 6) % 7))
	weeks := make([]Week, n)
	for i := range weeks {
		weeks[i].Start = monday.AddDays(-7 * (n - 1 - i))
	}
	index := func(d Date) int {
		k := d.DaysSince(weeks[0].Start)
		if k < 0 || k >= 7*n {
			return -1
		}
		return k / 7
	}
	for _, t := range tasks {
		if !f.Match(t, names[t.Project]) {
			continue
		}
		if i := index(DateOf(t.Created.In(now.Location()))); i >= 0 {
			weeks[i].Created++
		}
		if at, ok := doneAt[t.ID]; ok && t.Status == StatusDone {
			if i := index(DateOf(at.In(now.Location()))); i >= 0 {
				weeks[i].Done++
			}
		}
	}
	return weeks
}

// DayCount is one row of the burndown report.
type DayCount struct {
	Day  Date
	Open int
}

// Burndown counts tasks open at the end of each of the last n days, from
// creation and completion times. Cancelled tasks are left out.
func Burndown(tasks []Task, doneAt map[ID]time.Time, names map[ID]string, f Filter, now time.Time, n int) []DayCount {
	today := DateOf(now)
	out := make([]DayCount, n)
	for i := range out {
		out[i].Day = today.AddDays(i - n + 1)
	}
	for _, t := range tasks {
		if t.Status == StatusCancelled || !f.Match(t, names[t.Project]) {
			continue
		}
		created := DateOf(t.Created.In(now.Location()))
		var closed *Date
		if at, ok := doneAt[t.ID]; ok && t.Status == StatusDone {
			d := DateOf(at.In(now.Location()))
			closed = &d
		}
		for i := range out {
			d := out[i].Day
			if !d.Before(created) && (closed == nil || d.Before(*closed)) {
				out[i].Open++
			}
		}
	}
	return out
}
