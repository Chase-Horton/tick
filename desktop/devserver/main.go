// Command devserver is an in-memory stand-in for `tk serve`. It speaks the API in
// docs/windows-app/DESIGN.md so the desktop app can be built and tested before the
// real server lands. It also records every request for the Playwright checks.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

type server struct {
	mu      sync.Mutex
	s       *Store
	undo    []string // snapshots, newest last
	token   string
	skew    time.Duration
	subs    map[chan []byte]bool
	seq     int
	reqLog  []logged
	latency time.Duration
}

type logged struct {
	Method string          `json:"method"`
	Path   string          `json:"path"`
	Body   json.RawMessage `json:"body,omitempty"`
}

func main() {
	addr := flag.String("addr", "127.0.0.1:7878", "listen address")
	token := flag.String("token", "dev-token", "bearer token")
	now := flag.String("now", "", "pretend the clock reads this local time, as 2006-01-02T15:04")
	flag.Parse()
	var skew time.Duration
	if *now != "" {
		t, err := time.ParseInLocation("2006-01-02T15:04", *now, time.Local)
		if err != nil {
			log.Fatal(err)
		}
		skew = time.Until(t)
	}
	sv := &server{s: seed(skew), token: *token, skew: skew, subs: map[chan []byte]bool{}}
	log.Printf("tk devserver on http://%s (token %q)", *addr, *token)
	log.Fatal(http.ListenAndServe(*addr, sv.routes()))
}

type httpErr struct {
	code int
	body any
}

func (e httpErr) Error() string { return fmt.Sprint(e.body) }

func fail(code int, msg string) error { return httpErr{code, map[string]string{"error": msg}} }

type handler func(r *http.Request, body []byte) (any, error)

// ev describes the change a write makes, for the stream.
type ev struct{ kind, task, project, date string }

func (sv *server) routes() http.Handler {
	mux := http.NewServeMux()
	read := func(pattern string, h handler) { mux.Handle(pattern, sv.wrap(h, false)) }
	write := func(pattern string, h handler) { mux.Handle(pattern, sv.wrap(h, true)) }

	mux.HandleFunc("GET /stream", sv.stream)
	read("GET /timer", sv.getTimer)
	write("POST /timer/start", sv.startTimer)
	write("POST /timer/stop", sv.stopTimer)
	read("GET /projects", sv.getProjects)
	read("GET /search", sv.search)
	read("GET /days", sv.getDays)
	write("PUT /days/{date}/order", sv.putOrder)
	write("PUT /days/{date}/state", sv.putDayState)
	read("GET /days/{date}/review", sv.review)
	read("GET /tasks/titles", sv.titles)
	read("GET /tasks/{id}", sv.getTask)
	write("PATCH /tasks/{id}", sv.patchTask)
	write("POST /tasks", sv.createTask)
	write("POST /tasks/{id}/move", sv.moveTask)
	write("POST /tasks/{id}/done", sv.done)
	write("POST /tasks/{id}/reopen", sv.status("open", "reopened"))
	write("POST /tasks/{id}/block", sv.block)
	write("POST /tasks/{id}/unblock", sv.status("open", "unblock"))
	write("DELETE /tasks/{id}", sv.deleteTask)
	read("GET /tasks/{id}/file", sv.getFile("task"))
	write("PUT /tasks/{id}/file", sv.putFile("task"))
	write("POST /tasks/{id}/edit", func(*http.Request, []byte) (any, error) { return map[string]bool{"ok": true}, nil })
	mux.Handle("POST /undo", sv.wrap(sv.undoLast, false))
	read("GET /backlog", sv.backlog)
	read("GET /projects/{id}/tree", sv.tree)
	write("POST /projects", sv.createProject)
	write("PATCH /projects/{id}", sv.patchProject)
	write("DELETE /projects/{id}", sv.deleteProject)
	write("POST /projects/{id}/move", sv.moveProject)
	read("GET /sessions", sv.sessions)
	read("GET /time", sv.timeReport)
	read("GET /notes", sv.notes)
	write("POST /notes", sv.createNote)
	read("GET /notes/{id}/file", sv.getFile("note"))
	write("PUT /notes/{id}/file", sv.putFile("note"))
	write("DELETE /notes/{id}", sv.deleteNote)
	read("GET /ui/{key}", sv.getUI)
	write("PUT /ui/{key}", sv.putUI)

	// Test hooks, outside the tk serve API.
	mux.HandleFunc("GET /__log", func(w http.ResponseWriter, r *http.Request) {
		sv.mu.Lock()
		defer sv.mu.Unlock()
		writeJSON(w, 200, sv.reqLog)
	})
	mux.HandleFunc("POST /__reset", func(w http.ResponseWriter, r *http.Request) {
		sv.mu.Lock()
		sv.s, sv.undo, sv.reqLog = seed(sv.skew), nil, nil
		sv.mu.Unlock()
		sv.broadcast(ev{kind: "reset"})
		w.WriteHeader(204)
	})
	// Simulate an edit in nvim: append a line to a task file on "disk".
	mux.HandleFunc("POST /__touch/{id}", func(w http.ResponseWriter, r *http.Request) {
		sv.mu.Lock()
		f := sv.s.Files["task:"+r.PathValue("id")]
		if f != nil {
			f.Text += "Edited in nvim.\n"
			f.MTime = time.Now().Add(sv.skew)
		}
		sv.mu.Unlock()
		sv.broadcast(ev{kind: "file", task: r.PathValue("id")})
		w.WriteHeader(204)
	})
	return sv.cors(mux)
}

// cors lets the Vite dev server and a browser build call the API directly.
func (sv *server) cors(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
		if r.Method == http.MethodOptions {
			w.WriteHeader(204)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/__") && r.Header.Get("Authorization") != "Bearer "+sv.token {
			writeJSON(w, 401, map[string]string{"error": "unauthorized"})
			return
		}
		h.ServeHTTP(w, r)
	})
}

func (sv *server) wrap(h handler, snapshot bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		sv.mu.Lock()
		entry := logged{Method: r.Method, Path: r.URL.RequestURI()}
		if json.Valid(body) {
			entry.Body = body
		}
		sv.reqLog = append(sv.reqLog, entry)
		var snap []byte
		if snapshot {
			snap, _ = json.Marshal(sv.s)
		}
		out, err := h(r, body)
		if err == nil && snapshot {
			sv.undo = append(sv.undo, string(snap))
		}
		sv.mu.Unlock()
		if err != nil {
			if he, ok := err.(httpErr); ok {
				writeJSON(w, he.code, he.body)
				return
			}
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if e, ok := out.(evOut); ok {
			sv.broadcast(e.ev)
			out = e.body
		}
		if out == nil {
			w.WriteHeader(204)
			return
		}
		writeJSON(w, 200, out)
	})
}

// evOut pairs a response with the change event it announces.
type evOut struct {
	body any
	ev   ev
}

func changed(body any, kind, task, project, date string) evOut {
	return evOut{body, ev{kind, task, project, date}}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func (sv *server) stream(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no flush", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch := make(chan []byte, 16)
	sv.mu.Lock()
	sv.subs[ch] = true
	sv.mu.Unlock()
	defer func() {
		sv.mu.Lock()
		delete(sv.subs, ch)
		sv.mu.Unlock()
	}()
	fmt.Fprint(w, ": hello\n\n")
	fl.Flush()
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case b := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", b)
			fl.Flush()
		case <-tick.C:
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		}
	}
}

func (sv *server) broadcast(e ev) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	sv.seq++
	m := map[string]any{"seq": sv.seq, "kind": e.kind}
	for k, v := range map[string]string{"task": e.task, "project": e.project, "date": e.date} {
		if v != "" {
			m[k] = v
		}
	}
	if e.kind == "file" && strings.HasPrefix(e.task, "n") {
		m["note"], m["task"] = e.task, nil
	}
	b, _ := json.Marshal(m)
	for ch := range sv.subs {
		select {
		case ch <- b:
		default:
		}
	}
}

func decode(body []byte, v any) error {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	return json.Unmarshal(body, v)
}

func (sv *server) task(r *http.Request) (*TaskRow, error) {
	t := sv.s.Tasks[r.PathValue("id")]
	if t == nil {
		return nil, fail(404, "no such task")
	}
	return t, nil
}

// ---- timer

func (sv *server) timerJSON() any {
	r := sv.s.running()
	if r == nil {
		return nil
	}
	t := sv.s.Tasks[r.Task]
	return map[string]any{"task": sv.s.json(t), "started": r.Start.Format(time.RFC3339)}
}

func (sv *server) getTimer(*http.Request, []byte) (any, error) {
	if t := sv.timerJSON(); t != nil {
		return t, nil
	}
	return json.RawMessage("null"), nil
}

func (sv *server) startTimer(r *http.Request, body []byte) (any, error) {
	var in struct{ Task string }
	if err := decode(body, &in); err != nil {
		return nil, err
	}
	s := sv.s
	t := s.Tasks[in.Task]
	if t == nil {
		return nil, fail(404, "no such task")
	}
	for {
		kids := s.openChildren(t)
		if len(kids) == 0 {
			break
		}
		if !t.Sequential {
			var list []TaskJSON
			for _, k := range kids {
				if k.Status != "blocked" {
					list = append(list, s.json(k))
				}
			}
			return nil, httpErr{409, map[string]any{"error": "pick a subtask", "children": list}}
		}
		t = kids[0]
	}
	if !isOpen(t) {
		return nil, fail(400, "task is not open")
	}
	warning := ""
	if s.waiting(t) {
		warning = "This step is waiting on an earlier one."
	}
	if r := s.running(); r != nil && r.Task == t.ID {
		return changed(sv.timerJSON(), "timer", t.ID, t.Project, ""), nil
	}
	s.stopTimer()
	if t.Status == "blocked" {
		t.Status = "open"
		s.event(t.ID, "unblock", "")
	}
	s.Sessions = append(s.Sessions, &Session{Task: t.ID, Start: s.now()})
	s.event(t.ID, "start", "")
	out := map[string]any{"task": s.json(t), "started": s.now().Format(time.RFC3339)}
	if warning != "" {
		out["warning"] = warning
	}
	return changed(out, "timer", t.ID, t.Project, ""), nil
}

func (sv *server) stopTimer(*http.Request, []byte) (any, error) {
	se := sv.s.stopTimer()
	if se == nil {
		return nil, nil
	}
	return changed(nil, "timer", se.Task, sv.s.Tasks[se.Task].Project, ""), nil
}

// ---- projects

type projectJSON struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Position int    `json:"position"`
	Hue      int    `json:"hue"`
	Open     int    `json:"open"`
	Total    int    `json:"total"`
	Red      bool   `json:"red"`
	Logged   int    `json:"logged"`
}

func (sv *server) projectJSON(p *Project) projectJSON {
	s := sv.s
	j := projectJSON{ID: p.ID, Name: p.Name, Position: p.Position, Hue: p.Position % 8}
	for _, t := range s.Tasks {
		if t.Project != p.ID || len(s.children(t.Project, t.ID)) > 0 {
			continue
		}
		if t.Status != "cancelled" {
			j.Total++
		}
		if isOpen(t) {
			j.Open++
		}
	}
	tops := s.children(p.ID, "")
	anyOpen, allRed := false, true
	for _, t := range tops {
		if isOpen(t) {
			anyOpen = true
			allRed = allRed && s.red(t)
		}
		j.Logged += s.logged(t.ID, time.Time{}, s.now().Add(time.Hour))
	}
	j.Red = anyOpen && allRed
	return j
}

func (sv *server) getProjects(*http.Request, []byte) (any, error) {
	out := []projectJSON{}
	ps := append([]*Project{}, sv.s.Projects...)
	sort.Slice(ps, func(i, j int) bool { return ps[i].Position < ps[j].Position })
	for _, p := range ps {
		out = append(out, sv.projectJSON(p))
	}
	return out, nil
}

func (sv *server) tree(r *http.Request, _ []byte) (any, error) {
	s := sv.s
	p := s.project(r.PathValue("id"))
	if p == nil {
		return nil, fail(404, "no such project")
	}
	withDone := r.URL.Query().Get("done") == "1"
	out := []TaskJSON{}
	var walk func(parent string, depth int)
	walk = func(parent string, depth int) {
		for _, t := range s.children(p.ID, parent) {
			if !withDone && !isOpen(t) && s.completedOn(t) != s.today() {
				continue
			}
			j := s.json(t)
			d := depth
			j.Depth = &d
			out = append(out, j)
			walk(t.ID, depth+1)
		}
	}
	walk("", 0)
	return map[string]any{"project": sv.projectJSON(p), "tasks": out}, nil
}

func (sv *server) createProject(_ *http.Request, body []byte) (any, error) {
	var in struct{ Name string }
	decode(body, &in)
	if strings.TrimSpace(in.Name) == "" {
		return nil, fail(400, "name required")
	}
	if sv.s.projectByName(in.Name) != nil && strings.EqualFold(sv.s.projectByName(in.Name).Name, in.Name) {
		return nil, fail(409, "a project with that name exists")
	}
	p := &Project{ID: sv.s.newID("p"), Name: strings.TrimSpace(in.Name), Position: len(sv.s.Projects)}
	sv.s.Projects = append(sv.s.Projects, p)
	return changed(sv.projectJSON(p), "project", "", p.ID, ""), nil
}

func (sv *server) patchProject(r *http.Request, body []byte) (any, error) {
	p := sv.s.project(r.PathValue("id"))
	if p == nil {
		return nil, fail(404, "no such project")
	}
	var in struct{ Name string }
	decode(body, &in)
	if in.Name != "" {
		p.Name = in.Name
	}
	return changed(sv.projectJSON(p), "project", "", p.ID, ""), nil
}

func (sv *server) deleteProject(r *http.Request, _ []byte) (any, error) {
	p := sv.s.project(r.PathValue("id"))
	if p == nil {
		return nil, fail(404, "no such project")
	}
	if sv.projectJSON(p).Open > 0 && r.URL.Query().Get("force") != "1" {
		return nil, fail(409, "project has open tasks")
	}
	for id, t := range sv.s.Tasks {
		if t.Project == p.ID {
			delete(sv.s.Tasks, id)
		}
	}
	var keep []*Project
	for _, q := range sv.s.Projects {
		if q != p {
			q.Position = len(keep)
			keep = append(keep, q)
		}
	}
	sv.s.Projects = keep
	return changed(nil, "project", "", p.ID, ""), nil
}

func (sv *server) moveProject(r *http.Request, body []byte) (any, error) {
	p := sv.s.project(r.PathValue("id"))
	if p == nil {
		return nil, fail(404, "no such project")
	}
	var in struct{ Position int }
	decode(body, &in)
	var rest []*Project
	for _, q := range sv.s.Projects {
		if q != p {
			rest = append(rest, q)
		}
	}
	sort.Slice(rest, func(i, j int) bool { return rest[i].Position < rest[j].Position })
	pos := max(0, min(in.Position, len(rest)))
	rest = append(rest[:pos], append([]*Project{p}, rest[pos:]...)...)
	for i, q := range rest {
		q.Position = i
	}
	sv.s.Projects = rest
	return changed(sv.projectJSON(p), "project", "", p.ID, ""), nil
}

// ---- days

func dates(from, to string) []string {
	a, b := mustDay(from), mustDay(to)
	var out []string
	for d := a; !d.After(b) && len(out) < 93; d = d.AddDate(0, 0, 1) {
		out = append(out, d.Format(dateFmt))
	}
	return out
}

func (sv *server) day(date string) map[string]any {
	s := sv.s
	today := s.today()
	var open, done []*TaskRow
	for _, t := range s.Tasks {
		switch {
		case isOpen(t) && date >= today && (t.Planned == date || (date == today && t.Planned != "" && t.Planned < today)):
			open = append(open, t)
		case t.Status == "done" && s.completedOn(t) == date:
			done = append(done, t)
		}
	}
	rank := map[string]int{}
	for i, id := range s.DayOrder[date] {
		rank[id] = i + 1
	}
	sort.Slice(open, func(i, j int) bool {
		ri, rj := rank[open[i].ID], rank[open[j].ID]
		if (ri == 0) != (rj == 0) {
			return ri != 0
		}
		if ri != rj {
			return ri < rj
		}
		if open[i].Planned != open[j].Planned {
			return open[i].Planned < open[j].Planned
		}
		if open[i].Project != open[j].Project {
			return s.hue(open[i].Project) < s.hue(open[j].Project)
		}
		return open[i].Position < open[j].Position
	})
	sort.Slice(done, func(i, j int) bool { return done[i].Position < done[j].Position })

	listed := map[string]bool{}
	withDay := func(ts []*TaskRow) []TaskJSON {
		out := []TaskJSON{}
		for _, t := range ts {
			listed[t.ID] = true
			j := s.json(t)
			l := s.loggedOn(t.ID, date)
			j.LoggedDay = &l
			out = append(out, j)
		}
		return out
	}
	tasks, doneJ := withDay(open), withDay(done)

	crumbs := []map[string]any{}
	if date < today {
		seen := map[string]bool{}
		a, b := dayBounds(date)
		for _, se := range s.Sessions {
			t := s.Tasks[se.Task]
			if t == nil || seen[t.ID] || listed[t.ID] || overlap(se, a, b, s.now()) == 0 {
				continue
			}
			seen[t.ID] = true
			crumbs = append(crumbs, map[string]any{"task": s.json(t), "logged": s.loggedOn(t.ID, date)})
		}
	}
	var logged, est, remaining int
	for _, j := range append(append([]TaskJSON{}, tasks...), doneJ...) {
		logged += *j.LoggedDay
		if j.Estimate != nil {
			est += *j.Estimate * 60
		}
	}
	for _, j := range tasks {
		if j.Estimate != nil {
			remaining += max(0, *j.Estimate*60-j.LoggedTotal)
		}
	}
	for _, c := range crumbs {
		logged += c["logged"].(int)
	}
	return map[string]any{
		"date": date, "tasks": tasks, "done": doneJ, "breadcrumbs": crumbs,
		"planned": s.UI["planned:"+date] == "1", "shutdown": s.UI["shutdown:"+date] == "1",
		"workload": map[string]int{"logged": logged, "estimate": est, "remaining": remaining},
	}
}

func (sv *server) getDays(r *http.Request, _ []byte) (any, error) {
	q := r.URL.Query()
	from, to := q.Get("from"), q.Get("to")
	if from == "" {
		from = sv.s.today()
	}
	if to == "" {
		to = from
	}
	out := []map[string]any{}
	for _, d := range dates(from, to) {
		out = append(out, sv.day(d))
	}
	return map[string]any{"today": sv.s.today(), "now": sv.s.now().Format(time.RFC3339),
		"threshold": atoiOr(sv.s.UI["workload_threshold"], 360), "days": out}, nil
}

func atoiOr(s string, d int) int {
	var n int
	if _, err := fmt.Sscan(s, &n); err != nil {
		return d
	}
	return n
}

func (sv *server) putOrder(r *http.Request, body []byte) (any, error) {
	var ids []string
	if err := decode(body, &ids); err != nil {
		return nil, err
	}
	sv.s.DayOrder[r.PathValue("date")] = ids
	return changed(nil, "order", "", "", r.PathValue("date")), nil
}

func (sv *server) putDayState(r *http.Request, body []byte) (any, error) {
	var in struct{ Planned, Shutdown *bool }
	decode(body, &in)
	d := r.PathValue("date")
	set := func(k string, v *bool) {
		if v == nil {
			return
		}
		if *v {
			sv.s.UI[k+":"+d] = "1"
		} else {
			delete(sv.s.UI, k+":"+d)
		}
	}
	set("planned", in.Planned)
	set("shutdown", in.Shutdown)
	if in.Shutdown != nil && *in.Shutdown {
		sv.s.stopTimer()
	}
	return changed(nil, "day", "", "", d), nil
}

func (sv *server) review(r *http.Request, _ []byte) (any, error) {
	s := sv.s
	date := r.PathValue("date")
	a, b := dayBounds(date)
	worked := []map[string]any{}
	missed := []TaskJSON{}
	seen := map[string]bool{}
	byProject := map[string]int{}
	total := 0
	for _, se := range s.Sessions {
		t := s.Tasks[se.Task]
		if t == nil || overlap(se, a, b, s.now()) == 0 {
			continue
		}
		d := int(overlap(se, a, b, s.now()).Seconds())
		total += d
		byProject[t.Project] += d
		if !seen[t.ID] {
			seen[t.ID] = true
			worked = append(worked, map[string]any{"task": s.json(t), "logged": s.loggedOn(t.ID, date)})
		}
	}
	day := sv.day(date)
	est := 0
	for _, j := range day["tasks"].([]TaskJSON) {
		if !seen[j.ID] && len(j.Children) == 0 {
			missed = append(missed, j)
		}
		if j.Estimate != nil {
			est += *j.Estimate * 60
		}
	}
	for _, j := range day["done"].([]TaskJSON) {
		if j.Estimate != nil {
			est += *j.Estimate * 60
		}
	}
	bp := []map[string]any{}
	for _, p := range s.Projects {
		if byProject[p.ID] > 0 {
			bp = append(bp, map[string]any{"project": p.ID, "name": p.Name, "hue": p.Position % 8, "logged": byProject[p.ID]})
		}
	}
	return map[string]any{"date": date, "worked": worked, "missed": missed, "total": total, "estimate": est, "by_project": bp}, nil
}

// ---- tasks

func (sv *server) getTask(r *http.Request, _ []byte) (any, error) {
	s := sv.s
	t, err := sv.task(r)
	if err != nil {
		return nil, err
	}
	kids := []TaskJSON{}
	for _, c := range s.children(t.Project, t.ID) {
		kids = append(kids, s.json(c))
	}
	chain := []map[string]string{}
	for p := s.Tasks[t.Parent]; p != nil; p = s.Tasks[p.Parent] {
		chain = append([]map[string]string{{"id": p.ID, "title": p.Title}}, chain...)
	}
	events := []Event{}
	for _, e := range s.Events {
		if e.Task == t.ID && e.Kind != "start" && e.Kind != "stop" {
			events = append(events, e)
		}
	}
	sort.Slice(events, func(i, j int) bool { return events[i].At.Before(events[j].At) })
	perDay := map[string]int{}
	ids := map[string]bool{}
	for _, d := range s.descendants(t.ID) {
		ids[d] = true
	}
	for _, se := range s.Sessions {
		if ids[se.Task] {
			end := s.now()
			if se.End != nil {
				end = *se.End
			}
			perDay[se.Start.Format(dateFmt)] += int(end.Sub(se.Start).Seconds())
		}
	}
	days := []map[string]any{}
	for d, l := range perDay {
		days = append(days, map[string]any{"date": d, "logged": l})
	}
	sort.Slice(days, func(i, j int) bool { return days[i]["date"].(string) > days[j]["date"].(string) })
	return map[string]any{"task": s.json(t), "children": kids, "chain": chain, "events": events, "days": days}, nil
}

func (sv *server) patchTask(r *http.Request, body []byte) (any, error) {
	s := sv.s
	t, err := sv.task(r)
	if err != nil {
		return nil, err
	}
	var in map[string]json.RawMessage
	if err := decode(body, &in); err != nil {
		return nil, err
	}
	str := func(k string) string {
		var v *string
		json.Unmarshal(in[k], &v)
		if v == nil {
			return ""
		}
		return *v
	}
	date := func(k string) (string, error) {
		v := str(k)
		if v == "" {
			return "", nil
		}
		if d := s.parseDate(v); d != "" {
			return d, nil
		}
		return "", fail(400, "bad date for "+k)
	}
	oldPlanned := t.Planned
	for k := range in {
		switch k {
		case "title":
			if v := strings.TrimSpace(str(k)); v != "" && v != t.Title {
				s.event(t.ID, "renamed", t.Title)
				t.Title = v
				s.setFileTitle(t)
			}
		case "planned":
			if t.Planned, err = date(k); err != nil {
				return nil, err
			}
		case "due":
			if t.Due, err = date(k); err != nil {
				return nil, err
			}
		case "priority":
			t.Priority = str(k)
		case "tags":
			json.Unmarshal(in[k], &t.Tags)
		case "estimate":
			var v *int
			json.Unmarshal(in[k], &v)
			t.Estimate = 0
			if v != nil {
				t.Estimate = *v
			}
		case "sequential":
			json.Unmarshal(in[k], &t.Sequential)
		default:
			return nil, fail(400, "unknown field "+k)
		}
	}
	return changed(s.json(t), "task", t.ID, t.Project, firstNonEmpty(t.Planned, oldPlanned)), nil
}

func firstNonEmpty(a ...string) string {
	for _, s := range a {
		if s != "" {
			return s
		}
	}
	return ""
}

func (sv *server) createTask(_ *http.Request, body []byte) (any, error) {
	s := sv.s
	var in struct {
		Text, Project, Parent, Planned string
		Position                       *int
	}
	if err := decode(body, &in); err != nil {
		return nil, err
	}
	t := &TaskRow{ID: s.newID("t"), Status: "open", Created: s.now(), Project: in.Project}
	if in.Parent != "" {
		p := s.Tasks[in.Parent]
		if p == nil {
			return nil, fail(404, "no such parent")
		}
		t.Parent, t.Project = p.ID, p.Project
	}
	if in.Planned != "" {
		t.Planned = s.parseDate(in.Planned)
	}
	t.Title = s.parseDirectives(in.Text, t)
	if t.Title == "" {
		return nil, fail(400, "title required")
	}
	if t.Project == "" {
		t.Project = s.Projects[len(s.Projects)-1].ID
		if p := s.projectByName("inbox"); p != nil {
			t.Project = p.ID
		}
	}
	sib := s.children(t.Project, t.Parent)
	pos := len(sib)
	if in.Position != nil {
		pos = max(0, min(*in.Position, len(sib)))
	}
	for _, x := range sib[pos:] {
		x.Position++
	}
	t.Position = pos
	s.Tasks[t.ID] = t
	s.setFileTitle(t)
	s.event(t.ID, "created", "")
	if t.Planned != "" {
		s.DayOrder[t.Planned] = append(s.DayOrder[t.Planned], t.ID)
	}
	return changed(s.json(t), "task", t.ID, t.Project, t.Planned), nil
}

func (sv *server) moveTask(r *http.Request, body []byte) (any, error) {
	s := sv.s
	t, err := sv.task(r)
	if err != nil {
		return nil, err
	}
	var in struct {
		Project  string
		Parent   *string
		Position *int
	}
	if err := decode(body, &in); err != nil {
		return nil, err
	}
	parent := t.Parent
	if in.Parent != nil {
		parent = *in.Parent
	}
	project := t.Project
	if in.Project != "" {
		project = in.Project
	}
	if parent != "" {
		p := s.Tasks[parent]
		if p == nil {
			return nil, fail(404, "no such parent")
		}
		for _, d := range s.descendants(t.ID) {
			if d == parent {
				return nil, fail(400, "cannot move a task under itself")
			}
		}
		project = p.Project
	}
	if s.project(project) == nil {
		return nil, fail(404, "no such project")
	}
	old := t.Project
	// Close the gap in the old sibling list, then open one in the new.
	for _, x := range s.children(t.Project, t.Parent) {
		if x.Position > t.Position {
			x.Position--
		}
	}
	t.Parent = ""
	t.Position = -1
	sib := []*TaskRow{}
	for _, x := range s.children(project, parent) {
		if x != t {
			sib = append(sib, x)
		}
	}
	pos := len(sib)
	if in.Position != nil {
		pos = max(0, min(*in.Position, len(sib)))
	}
	for i, x := range sib {
		if i >= pos {
			x.Position = i + 1
		} else {
			x.Position = i
		}
	}
	t.Parent, t.Position = parent, pos
	for _, d := range s.descendants(t.ID) {
		s.Tasks[d].Project = project
	}
	if old != project {
		s.event(t.ID, "moved", old)
	}
	return changed(s.json(t), "task", t.ID, project, t.Planned), nil
}

func (sv *server) done(r *http.Request, body []byte) (any, error) {
	s := sv.s
	t, err := sv.task(r)
	if err != nil {
		return nil, err
	}
	var in struct{ Cascade bool }
	decode(body, &in)
	if kids := s.openChildren(t); len(kids) > 0 {
		if !in.Cascade {
			list := []TaskJSON{}
			for _, k := range kids {
				list = append(list, s.json(k))
			}
			return nil, httpErr{409, map[string]any{"error": "open subtasks", "children": list}}
		}
		for _, d := range s.descendants(t.ID)[1:] {
			if c := s.Tasks[d]; isOpen(c) {
				sv.finish(c)
			}
		}
	}
	sv.finish(t)
	return changed(s.json(t), "task", t.ID, t.Project, s.today()), nil
}

func (sv *server) finish(t *TaskRow) {
	if r := sv.s.running(); r != nil && r.Task == t.ID {
		sv.s.stopTimer()
	}
	t.Status = "done"
	sv.s.event(t.ID, "done", "")
}

func (sv *server) status(to, kind string) handler {
	return func(r *http.Request, _ []byte) (any, error) {
		t, err := sv.task(r)
		if err != nil {
			return nil, err
		}
		t.Status = to
		sv.s.event(t.ID, kind, "")
		return changed(sv.s.json(t), "task", t.ID, t.Project, t.Planned), nil
	}
}

func (sv *server) block(r *http.Request, body []byte) (any, error) {
	t, err := sv.task(r)
	if err != nil {
		return nil, err
	}
	var in struct{ Reason string }
	decode(body, &in)
	if rn := sv.s.running(); rn != nil && rn.Task == t.ID {
		sv.s.stopTimer()
	}
	t.Status = "blocked"
	sv.s.event(t.ID, "block", strings.TrimSpace(in.Reason))
	return changed(sv.s.json(t), "task", t.ID, t.Project, t.Planned), nil
}

func (sv *server) deleteTask(r *http.Request, _ []byte) (any, error) {
	s := sv.s
	t, err := sv.task(r)
	if err != nil {
		return nil, err
	}
	if rn := s.running(); rn != nil {
		for _, d := range s.descendants(t.ID) {
			if d == rn.Task {
				s.stopTimer()
			}
		}
	}
	for _, x := range s.children(t.Project, t.Parent) {
		if x.Position > t.Position {
			x.Position--
		}
	}
	for _, d := range s.descendants(t.ID) {
		delete(s.Tasks, d)
		delete(s.Files, "task:"+d)
	}
	return changed(nil, "task", t.ID, t.Project, t.Planned), nil
}

func (sv *server) undoLast(*http.Request, []byte) (any, error) {
	if len(sv.undo) == 0 {
		return nil, fail(409, "nothing to undo")
	}
	last := sv.undo[len(sv.undo)-1]
	sv.undo = sv.undo[:len(sv.undo)-1]
	ns := &Store{}
	if err := json.Unmarshal([]byte(last), ns); err != nil {
		return nil, err
	}
	ns.clockSkew = sv.skew
	sv.s = ns
	return changed(map[string]bool{"ok": true}, "undo", "", "", ""), nil
}

func (sv *server) backlog(r *http.Request, _ []byte) (any, error) {
	s := sv.s
	all := r.URL.Query().Get("all") == "1"
	out := []TaskJSON{}
	for _, t := range s.Tasks {
		if !isOpen(t) || t.Planned != "" || len(s.openChildren(t)) > 0 {
			continue
		}
		j := s.json(t)
		if !all && (j.State == "red" || j.State == "blocked" || j.State == "waiting") {
			continue
		}
		u := s.urgency(t)
		j.Urgency = &u
		out = append(out, j)
	}
	sort.Slice(out, func(i, j int) bool { return *out[i].Urgency > *out[j].Urgency })
	return out, nil
}

func (sv *server) titles(r *http.Request, _ []byte) (any, error) {
	out := map[string]map[string]string{}
	for _, id := range strings.Split(r.URL.Query().Get("ids"), ",") {
		if t := sv.s.Tasks[id]; t != nil {
			out[id] = map[string]string{"title": t.Title, "state": sv.s.state(t)}
		}
	}
	return out, nil
}

func (sv *server) search(r *http.Request, _ []byte) (any, error) {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	tasks, notes := []TaskJSON{}, []*Note{}
	if q != "" {
		for _, t := range sv.s.Tasks {
			f := sv.s.Files["task:"+t.ID]
			if strings.Contains(strings.ToLower(t.Title), q) || (f != nil && strings.Contains(strings.ToLower(f.Text), q)) {
				tasks = append(tasks, sv.s.json(t))
			}
		}
		for _, n := range sv.s.Notes {
			f := sv.s.Files["note:"+n.ID]
			if strings.Contains(strings.ToLower(n.Title), q) || (f != nil && strings.Contains(strings.ToLower(f.Text), q)) {
				notes = append(notes, n)
			}
		}
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].Title < tasks[j].Title })
	if len(tasks) > 30 {
		tasks = tasks[:30]
	}
	return map[string]any{"tasks": tasks, "notes": notes}, nil
}

// ---- files

func (sv *server) getFile(kind string) handler {
	return func(r *http.Request, _ []byte) (any, error) {
		f := sv.s.Files[kind+":"+r.PathValue("id")]
		if f == nil {
			return nil, fail(404, "no such file")
		}
		return map[string]string{"text": f.Text, "version": f.Version()}, nil
	}
}

func (sv *server) putFile(kind string) handler {
	return func(r *http.Request, body []byte) (any, error) {
		s := sv.s
		id := r.PathValue("id")
		f := s.Files[kind+":"+id]
		if f == nil {
			return nil, fail(404, "no such file")
		}
		var in struct{ Text, Version string }
		if err := decode(body, &in); err != nil {
			return nil, err
		}
		if in.Version != f.Version() {
			return nil, httpErr{409, map[string]string{"error": "file changed on disk", "text": f.Text, "version": f.Version()}}
		}
		f.Text, f.MTime = in.Text, s.now().Add(time.Duration(len(s.Events))) // distinct mtime per save
		heading := ""
		if first := strings.SplitN(in.Text, "\n", 2)[0]; strings.HasPrefix(first, "# ") {
			heading = strings.TrimSpace(first[2:])
		}
		project := ""
		if kind == "task" {
			t := s.Tasks[id]
			project = t.Project
			if heading != "" && heading != t.Title {
				s.event(t.ID, "renamed", t.Title)
				t.Title = heading
			}
		} else {
			n := s.Notes[id]
			project = n.Project
			n.Updated = s.now()
			if heading != "" {
				n.Title = heading
			}
		}
		return changed(map[string]string{"version": f.Version()}, "file", id, project, ""), nil
	}
}

// ---- sessions and time

func (sv *server) rangeOf(r *http.Request) (time.Time, time.Time) {
	q := r.URL.Query()
	from, to := q.Get("from"), q.Get("to")
	if from == "" {
		from = sv.s.today()
	}
	if to == "" {
		to = from
	}
	a, _ := dayBounds(from)
	_, b := dayBounds(to)
	return a, b
}

func (sv *server) sessions(r *http.Request, _ []byte) (any, error) {
	s := sv.s
	a, b := sv.rangeOf(r)
	out := []map[string]any{}
	for _, se := range s.Sessions {
		t := s.Tasks[se.Task]
		if t == nil || overlap(se, a, b, s.now()) == 0 {
			continue
		}
		var end any
		if se.End != nil {
			end = se.End.Format(time.RFC3339)
		}
		out = append(out, map[string]any{"task": t.ID, "title": t.Title, "project": t.Project, "hue": s.hue(t.Project),
			"start": se.Start.Format(time.RFC3339), "end": end})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["start"].(string) < out[j]["start"].(string) })
	return out, nil
}

func (sv *server) timeReport(r *http.Request, _ []byte) (any, error) {
	s := sv.s
	a, b := sv.rangeOf(r)
	now := s.now()
	days := []map[string]any{}
	byDayProject := map[string]map[string]int{}
	taskTotal := map[string]int{}
	total, activeDays := 0, 0
	for _, se := range s.Sessions {
		t := s.Tasks[se.Task]
		if t == nil {
			continue
		}
		for d := a; d.Before(b); d = d.AddDate(0, 0, 1) {
			sec := int(overlap(se, d, d.AddDate(0, 0, 1), now).Seconds())
			if sec == 0 {
				continue
			}
			k := d.Format(dateFmt)
			if byDayProject[k] == nil {
				byDayProject[k] = map[string]int{}
			}
			byDayProject[k][t.Project] += sec
			taskTotal[t.ID] += sec
			total += sec
		}
	}
	doneCount, estimated := 0, 0
	for d := a; d.Before(b); d = d.AddDate(0, 0, 1) {
		k := d.Format(dateFmt)
		est := 0
		for _, t := range s.Tasks {
			if t.Planned == k && len(s.children(t.Project, t.ID)) == 0 {
				est += t.Estimate * 60
			}
			if s.completedOn(t) == k {
				doneCount++
			}
		}
		estimated += est
		if len(byDayProject[k]) > 0 {
			activeDays++
		}
		bp := byDayProject[k]
		if bp == nil {
			bp = map[string]int{}
		}
		days = append(days, map[string]any{"date": k, "by_project": bp, "estimate": est})
	}
	// Per project: top-level task groups with descendant sums.
	projects := []map[string]any{}
	for _, p := range s.Projects {
		groups := []map[string]any{}
		sum := 0
		for _, top := range s.children(p.ID, "") {
			g := 0
			for _, d := range s.descendants(top.ID) {
				g += taskTotal[d]
			}
			if g > 0 {
				groups = append(groups, map[string]any{"task": top.ID, "title": top.Title, "logged": g})
				sum += g
			}
		}
		if sum > 0 {
			sort.Slice(groups, func(i, j int) bool { return groups[i]["logged"].(int) > groups[j]["logged"].(int) })
			projects = append(projects, map[string]any{"project": p.ID, "name": p.Name, "hue": p.Position % 8, "logged": sum, "groups": groups})
		}
	}
	avg := 0
	if activeDays > 0 {
		avg = total / activeDays
	}
	return map[string]any{"total": total, "daily_avg": avg, "done": doneCount, "estimated": estimated, "days": days, "projects": projects}, nil
}

// ---- notes

func (sv *server) notes(r *http.Request, _ []byte) (any, error) {
	p := r.URL.Query().Get("project")
	out := []*Note{}
	for _, n := range sv.s.Notes {
		if p == "" || n.Project == p {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated.After(out[j].Updated) })
	return out, nil
}

func (sv *server) createNote(_ *http.Request, body []byte) (any, error) {
	s := sv.s
	var in struct{ Project, Title string }
	decode(body, &in)
	if s.project(in.Project) == nil {
		return nil, fail(404, "no such project")
	}
	n := &Note{ID: s.newID("n"), Project: in.Project, Title: in.Title, Created: s.now(), Updated: s.now()}
	s.Notes[n.ID] = n
	s.Files["note:"+n.ID] = &File{Text: "# " + in.Title + "\n", MTime: s.now()}
	return changed(n, "note", n.ID, n.Project, ""), nil
}

func (sv *server) deleteNote(r *http.Request, _ []byte) (any, error) {
	n := sv.s.Notes[r.PathValue("id")]
	if n == nil {
		return nil, fail(404, "no such note")
	}
	delete(sv.s.Notes, n.ID)
	delete(sv.s.Files, "note:"+n.ID)
	return changed(nil, "note", n.ID, n.Project, ""), nil
}

// ---- ui state

func (sv *server) getUI(r *http.Request, _ []byte) (any, error) {
	v, ok := sv.s.UI[r.PathValue("key")]
	if !ok {
		return map[string]any{"value": nil}, nil
	}
	return map[string]any{"value": v}, nil
}

func (sv *server) putUI(r *http.Request, body []byte) (any, error) {
	var in struct{ Value string }
	decode(body, &in)
	sv.s.UI[r.PathValue("key")] = in.Value
	return changed(nil, "ui", "", "", ""), nil
}
