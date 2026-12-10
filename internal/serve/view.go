package serve

import (
	"net/http"
	"sort"
	"time"

	"github.com/Chase-Horton/tick/internal/board"
	"github.com/Chase-Horton/tick/internal/store"
)

// view is one consistent read of the store for a request.
type view struct {
	sn       *store.Snapshot
	d        *board.Data
	projects map[store.ID]*store.ProjectTree
	own      map[store.ID][]store.Session // sessions by task
}

func (s *Server) view() (*view, error) {
	sn, err := s.st.Load()
	if err != nil {
		return nil, err
	}
	d := board.Build(sn, s.now(), s.st.HasText)
	v := &view{sn: sn, d: d, projects: map[store.ID]*store.ProjectTree{}, own: map[store.ID][]store.Session{}}
	for _, pt := range d.Trees {
		v.projects[pt.ID] = pt
	}
	for _, se := range sn.Clock.Sessions {
		v.own[se.Task] = append(v.own[se.Task], se)
	}
	return v, nil
}

func (v *view) node(r *http.Request) (*store.Node, error) {
	if i := v.d.Tasks[store.ID(r.PathValue("id"))]; i != nil {
		return i.Node, nil
	}
	return nil, fail(http.StatusNotFound, "no such task")
}

func (v *view) project(id string) (*store.ProjectTree, error) {
	if pt := v.projects[store.ID(id)]; pt != nil {
		return pt, nil
	}
	return nil, fail(http.StatusNotFound, "no such project")
}

type step struct {
	N  int `json:"n"`
	Of int `json:"of"`
}

type taskJSON struct {
	ID           store.ID   `json:"id"`
	Title        string     `json:"title"`
	Project      store.ID   `json:"project"`
	ProjectName  string     `json:"project_name"`
	Hue          int        `json:"hue"`
	Parent       *store.ID  `json:"parent"`
	ParentTitle  *string    `json:"parent_title"`
	Status       string     `json:"status"`
	State        string     `json:"state"`
	BlockedSince *string    `json:"blocked_since"`
	BlockReason  *string    `json:"block_reason"`
	Priority     *string    `json:"priority"`
	Due          *string    `json:"due"`
	Planned      *string    `json:"planned"`
	Tags         []string   `json:"tags"`
	Sequential   bool       `json:"sequential"`
	Step         *step      `json:"step"`
	HasText      bool       `json:"has_text"`
	Estimate     *int       `json:"estimate"`
	LoggedToday  int        `json:"logged_today"`
	LoggedTotal  int        `json:"logged_total"`
	Children     []store.ID `json:"children"`
	Completed    *string    `json:"completed"`
	Depth        *int       `json:"depth,omitempty"`
	LoggedDay    *int       `json:"logged_day,omitempty"`
	Urgency      *float64   `json:"urgency,omitempty"`
	Az           *azJSON    `json:"az"`
}

// azJSON is a linked task's Azure Boards card.
type azJSON struct {
	Card int    `json:"card"`
	URL  string `json:"url"`
}

// hue indexes the app's eight project colours by position.
func hue(p store.Project) int { return p.Position % 8 }

func ptr[T any](v T) *T { return &v }

func dateStr(d *store.Date) *string {
	if d == nil {
		return nil
	}
	return ptr(d.String())
}

func (v *view) state(n *store.Node) string {
	if n.ID == v.d.Running {
		return "running"
	}
	switch n.State {
	case store.StateDone:
		return "done"
	case store.StateCancelled:
		return "cancelled"
	case store.StateBlocked:
		return "blocked"
	case store.StateRed:
		return "red"
	case store.StateWaiting:
		return "waiting"
	}
	return "open"
}

// reason is a blocked task's reason, or for a red group the reason of the
// first blocked task under it.
func (v *view) reason(n *store.Node) (string, bool) {
	if n.Status == store.StatusBlocked {
		return v.d.Reason[n.ID], true
	}
	if n.State != store.StateRed {
		return "", false
	}
	for _, c := range n.ActiveChildren() {
		if c.State.Stopped() {
			return v.reason(c)
		}
	}
	return "", false
}

func (v *view) task(n *store.Node) taskJSON {
	i := v.d.Tasks[n.ID]
	pt := i.Project
	j := taskJSON{
		ID: n.ID, Title: n.Title, Project: n.Project, ProjectName: pt.Name, Hue: hue(pt.Project),
		Status: string(n.Status), State: v.state(n), Due: dateStr(n.Due), Planned: dateStr(n.Planned),
		Tags: append([]string{}, n.Tags...), Sequential: n.Sequential, HasText: v.d.HasText(n.Task),
		Estimate: n.Estimate, LoggedToday: int(i.SpentToday.Seconds()), LoggedTotal: int(i.Spent.Seconds()),
		Children: []store.ID{},
	}
	if n.Priority != store.NoPriority {
		j.Priority = ptr(string(n.Priority))
	}
	if p := i.Parent; p != nil {
		j.Parent, j.ParentTitle = ptr(p.ID), ptr(p.Title)
		if p.Sequential {
			j.Step = &step{n.Position + 1, len(p.Children)}
		}
	}
	if n.State.Stopped() {
		j.BlockedSince = ptr(store.DateOf(n.Since.In(v.d.Now.Location())).String())
	}
	if r, ok := v.reason(n); ok {
		j.BlockReason = &r
	}
	for _, c := range n.Children {
		j.Children = append(j.Children, c.ID)
	}
	if l, ok := v.d.Az[n.ID]; ok {
		j.Az = &azJSON{l.Card, l.URL}
	}
	if t, ok := v.d.DoneAt[n.ID]; ok && n.Status == store.StatusDone {
		j.Completed = ptr(store.DateOf(t.In(v.d.Now.Location())).String())
	}
	return j
}

func (v *view) tasks(ns []*store.Node) []taskJSON {
	out := make([]taskJSON, 0, len(ns))
	for _, n := range ns {
		out = append(out, v.task(n))
	}
	return out
}

type projectJSON struct {
	ID       store.ID `json:"id"`
	Name     string   `json:"name"`
	Position int      `json:"position"`
	Hue      int      `json:"hue"`
	Open     int      `json:"open"`
	Total    int      `json:"total"`
	Red      bool     `json:"red"`
	Logged   int      `json:"logged"`
}

func (v *view) projectJSON(pt *store.ProjectTree) projectJSON {
	j := projectJSON{ID: pt.ID, Name: pt.Name, Position: pt.Position, Hue: hue(pt.Project), Red: pt.Red}
	store.Walk(pt.Roots, func(n *store.Node, _ int) bool {
		if len(n.Children) == 0 && n.Status != store.StatusCancelled {
			j.Total++
			if n.Status.Active() {
				j.Open++
			}
		}
		return true
	})
	for _, r := range pt.Roots {
		j.Logged += int(v.d.Tasks[r.ID].Spent.Seconds())
	}
	return j
}

// day is one local calendar day as a half-open interval.
func (v *view) day(d store.Date) (time.Time, time.Time) {
	loc := v.d.Now.Location()
	a := time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, loc)
	return a, a.AddDate(0, 0, 1)
}

// overlap is how much of a session falls in [a, b); a running session runs to now.
func (v *view) overlap(se store.Session, a, b time.Time) time.Duration {
	end := v.d.Now
	if se.End != nil {
		end = *se.End
	}
	start := se.Start
	if start.Before(a) {
		start = a
	}
	if end.After(b) {
		end = b
	}
	if end.Before(start) {
		return 0
	}
	return end.Sub(start)
}

// logged is the time n and its descendants logged in [a, b).
func (v *view) logged(n *store.Node, a, b time.Time) time.Duration {
	var sum time.Duration
	store.Walk([]*store.Node{n}, func(c *store.Node, _ int) bool {
		for _, se := range v.own[c.ID] {
			sum += v.overlap(se, a, b)
		}
		return true
	})
	return sum
}

func (v *view) dateOf(t time.Time) store.Date { return store.DateOf(t.In(v.d.Now.Location())) }

// sortedNodes is every task in tree order, project by project.
func (v *view) all() []*store.Node {
	var out []*store.Node
	for _, pt := range v.d.Trees {
		store.Walk(pt.Roots, func(n *store.Node, _ int) bool {
			out = append(out, n)
			return true
		})
	}
	return out
}

func sortBy[T any](xs []T, less func(a, b T) bool) {
	sort.SliceStable(xs, func(i, j int) bool { return less(xs[i], xs[j]) })
}
