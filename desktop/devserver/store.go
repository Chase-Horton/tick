package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// The dev server keeps the whole tk store in memory. Its JSON shapes follow the
// `tk serve` API table in docs/windows-app/DESIGN.md and the Decisions list at its end.

const dateFmt = "2006-01-02"

type Project struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Position int    `json:"position"`
}

type TaskRow struct {
	ID         string
	Project    string
	Parent     string
	Position   int
	Sequential bool
	Title      string
	Status     string // open done cancelled blocked
	Priority   string
	Due        string
	Planned    string
	Estimate   int // minutes
	Tags       []string
	Created    time.Time
	Az         *AzJSON // the linked Azure Boards card, if any
}

// AzJSON is a linked task's Azure Boards card, as tk serve sends it.
type AzJSON struct {
	Card int    `json:"card"`
	URL  string `json:"url"`
}

type Event struct {
	Seq    int       `json:"seq"`
	Task   string    `json:"task"`
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"`
	Detail string    `json:"detail"`
}

type Session struct {
	Task  string
	Start time.Time
	End   *time.Time
}

type Note struct {
	ID      string    `json:"id"`
	Project string    `json:"project"`
	Title   string    `json:"title"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
}

type File struct {
	Text  string
	MTime time.Time
}

func (f File) Version() string { return fmt.Sprintf("%d-%d", len(f.Text), f.MTime.UnixNano()) }

type Store struct {
	Projects  []*Project
	Tasks     map[string]*TaskRow
	Events    []Event
	Sessions  []*Session
	Notes     map[string]*Note
	Files     map[string]*File // "task:<id>" or "note:<id>"
	DayOrder  map[string][]string
	UI        map[string]string
	NextID    int
	clockSkew time.Duration
}

func (s *Store) now() time.Time { return time.Now().Add(s.clockSkew) }
func (s *Store) today() string  { return s.now().Format(dateFmt) }

func (s *Store) newID(prefix string) string {
	s.NextID++
	return fmt.Sprintf("%s%03d", prefix, s.NextID)
}

func (s *Store) project(id string) *Project {
	for _, p := range s.Projects {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (s *Store) projectByName(name string) *Project {
	for _, p := range s.Projects {
		if strings.EqualFold(p.Name, name) || strings.HasPrefix(strings.ToLower(p.Name), strings.ToLower(name)) {
			return p
		}
	}
	return nil
}

// children returns a task's children (or a project's top-level tasks when parent is "") in position order.
func (s *Store) children(project, parent string) []*TaskRow {
	var out []*TaskRow
	for _, t := range s.Tasks {
		if t.Parent == parent && (parent != "" || t.Project == project) {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Position < out[j].Position })
	return out
}

func isOpen(t *TaskRow) bool { return t.Status == "open" || t.Status == "blocked" }

func (s *Store) openChildren(t *TaskRow) []*TaskRow {
	var out []*TaskRow
	for _, c := range s.children(t.Project, t.ID) {
		if isOpen(c) {
			out = append(out, c)
		}
	}
	return out
}

func (s *Store) running() *Session {
	for _, se := range s.Sessions {
		if se.End == nil {
			return se
		}
	}
	return nil
}

// red reports whether a task's work has stopped, per PLAN.md "Blocked and waiting".
func (s *Store) red(t *TaskRow) bool {
	if t.Status == "blocked" {
		return true
	}
	if !isOpen(t) {
		return false
	}
	kids := s.openChildren(t)
	if len(kids) == 0 {
		return false
	}
	if t.Sequential {
		return s.red(kids[0])
	}
	for _, k := range kids {
		if !s.red(k) {
			return false
		}
	}
	return true
}

func (s *Store) waiting(t *TaskRow) bool {
	if t.Parent == "" || !isOpen(t) {
		return false
	}
	p := s.Tasks[t.Parent]
	if p == nil || !p.Sequential {
		return s.waiting(p)
	}
	kids := s.openChildren(p)
	if len(kids) > 0 && kids[0].ID != t.ID {
		return true
	}
	return s.waiting(p)
}

func (s *Store) state(t *TaskRow) string {
	if r := s.running(); r != nil && r.Task == t.ID {
		return "running"
	}
	switch t.Status {
	case "done", "cancelled":
		return t.Status
	case "blocked":
		return "blocked"
	}
	if s.red(t) {
		return "red"
	}
	if s.waiting(t) {
		return "waiting"
	}
	return "open"
}

func (s *Store) descendants(id string) []string {
	out := []string{id}
	t := s.Tasks[id]
	if t == nil {
		return out
	}
	for _, c := range s.children(t.Project, id) {
		out = append(out, s.descendants(c.ID)...)
	}
	return out
}

func overlap(se *Session, from, to, now time.Time) time.Duration {
	end := now
	if se.End != nil {
		end = *se.End
	}
	a, b := se.Start, end
	if a.Before(from) {
		a = from
	}
	if b.After(to) {
		b = to
	}
	if b.Before(a) {
		return 0
	}
	return b.Sub(a)
}

func dayBounds(date string) (time.Time, time.Time) {
	d, _ := time.ParseInLocation(dateFmt, date, time.Local)
	return d, d.AddDate(0, 0, 1)
}

// logged sums the sessions of a task and its descendants in [from, to).
func (s *Store) logged(id string, from, to time.Time) int {
	ids := map[string]bool{}
	for _, d := range s.descendants(id) {
		ids[d] = true
	}
	now := s.now()
	var total time.Duration
	for _, se := range s.Sessions {
		if ids[se.Task] {
			total += overlap(se, from, to, now)
		}
	}
	return int(total.Seconds())
}

func (s *Store) loggedOn(id, date string) int {
	a, b := dayBounds(date)
	return s.logged(id, a, b)
}

func (s *Store) blockSince(t *TaskRow) (string, string) {
	if t.Status != "blocked" {
		return "", ""
	}
	for i := len(s.Events) - 1; i >= 0; i-- {
		e := s.Events[i]
		if e.Task == t.ID && e.Kind == "block" {
			return e.At.Format(dateFmt), e.Detail
		}
	}
	return "", ""
}

// redCause returns the blocked task behind a red parent, so its label can show the reason.
func (s *Store) redCause(t *TaskRow) *TaskRow {
	if t.Status == "blocked" {
		return t
	}
	for _, k := range s.openChildren(t) {
		if s.red(k) {
			return s.redCause(k)
		}
	}
	return nil
}

func (s *Store) completedOn(t *TaskRow) string {
	if t.Status != "done" {
		return ""
	}
	for i := len(s.Events) - 1; i >= 0; i-- {
		e := s.Events[i]
		if e.Task == t.ID && e.Kind == "done" {
			return e.At.Format(dateFmt)
		}
	}
	return ""
}

func (s *Store) hue(projectID string) int {
	if p := s.project(projectID); p != nil {
		return p.Position % 8
	}
	return 0
}

// TaskJSON is the task shape every endpoint returns.
type TaskJSON struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Project      string   `json:"project"`
	ProjectName  string   `json:"project_name"`
	Hue          int      `json:"hue"`
	Parent       *string  `json:"parent"`
	ParentTitle  *string  `json:"parent_title"`
	Status       string   `json:"status"`
	State        string   `json:"state"`
	BlockedSince *string  `json:"blocked_since"`
	BlockReason  *string  `json:"block_reason"`
	Priority     *string  `json:"priority"`
	Due          *string  `json:"due"`
	Planned      *string  `json:"planned"`
	Tags         []string `json:"tags"`
	Sequential   bool     `json:"sequential"`
	Step         *Step    `json:"step"`
	HasText      bool     `json:"has_text"`
	Estimate     *int     `json:"estimate"`
	LoggedToday  int      `json:"logged_today"`
	LoggedTotal  int      `json:"logged_total"`
	Children     []string `json:"children"`
	Completed    *string  `json:"completed"`
	Depth        *int     `json:"depth,omitempty"`
	LoggedDay    *int     `json:"logged_day,omitempty"`
	Urgency      *float64 `json:"urgency,omitempty"`
	Az           *AzJSON  `json:"az"`
}

type Step struct {
	N  int `json:"n"`
	Of int `json:"of"`
}

func strp(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (s *Store) json(t *TaskRow) TaskJSON {
	j := TaskJSON{
		ID: t.ID, Title: t.Title, Project: t.Project, Hue: s.hue(t.Project),
		Status: t.Status, State: s.state(t), Priority: strp(t.Priority), Due: strp(t.Due),
		Planned: strp(t.Planned), Tags: append([]string{}, t.Tags...), Sequential: t.Sequential,
		Children: []string{}, Completed: strp(s.completedOn(t)), Az: t.Az,
	}
	if p := s.project(t.Project); p != nil {
		j.ProjectName = p.Name
	}
	if t.Estimate > 0 {
		e := t.Estimate
		j.Estimate = &e
	}
	if t.Parent != "" {
		j.Parent = strp(t.Parent)
		if p := s.Tasks[t.Parent]; p != nil {
			j.ParentTitle = strp(p.Title)
			if p.Sequential {
				sib := s.children(p.Project, p.ID)
				for i, c := range sib {
					if c.ID == t.ID {
						j.Step = &Step{N: i + 1, Of: len(sib)}
					}
				}
			}
		}
	}
	if j.State == "red" || j.State == "blocked" {
		if c := s.redCause(t); c != nil {
			since, reason := s.blockSince(c)
			j.BlockedSince, j.BlockReason = strp(since), strp(reason)
		}
	}
	for _, c := range s.children(t.Project, t.ID) {
		j.Children = append(j.Children, c.ID)
	}
	if f := s.Files["task:"+t.ID]; f != nil {
		body := strings.TrimSpace(strings.TrimPrefix(f.Text, "# "+t.Title))
		j.HasText = body != ""
	}
	j.LoggedToday = s.loggedOn(t.ID, s.today())
	j.LoggedTotal = s.logged(t.ID, time.Time{}, s.now().Add(time.Hour))
	return j
}

func (s *Store) event(task, kind, detail string) {
	seq := len(s.Events) + 1
	s.Events = append(s.Events, Event{Seq: seq, Task: task, At: s.now(), Kind: kind, Detail: detail})
}

func (s *Store) setFileTitle(t *TaskRow) {
	f := s.Files["task:"+t.ID]
	if f == nil {
		s.Files["task:"+t.ID] = &File{Text: "# " + t.Title + "\n", MTime: s.now()}
		return
	}
	lines := strings.SplitN(f.Text, "\n", 2)
	rest := ""
	if len(lines) == 2 {
		rest = lines[1]
	}
	f.Text = "# " + t.Title + "\n" + rest
	f.MTime = s.now()
}

// stopTimer closes the running session, if any.
func (s *Store) stopTimer() *Session {
	r := s.running()
	if r == nil {
		return nil
	}
	n := s.now()
	r.End = &n
	s.event(r.Task, "stop", "")
	return r
}

// urgency ranks backlog rows like `tk next`: priority plus due proximity.
func (s *Store) urgency(t *TaskRow) float64 {
	u := map[string]float64{"h": 6, "m": 3.5, "l": 1}[t.Priority]
	if t.Due != "" {
		d, _ := time.ParseInLocation(dateFmt, t.Due, time.Local)
		days := d.Sub(mustDay(s.today())).Hours() / 24
		switch {
		case days < 0:
			u += 8
		case days < 7:
			u += 6 - days*0.6
		default:
			u += 1
		}
	}
	u += float64(s.now().Sub(t.Created).Hours()/24) * 0.02
	return u
}

func mustDay(d string) time.Time {
	t, _ := time.ParseInLocation(dateFmt, d, time.Local)
	return t
}
