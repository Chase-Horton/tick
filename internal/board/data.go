// Package board renders the tree and agenda layouts. Its row style is shared
// with the reports and `tk ui`.
package board

import (
	"sync"
	"time"

	"github.com/Chase-Horton/tick/internal/store"
)

// Data is one load of the database with everything a row needs, derived once.
type Data struct {
	Now        time.Time
	Today      store.Date
	Trees      []*store.ProjectTree
	Tasks      map[store.ID]*Info
	TodayTotal time.Duration
	Running    store.ID
	DoneAt     map[store.ID]time.Time
	Reason     map[store.ID]string
	Az         map[store.ID]store.AzLink
	hasText    func(store.Task) bool
}

// Info is what Build derives for one task.
type Info struct {
	Node       *store.Node
	Parent     *store.Node // nil at the top level
	Project    *store.ProjectTree
	Spent      time.Duration // own sessions plus descendants'
	SpentToday time.Duration // the same, clipped to today
	Estimate   int           // minutes: own, else the sum of the children's
	text       int8          // 0 unknown, 1 no text, 2 text below the heading
}

func (d *Data) info(n *store.Node) *Info { return d.Tasks[n.ID] }

// Parent is n's parent, or nil.
func (d *Data) Parent(n *store.Node) *store.Node {
	if i := d.Tasks[n.ID]; i != nil {
		return i.Parent
	}
	return nil
}

// HasText reports whether a task's file has text below its heading.
func (d *Data) HasText(t store.Task) bool {
	i := d.Tasks[t.ID]
	if i == nil {
		return d.hasText(t)
	}
	if i.text == 0 {
		i.text = 1
		if d.hasText(t) {
			i.text = 2
		}
	}
	return i.text == 2
}

// Build derives display data from a snapshot at now.
func Build(sn *store.Snapshot, now time.Time, hasText func(store.Task) bool) *Data {
	d := &Data{
		Now: now, Today: store.DateOf(now), Trees: sn.Trees(), Tasks: make(map[store.ID]*Info, len(sn.Tasks)),
		DoneAt: sn.DoneAt, Reason: sn.Reason, Az: sn.Az, hasText: hasText,
	}
	if d.hasText == nil {
		d.hasText = func(store.Task) bool { return false }
	}
	if sn.Clock.Running != nil {
		d.Running = sn.Clock.Running.Task
	}
	y, m, day := now.Date()
	midnight := time.Date(y, m, day, 0, 0, 0, 0, now.Location())
	type spent struct{ all, today time.Duration }
	own := make(map[store.ID]spent, len(sn.Clock.Sessions))
	for _, s := range sn.Clock.Sessions {
		end := now
		if s.End != nil {
			end = *s.End
		}
		o := own[s.Task]
		o.all += end.Sub(s.Start)
		if start := s.Start; end.After(midnight) {
			if start.Before(midnight) {
				start = midnight
			}
			o.today += end.Sub(start)
			d.TodayTotal += end.Sub(start)
		}
		own[s.Task] = o
	}
	infos := make([]Info, 0, len(sn.Tasks)) // one allocation for every Info
	var sum func(n, parent *store.Node, pt *store.ProjectTree) *Info
	sum = func(n, parent *store.Node, pt *store.ProjectTree) *Info {
		infos = append(infos, Info{Node: n, Parent: parent, Project: pt})
		i := &infos[len(infos)-1]
		d.Tasks[n.ID] = i
		o := own[n.ID]
		i.Spent, i.SpentToday = o.all, o.today
		est := 0
		for _, c := range n.Children {
			ci := sum(c, n, pt)
			i.Spent, i.SpentToday, est = i.Spent+ci.Spent, i.SpentToday+ci.SpentToday, est+ci.Estimate
		}
		if n.Estimate != nil {
			est = *n.Estimate
		}
		i.Estimate = est
		return i
	}
	for _, pt := range d.Trees {
		for _, n := range pt.Roots {
			sum(n, nil, pt)
		}
	}
	d.readText(infos)
	return d
}

// readText checks the files of every row the board shows on 8 goroutines:
// one stat each, which serially costs about 3 ms at 1,000 open tasks.
func (d *Data) readText(infos []Info) {
	var wg sync.WaitGroup
	const workers = 8
	for w := range workers {
		wg.Go(func() {
			for k := w; k < len(infos); k += workers {
				if i := &infos[k]; d.Visible(i.Node, false) {
					i.text = 1
					if d.hasText(i.Node.Task) {
						i.text = 2
					}
				}
			}
		})
	}
	wg.Wait()
}

// Visible reports whether a row shows: active tasks, and done tasks finished
// today unless done is set, which shows every task.
func (d *Data) Visible(n *store.Node, done bool) bool {
	if done || n.Status.Active() {
		return true
	}
	at, ok := d.DoneAt[n.ID]
	return n.Status == store.StatusDone && ok && store.DateOf(at.In(d.Now.Location())) == d.Today
}

// Path is the parent chain of a task, outermost first.
func (d *Data) Path(n *store.Node) []*store.Node {
	var out []*store.Node
	for p := d.Parent(n); p != nil; p = d.Parent(p) {
		out = append([]*store.Node{p}, out...)
	}
	return out
}

// Progress counts done and total leaves below n, leaving out cancelled ones.
func Progress(ns []*store.Node) (done, total int) {
	store.Walk(ns, func(n *store.Node, _ int) bool {
		if len(n.Children) > 0 || n.Status == store.StatusCancelled {
			return true
		}
		total++
		if n.Status == store.StatusDone {
			done++
		}
		return true
	})
	return done, total
}

// StepOf returns n's step number in its sequence (from 1) and the step count,
// or 0 when its parent is not a sequence.
func (d *Data) StepOf(n *store.Node) (int, int) {
	p := d.Parent(n)
	if p == nil || !p.Sequential {
		return 0, 0
	}
	for i, c := range p.Children {
		if c == n {
			return i + 1, len(p.Children)
		}
	}
	return 0, 0
}

// Counts are the footer numbers, over leaf tasks.
type Counts struct{ Done, Running, Open, Blocked, Overdue int }

func (d *Data) Counts(keep func(*store.ProjectTree) bool) Counts {
	var c Counts
	for _, pt := range d.Trees {
		if keep != nil && !keep(pt) {
			continue
		}
		store.Walk(pt.Roots, func(n *store.Node, _ int) bool {
			if len(n.Children) > 0 {
				return true
			}
			switch {
			case n.Status == store.StatusDone:
				if d.Visible(n, false) {
					c.Done++
				}
				return true
			case !n.Status.Active():
				return true
			case n.ID == d.Running:
				c.Running++
			case n.State.Stopped():
				c.Blocked++
			default:
				c.Open++
			}
			if n.Due != nil && n.Due.Before(d.Today) {
				c.Overdue++
			}
			return true
		})
	}
	return c
}

// DaysStopped is the whole days since a stopped task's block, or -1 when unknown.
func (d *Data) DaysStopped(since time.Time) int {
	if since.IsZero() {
		return -1
	}
	return d.Today.DaysSince(store.DateOf(since.In(d.Now.Location())))
}
