package serve

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/Chase-Horton/tick/internal/store"
)

// ---- timer

type timerJSON struct {
	Task    taskJSON `json:"task"`
	Started string   `json:"started"`
	Warning string   `json:"warning,omitempty"`
}

func (v *view) timer() any {
	r := v.sn.Clock.Running
	if r == nil {
		return json.RawMessage("null")
	}
	i := v.d.Tasks[r.Task]
	if i == nil {
		return json.RawMessage("null")
	}
	return timerJSON{Task: v.task(i.Node), Started: r.Start.Format(time.RFC3339)}
}

func (s *Server) getTimer(*http.Request, []byte) (reply, error) {
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	return reply{body: v.timer()}, nil
}

// restoreTimer undoes any timer change: run what ran before, or stop.
func (s *Server) restoreTimer(v *view) undo {
	was := v.d.Running
	return func() error {
		if was == "" {
			_, err := s.st.Stop(s.now())
			return err
		}
		return s.st.Start(was, s.now())
	}
}

// startTimer runs the store's timer rules: a sequence starts its current step,
// an unordered group with more than one ready child answers 409 with them.
func (s *Server) startTimer(_ *http.Request, body []byte) (reply, error) {
	var in struct{ Task store.ID }
	if err := decode(body, &in); err != nil {
		return reply{}, err
	}
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	i := v.d.Tasks[in.Task]
	if i == nil {
		return reply{}, fail(http.StatusNotFound, "no such task")
	}
	n := i.Node
	if !n.Status.Active() {
		return reply{}, fail(http.StatusBadRequest, n.Title+" is not open")
	}
	for len(n.ActiveChildren()) > 0 {
		if st := store.CurrentStep(n); st != nil {
			n = st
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
			return reply{}, fail(http.StatusConflict, "every open subtask of "+n.Title+" is blocked")
		case 1:
			n = ready[0]
		default:
			return reply{}, apiErr{http.StatusConflict, map[string]any{"error": "pick a subtask", "children": v.tasks(ready)}}
		}
	}
	restore := s.restoreTimer(v)
	if err := s.st.Start(n.ID, s.now()); err != nil {
		return reply{}, err
	}
	after, err := s.view()
	if err != nil {
		return reply{}, err
	}
	out := after.timer()
	if t, ok := out.(timerJSON); ok && n.State == store.StateWaiting {
		t.Warning = "This step is waiting on an earlier one."
		out = t
	}
	return reply{body: out, change: &change{Kind: "timer", Task: string(n.ID), Project: string(n.Project)}, undo: restore}, nil
}

func (s *Server) stopTimer(*http.Request, []byte) (reply, error) {
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	restore := s.restoreTimer(v)
	se, err := s.st.Stop(s.now())
	if err != nil || se == nil {
		return reply{}, err
	}
	c := &change{Kind: "timer", Task: string(se.Task)}
	if i := v.d.Tasks[se.Task]; i != nil {
		c.Project = string(i.Node.Project)
	}
	return reply{change: c, undo: restore}, nil
}

// ---- projects

func (s *Server) getProjects(*http.Request, []byte) (reply, error) {
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	out := []projectJSON{}
	for _, pt := range v.d.Trees {
		out = append(out, v.projectJSON(pt))
	}
	return reply{body: out}, nil
}

// tree lists a project's tasks in tree order with depth: open ones and those
// done today, or every task with done=1.
func (s *Server) tree(r *http.Request, _ []byte) (reply, error) {
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	pt, err := v.project(r.PathValue("id"))
	if err != nil {
		return reply{}, err
	}
	all := r.URL.Query().Get("done") == "1"
	out := []taskJSON{}
	store.Walk(pt.Roots, func(n *store.Node, depth int) bool {
		if !all && !v.d.Visible(n, false) {
			return false
		}
		j := v.task(n)
		j.Depth = ptr(depth)
		out = append(out, j)
		return true
	})
	return reply{body: map[string]any{"project": v.projectJSON(pt), "tasks": out}}, nil
}

func (s *Server) projectReply(id store.ID, undo undo) (reply, error) {
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	pt, err := v.project(string(id))
	if err != nil {
		return reply{}, err
	}
	return reply{body: v.projectJSON(pt), change: &change{Kind: "project", Project: string(id)}, undo: undo}, nil
}

func (s *Server) createProject(_ *http.Request, body []byte) (reply, error) {
	var in struct{ Name string }
	if err := decode(body, &in); err != nil {
		return reply{}, err
	}
	name := strings.TrimSpace(in.Name)
	if !store.ValidProjectName(name) {
		return reply{}, fail(http.StatusBadRequest, fmt.Sprintf("bad project name %q", in.Name))
	}
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	if _, ok := v.sn.ProjectNamed(name); ok {
		return reply{}, fail(http.StatusConflict, "a project named "+name+" exists")
	}
	p, err := s.st.AddProject(name)
	if err != nil {
		return reply{}, err
	}
	return s.projectReply(p.ID, func() error { _, err := s.st.RemoveProject(name); return err })
}

func (s *Server) patchProject(r *http.Request, body []byte) (reply, error) {
	var in struct{ Name string }
	if err := decode(body, &in); err != nil {
		return reply{}, err
	}
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	pt, err := v.project(r.PathValue("id"))
	if err != nil {
		return reply{}, err
	}
	old, name := pt.Name, strings.TrimSpace(in.Name)
	if name == "" || name == old {
		return reply{body: v.projectJSON(pt)}, nil
	}
	if err := s.st.RenameProject(old, name); err != nil {
		return reply{}, err
	}
	return s.projectReply(pt.ID, func() error { return s.st.RenameProject(name, old) })
}

// deleteProject answers 409 while the project has open tasks, unless force=1.
func (s *Server) deleteProject(r *http.Request, _ []byte) (reply, error) {
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	pt, err := v.project(r.PathValue("id"))
	if err != nil {
		return reply{}, err
	}
	if v.projectJSON(pt).Open > 0 && r.URL.Query().Get("force") != "1" {
		return reply{}, fail(http.StatusConflict, pt.Name+" has open tasks")
	}
	removed, err := s.st.RemoveProject(pt.Name)
	if err != nil {
		return reply{}, err
	}
	return reply{change: &change{Kind: "project", Project: string(pt.ID)}, undo: func() error { return s.st.Reinsert(removed) }}, nil
}

func (s *Server) moveProject(r *http.Request, body []byte) (reply, error) {
	var in struct{ Position int }
	if err := decode(body, &in); err != nil {
		return reply{}, err
	}
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	pt, err := v.project(r.PathValue("id"))
	if err != nil {
		return reply{}, err
	}
	old := pt.Position
	if err := s.st.MoveProject(pt.ID, max(0, min(in.Position, len(v.d.Trees)-1))); err != nil {
		return reply{}, err
	}
	return s.projectReply(pt.ID, func() error { return s.st.MoveProject(pt.ID, old) })
}

// ---- tasks

func (s *Server) taskReply(id store.ID, c *change, u undo) (reply, error) {
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	i := v.d.Tasks[id]
	if i == nil {
		return reply{change: c, undo: u}, nil
	}
	if c != nil && c.Project == "" {
		c.Project = string(i.Node.Project)
	}
	return reply{body: v.task(i.Node), change: c, undo: u}, nil
}

func taskChange(n *store.Node) *change {
	c := &change{Kind: "task", Task: string(n.ID), Project: string(n.Project)}
	if n.Planned != nil {
		c.Date = n.Planned.String()
	}
	return c
}

func (s *Server) getTask(r *http.Request, _ []byte) (reply, error) {
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	n, err := v.node(r)
	if err != nil {
		return reply{}, err
	}
	chain := []map[string]any{}
	for p := v.d.Parent(n); p != nil; p = v.d.Parent(p) {
		chain = append([]map[string]any{{"id": p.ID, "title": p.Title}}, chain...)
	}
	evs, err := s.st.EventsAfter(0)
	if err != nil {
		return reply{}, err
	}
	events := []map[string]any{}
	for _, e := range evs {
		if e.Task == n.ID && e.Kind != store.EvStart && e.Kind != store.EvStop {
			events = append(events, map[string]any{"seq": e.Seq, "task": e.Task, "at": e.At.Format(time.RFC3339), "kind": string(e.Kind), "detail": e.Detail})
		}
	}
	perDay := map[store.Date]time.Duration{}
	store.Walk([]*store.Node{n}, func(c *store.Node, _ int) bool {
		for _, se := range v.own[c.ID] {
			// Split a session across midnights.
			for d := v.dateOf(se.Start); ; d = d.AddDays(1) {
				a, b := v.day(d)
				perDay[d] += v.overlap(se, a, b)
				if end := se.End; end == nil && !b.Before(v.d.Now) || end != nil && !b.Before(*end) {
					break
				}
			}
		}
		return true
	})
	days := []map[string]any{}
	for d, l := range perDay {
		if l > 0 {
			days = append(days, map[string]any{"date": d.String(), "logged": int(l.Seconds())})
		}
	}
	sortBy(days, func(a, b map[string]any) bool { return a["date"].(string) > b["date"].(string) })
	return reply{body: map[string]any{"task": v.task(n), "children": v.tasks(n.Children), "chain": chain, "events": events, "days": days}}, nil
}

// patchTask sets any of title, planned, due, priority, tags, estimate and sequential.
func (s *Server) patchTask(r *http.Request, body []byte) (reply, error) {
	var in map[string]json.RawMessage
	if err := decode(body, &in); err != nil {
		return reply{}, err
	}
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	n, err := v.node(r)
	if err != nil {
		return reply{}, err
	}
	var p, back store.Patch
	date := func(k string, raw json.RawMessage) (*store.Date, error) {
		var str *string
		if err := json.Unmarshal(raw, &str); err != nil {
			return nil, fail(http.StatusBadRequest, "bad "+k)
		}
		if str == nil || *str == "" {
			return nil, nil
		}
		d, ok := store.ParseDate(*str, v.d.Today)
		if !ok {
			return nil, fail(http.StatusBadRequest, fmt.Sprintf("bad %s %q, want YYYY-MM-DD, today, tomorrow, a weekday or +Nd", k, *str))
		}
		return &d, nil
	}
	for k, raw := range in {
		switch k {
		case "title":
			var t string
			if json.Unmarshal(raw, &t) != nil || strings.TrimSpace(t) == "" || strings.ContainsAny(t, "\r\n") {
				return reply{}, fail(http.StatusBadRequest, "bad title")
			}
			p.Title, back.Title = store.Some(strings.TrimSpace(t)), store.Some(n.Title)
		case "planned", "due":
			d, err := date(k, raw)
			if err != nil {
				return reply{}, err
			}
			if k == "planned" {
				p.Planned, back.Planned = store.Some(d), store.Some(n.Planned)
			} else {
				p.Due, back.Due = store.Some(d), store.Some(n.Due)
			}
		case "priority":
			var str *string
			if json.Unmarshal(raw, &str) != nil {
				return reply{}, fail(http.StatusBadRequest, "bad priority")
			}
			pr := store.NoPriority
			if str != nil && *str != "" {
				var ok bool
				if pr, ok = store.ParsePriority(*str); !ok {
					return reply{}, fail(http.StatusBadRequest, "bad priority, want h, m or l")
				}
			}
			p.Priority, back.Priority = store.Some(pr), store.Some(n.Priority)
		case "tags":
			var tags []string
			if json.Unmarshal(raw, &tags) != nil {
				return reply{}, fail(http.StatusBadRequest, "bad tags")
			}
			p.Tags, back.Tags = store.Some(tags), store.Some(n.Tags)
		case "estimate":
			var e *int
			if json.Unmarshal(raw, &e) != nil || e != nil && *e <= 0 {
				return reply{}, fail(http.StatusBadRequest, "bad estimate, want minutes above 0 or null")
			}
			p.Estimate, back.Estimate = store.Some(e), store.Some(n.Estimate)
		case "sequential":
			var b bool
			if json.Unmarshal(raw, &b) != nil {
				return reply{}, fail(http.StatusBadRequest, "bad sequential")
			}
			p.Sequential, back.Sequential = store.Some(b), store.Some(n.Sequential)
		default:
			return reply{}, fail(http.StatusBadRequest, "unknown field "+k)
		}
	}
	if err := s.st.Update(n.ID, p, s.now()); err != nil {
		return reply{}, err
	}
	c := taskChange(n)
	if p.Planned.Set && p.Planned.V != nil {
		c.Date = p.Planned.V.String()
	}
	return s.taskReply(n.ID, c, func() error { return s.st.Update(n.ID, back, s.now()) })
}

// createTask reads text the way `tk add` does: !h, due:, @, est: and #tag set fields.
func (s *Server) createTask(_ *http.Request, body []byte) (reply, error) {
	var in struct {
		Text, Project, Parent, Planned string
		Position                       *int
	}
	if err := decode(body, &in); err != nil {
		return reply{}, err
	}
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	if strings.ContainsAny(in.Text, "\r\n") {
		return reply{}, fail(http.StatusBadRequest, "a title cannot span lines")
	}
	nt := store.NewTask{Project: "inbox", At: in.Position}
	var words []string
	for _, f := range strings.Fields(in.Text) {
		if err := store.AddToken(&nt, f, v.d.Today, &words); err != nil {
			return reply{}, fail(http.StatusBadRequest, err.Error())
		}
	}
	if len(words) == 0 {
		return reply{}, fail(http.StatusBadRequest, "a task needs a title")
	}
	nt.Title = strings.Join(words, " ")
	if in.Project != "" {
		pt, err := v.project(in.Project)
		if err != nil {
			return reply{}, err
		}
		nt.Project = pt.Name
	}
	if in.Parent != "" {
		i := v.d.Tasks[store.ID(in.Parent)]
		if i == nil {
			return reply{}, fail(http.StatusNotFound, "no such parent")
		}
		nt.Parent, nt.Project = i.Node.ID, i.Project.Name
	}
	if in.Planned != "" {
		d, ok := store.ParseDate(in.Planned, v.d.Today)
		if !ok {
			return reply{}, fail(http.StatusBadRequest, "bad planned date")
		}
		nt.Planned = &d
	}
	t, err := s.st.Add(nt, s.now())
	if err != nil {
		return reply{}, err
	}
	c := &change{Kind: "task", Task: string(t.ID), Project: string(t.Project)}
	if t.Planned != nil {
		c.Date = t.Planned.String()
	}
	return s.taskReply(t.ID, c, func() error { _, err := s.st.Delete(t.ID, s.now()); return err })
}

// moveTask reorders, indents, outdents, reparents or changes project. An
// absent parent keeps the current one; null moves to the top level.
func (s *Server) moveTask(r *http.Request, body []byte) (reply, error) {
	var in struct {
		Project  string
		Parent   json.RawMessage
		Position *int
	}
	if err := decode(body, &in); err != nil {
		return reply{}, err
	}
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	n, err := v.node(r)
	if err != nil {
		return reply{}, err
	}
	from := store.Place{Project: n.Project, Parent: n.Parent, Position: n.Position}
	to := store.Place{Project: n.Project, Parent: n.Parent, Position: 1 << 30}
	if in.Project != "" {
		if _, err := v.project(in.Project); err != nil {
			return reply{}, err
		}
		to.Project = store.ID(in.Project)
		to.Parent = ""
	}
	if len(in.Parent) > 0 {
		var parent *string
		if json.Unmarshal(in.Parent, &parent) != nil {
			return reply{}, fail(http.StatusBadRequest, "bad parent")
		}
		to.Parent = ""
		if parent != nil && *parent != "" {
			i := v.d.Tasks[store.ID(*parent)]
			if i == nil {
				return reply{}, fail(http.StatusNotFound, "no such parent")
			}
			to.Parent, to.Project = i.Node.ID, i.Node.Project
		}
	}
	if in.Position != nil {
		to.Position = max(0, *in.Position)
	}
	if err := s.st.Move(n.ID, to, s.now()); err != nil {
		return reply{}, fail(http.StatusBadRequest, err.Error())
	}
	return s.taskReply(n.ID, taskChange(n), func() error { return s.st.Move(n.ID, from, s.now()) })
}

// done answers 409 with the open subtasks until it is sent with cascade.
func (s *Server) done(r *http.Request, body []byte) (reply, error) {
	var in struct{ Cascade bool }
	if err := decode(body, &in); err != nil {
		return reply{}, err
	}
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	n, err := v.node(r)
	if err != nil {
		return reply{}, err
	}
	if kids := n.ActiveChildren(); len(kids) > 0 && !in.Cascade {
		return reply{}, apiErr{http.StatusConflict, map[string]any{"error": n.Title + " has open subtasks", "children": v.tasks(kids)}}
	}
	restore := s.restoreTimer(v)
	stopped, ids, err := s.st.Complete(n.ID, s.now())
	if err != nil {
		return reply{}, err
	}
	c := taskChange(n)
	c.Date = v.d.Today.String()
	return s.taskReply(n.ID, c, func() error {
		if err := s.st.Reopen(ids, s.now()); err != nil {
			return err
		}
		if stopped != nil {
			return restore()
		}
		return nil
	})
}

func (s *Server) reopen(r *http.Request, _ []byte) (reply, error) {
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	n, err := v.node(r)
	if err != nil {
		return reply{}, err
	}
	if n.Status.Active() {
		return reply{}, fail(http.StatusBadRequest, n.Title+" is open")
	}
	was := n.Status
	if err := s.st.Reopen([]store.ID{n.ID}, s.now()); err != nil {
		return reply{}, err
	}
	return s.taskReply(n.ID, taskChange(n), func() error {
		if was == store.StatusDone {
			_, _, err := s.st.Complete(n.ID, s.now())
			return err
		}
		return fmt.Errorf("cannot undo reopening a cancelled task")
	})
}

func (s *Server) block(r *http.Request, body []byte) (reply, error) {
	var in struct{ Reason string }
	if err := decode(body, &in); err != nil {
		return reply{}, err
	}
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	n, err := v.node(r)
	if err != nil {
		return reply{}, err
	}
	restore := s.restoreTimer(v)
	if _, err := s.st.Block(n.ID, strings.TrimSpace(in.Reason), s.now()); err != nil {
		return reply{}, err
	}
	return s.taskReply(n.ID, taskChange(n), func() error {
		if _, err := s.st.Unblock(n.ID, s.now()); err != nil {
			return err
		}
		return restore()
	})
}

func (s *Server) unblock(r *http.Request, _ []byte) (reply, error) {
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	n, err := v.node(r)
	if err != nil {
		return reply{}, err
	}
	reason := v.d.Reason[n.ID]
	ok, err := s.st.Unblock(n.ID, s.now())
	if err != nil {
		return reply{}, err
	}
	var u undo
	if ok {
		u = func() error { _, err := s.st.Block(n.ID, reason, s.now()); return err }
	}
	return s.taskReply(n.ID, taskChange(n), u)
}

func (s *Server) deleteTask(r *http.Request, _ []byte) (reply, error) {
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	n, err := v.node(r)
	if err != nil {
		return reply{}, err
	}
	removed, err := s.st.Delete(n.ID, s.now())
	if err != nil {
		return reply{}, err
	}
	return reply{change: taskChange(n), undo: func() error { return s.st.Reinsert(removed) }}, nil
}

func (s *Server) titles(r *http.Request, _ []byte) (reply, error) {
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	out := map[store.ID]map[string]string{}
	for _, id := range strings.Split(r.URL.Query().Get("ids"), ",") {
		if i := v.d.Tasks[store.ID(id)]; i != nil {
			out[i.Node.ID] = map[string]string{"title": i.Node.Title, "state": v.state(i.Node)}
		}
	}
	return reply{body: out}, nil
}

// backlog lists open, unplanned leaf tasks by urgency; red, blocked and
// waiting ones only with all=1.
func (s *Server) backlog(r *http.Request, _ []byte) (reply, error) {
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	all := r.URL.Query().Get("all") == "1"
	out := []taskJSON{}
	for _, n := range v.all() {
		if !n.Status.Active() || n.Planned != nil || len(n.ActiveChildren()) > 0 {
			continue
		}
		if !all && (n.State.Stopped() || n.State == store.StateWaiting) {
			continue
		}
		j := v.task(n)
		j.Urgency = ptr(store.Urgency(n, v.d.Parent(n), n.ID == v.d.Running, v.d.Now))
		out = append(out, j)
	}
	sortBy(out, func(a, b taskJSON) bool { return *a.Urgency > *b.Urgency })
	return reply{body: out}, nil
}

// search matches titles and file text, case-insensitively.
func (s *Server) search(r *http.Request, _ []byte) (reply, error) {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	tasks, notes := []taskJSON{}, []noteJSON{}
	if q == "" {
		return reply{body: map[string]any{"tasks": tasks, "notes": notes}}, nil
	}
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	contains := func(path string) bool {
		b, _ := os.ReadFile(path)
		return strings.Contains(strings.ToLower(string(b)), q)
	}
	for _, n := range v.all() {
		if strings.Contains(strings.ToLower(n.Title), q) || contains(s.st.TaskFile(n.ID)) {
			tasks = append(tasks, v.task(n))
			if len(tasks) == 30 {
				break
			}
		}
	}
	ns, err := s.st.Notes("")
	if err != nil {
		return reply{}, err
	}
	for _, n := range ns {
		j := s.noteJSON(n)
		if strings.Contains(strings.ToLower(j.Title), q) || contains(s.st.NoteFile(n.ID)) {
			notes = append(notes, j)
		}
	}
	return reply{body: map[string]any{"tasks": tasks, "notes": notes}}, nil
}

// openEditor opens the task file in the WSL editor through `tk edit` in a new
// Windows Terminal tab. Without wt.exe on the PATH it answers 501.
func (s *Server) openEditor(r *http.Request, _ []byte) (reply, error) {
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	n, err := v.node(r)
	if err != nil {
		return reply{}, err
	}
	wt, err := exec.LookPath("wt.exe")
	if err != nil {
		return reply{}, fail(http.StatusNotImplemented, "Windows Terminal is not reachable from tk serve")
	}
	self, err := os.Executable()
	if err != nil {
		return reply{}, err
	}
	args := []string{"new-tab", "--title", n.Title, "wsl.exe"}
	if d := os.Getenv("WSL_DISTRO_NAME"); d != "" {
		args = append(args, "-d", d)
	}
	args = append(args, "--", "env", "TK_DIR="+s.st.Dir, self, "edit", string(n.ID))
	if err := exec.Command(wt, args...).Start(); err != nil {
		return reply{}, err
	}
	return reply{body: map[string]bool{"ok": true}}, nil
}

// ---- files

type noteJSON struct {
	ID      store.ID `json:"id"`
	Project store.ID `json:"project"`
	Title   string   `json:"title"`
	Created string   `json:"created"`
	Updated string   `json:"updated"`
}

func (s *Server) noteJSON(n store.Note) noteJSON {
	j := noteJSON{ID: n.ID, Project: n.Project, Title: n.Title, Created: n.Created.Format(time.RFC3339), Updated: n.Created.Format(time.RFC3339)}
	if t, err := s.st.NoteTitle(n.ID); err == nil && t != "" {
		j.Title = t
	}
	if info, err := os.Stat(s.st.NoteFile(n.ID)); err == nil {
		j.Updated = info.ModTime().Format(time.RFC3339)
	}
	return j
}

// version names a file's state by size and mtime.
func version(path string) (string, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return "", false
	}
	return strconv.FormatInt(info.Size(), 36) + "-" + strconv.FormatInt(info.ModTime().UnixNano(), 36), true
}

func (s *Server) filePath(r *http.Request, note bool) (string, error) {
	id, ok := store.ParseID(r.PathValue("id"))
	if !ok {
		return "", fail(http.StatusNotFound, "no such file")
	}
	if note {
		return s.st.NoteFile(id), nil
	}
	return s.st.TaskFile(id), nil
}

func (s *Server) getFile(note bool) handler {
	return func(r *http.Request, _ []byte) (reply, error) {
		path, err := s.filePath(r, note)
		if err != nil {
			return reply{}, err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return reply{}, fail(http.StatusNotFound, "no such file")
		}
		ver, _ := version(path)
		return reply{body: map[string]string{"text": string(b), "version": ver}}, nil
	}
}

// putFile saves text when version still names the file on disk, else answers
// 409 with what is there. A changed first heading renames the task or note.
func (s *Server) putFile(note bool) handler {
	return func(r *http.Request, body []byte) (reply, error) {
		var in struct{ Text, Version string }
		if err := decode(body, &in); err != nil {
			return reply{}, err
		}
		path, err := s.filePath(r, note)
		if err != nil {
			return reply{}, err
		}
		old, err := os.ReadFile(path)
		if err != nil {
			return reply{}, fail(http.StatusNotFound, "no such file")
		}
		if ver, _ := version(path); ver != in.Version {
			return reply{}, apiErr{http.StatusConflict, map[string]any{"error": "file changed on disk", "text": string(old), "version": ver}}
		}
		id := store.ID(r.PathValue("id"))
		write := func(text []byte) error {
			if err := os.WriteFile(path, text, 0o644); err != nil {
				return err
			}
			if note {
				return nil
			}
			return s.syncTitle(id)
		}
		if err := write([]byte(in.Text)); err != nil {
			return reply{}, err
		}
		ver, _ := version(path)
		key := "tasks/"
		if note {
			key = "notes/"
		}
		if info, err := os.Stat(path); err == nil {
			s.files[key+string(id)+".md"] = info.ModTime()
		}
		c := &change{Kind: "file"}
		if note {
			c.Note = string(id)
		} else {
			c.Task = string(id)
		}
		return reply{body: map[string]string{"version": ver}, change: c, undo: func() error { return write(old) }}, nil
	}
}

// syncTitle renames a task whose file heading changed, as `tk edit` does.
func (s *Server) syncTitle(id store.ID) error {
	title, ok, err := s.st.FileTitle(id)
	if err != nil || !ok {
		return err
	}
	t, _, err := s.st.Task(id)
	if err != nil || t.Title == title {
		return err
	}
	return s.st.Rename(id, title, s.now())
}

// ---- notes

func (s *Server) notes(r *http.Request, _ []byte) (reply, error) {
	ns, err := s.st.Notes(store.ID(r.URL.Query().Get("project")))
	if err != nil {
		return reply{}, err
	}
	out := []noteJSON{}
	for _, n := range ns {
		out = append(out, s.noteJSON(n))
	}
	sortBy(out, func(a, b noteJSON) bool { return a.Updated > b.Updated })
	return reply{body: out}, nil
}

func (s *Server) createNote(_ *http.Request, body []byte) (reply, error) {
	var in struct{ Project, Title string }
	if err := decode(body, &in); err != nil {
		return reply{}, err
	}
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	pt, err := v.project(in.Project)
	if err != nil {
		return reply{}, err
	}
	id, err := s.st.NewNoteID()
	if err != nil {
		return reply{}, err
	}
	title := strings.TrimSpace(in.Title)
	if err := os.MkdirAll(s.st.Dir+"/notes", 0o755); err != nil {
		return reply{}, err
	}
	if err := os.WriteFile(s.st.NoteFile(id), []byte("# "+title+"\n"), 0o644); err != nil {
		return reply{}, err
	}
	n, err := s.st.AddNote(id, pt.Name, title, s.now())
	if err != nil {
		os.Remove(s.st.NoteFile(id))
		return reply{}, err
	}
	return reply{body: s.noteJSON(n), change: &change{Kind: "note", Note: string(id), Project: string(pt.ID)},
		undo: func() error { return s.st.RemoveNote(id) }}, nil
}

func (s *Server) deleteNote(r *http.Request, _ []byte) (reply, error) {
	ns, err := s.st.Notes("")
	if err != nil {
		return reply{}, err
	}
	for _, n := range ns {
		if string(n.ID) == r.PathValue("id") {
			if err := s.st.RemoveNote(n.ID); err != nil {
				return reply{}, err
			}
			return reply{change: &change{Kind: "note", Note: string(n.ID), Project: string(n.Project)},
				undo: func() error { return s.st.Reinsert(store.Removed{Notes: []store.Note{n}}) }}, nil
		}
	}
	return reply{}, fail(http.StatusNotFound, "no such note")
}

// ---- ui state

func (s *Server) getUI(r *http.Request, _ []byte) (reply, error) {
	if v, ok := s.st.UIGet(r.PathValue("key")); ok {
		return reply{body: map[string]any{"value": v}}, nil
	}
	return reply{body: map[string]any{"value": nil}}, nil
}

func (s *Server) restoreUI(key string) undo {
	old, had := s.st.UIGet(key)
	return func() error {
		if had {
			return s.st.UISet(key, old)
		}
		return s.st.UIDel(key)
	}
}

func (s *Server) putUI(r *http.Request, body []byte) (reply, error) {
	var in struct{ Value string }
	if err := decode(body, &in); err != nil {
		return reply{}, err
	}
	key := r.PathValue("key")
	u := s.restoreUI(key)
	if err := s.st.UISet(key, in.Value); err != nil {
		return reply{}, err
	}
	return reply{change: &change{Kind: "ui"}, undo: u}, nil
}
