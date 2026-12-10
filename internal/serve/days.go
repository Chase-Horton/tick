package serve

import (
	"net/http"
	"strconv"
	"time"

	"github.com/Chase-Horton/tick/internal/store"
)

// dates reads from and to (default today, to defaults to from), at most 93 days.
func (v *view) dates(r *http.Request) ([]store.Date, error) {
	q := r.URL.Query()
	parse := func(s string, def store.Date) (store.Date, error) {
		if s == "" {
			return def, nil
		}
		d, ok := store.ParseDate(s, v.d.Today)
		if !ok {
			return d, fail(http.StatusBadRequest, "bad date "+strconv.Quote(s))
		}
		return d, nil
	}
	from, err := parse(q.Get("from"), v.d.Today)
	if err != nil {
		return nil, err
	}
	to, err := parse(q.Get("to"), from)
	if err != nil {
		return nil, err
	}
	var out []store.Date
	for d := from; !to.Before(d) && len(out) < 93; d = d.AddDays(1) {
		out = append(out, d)
	}
	return out, nil
}

func pathDate(r *http.Request) (store.Date, error) {
	d, ok := store.ParseDate(r.PathValue("date"), store.Date{})
	if !ok || len(r.PathValue("date")) != 10 {
		return d, fail(http.StatusBadRequest, "bad date, want YYYY-MM-DD")
	}
	return d, nil
}

type crumb struct {
	Task   taskJSON `json:"task"`
	Logged int      `json:"logged"`
}

type dayJSON struct {
	Date        string         `json:"date"`
	Tasks       []taskJSON     `json:"tasks"`
	Done        []taskJSON     `json:"done"`
	Breadcrumbs []crumb        `json:"breadcrumbs"`
	Planned     bool           `json:"planned"`
	Shutdown    bool           `json:"shutdown"`
	Workload    map[string]int `json:"workload"`
}

// dayOf builds one day: open tasks planned on it in day order (today also
// gets earlier open planned tasks), tasks done that day, and for past days a
// breadcrumb for every other task with time logged that day.
func (s *Server) dayOf(v *view, date store.Date, order []store.ID) dayJSON {
	today := v.d.Today
	a, b := v.day(date)
	rank := map[store.ID]int{}
	for i, id := range order {
		rank[id] = i + 1
	}
	pos := map[store.ID]int{}
	var open, done []*store.Node
	for i, n := range v.all() {
		pos[n.ID] = i
		switch {
		case n.Status.Active() && n.Planned != nil && !date.Before(today) &&
			(*n.Planned == date || date == today && n.Planned.Before(today)):
			open = append(open, n)
		case n.Status == store.StatusDone && v.d.DoneAt[n.ID].After(a) && v.d.DoneAt[n.ID].Before(b):
			done = append(done, n)
		}
	}
	sortBy(open, func(x, y *store.Node) bool {
		rx, ry := rank[x.ID], rank[y.ID]
		if (rx == 0) != (ry == 0) {
			return rx != 0
		}
		if rx != ry {
			return rx < ry
		}
		if *x.Planned != *y.Planned {
			return x.Planned.Before(*y.Planned)
		}
		return pos[x.ID] < pos[y.ID]
	})
	listed := map[store.ID]bool{}
	withDay := func(ns []*store.Node) []taskJSON {
		out := []taskJSON{}
		for _, n := range ns {
			listed[n.ID] = true
			j := v.task(n)
			j.LoggedDay = ptr(int(v.logged(n, a, b).Seconds()))
			out = append(out, j)
		}
		return out
	}
	d := dayJSON{Date: date.String(), Tasks: withDay(open), Done: withDay(done), Breadcrumbs: []crumb{}}
	if date.Before(today) {
		for _, n := range v.all() {
			if listed[n.ID] || len(n.Children) > 0 {
				continue
			}
			if l := v.logged(n, a, b); l > 0 {
				d.Breadcrumbs = append(d.Breadcrumbs, crumb{v.task(n), int(l.Seconds())})
			}
		}
	}
	logged, est, remaining := 0, 0, 0
	for _, j := range append(append([]taskJSON{}, d.Tasks...), d.Done...) {
		logged += *j.LoggedDay
		if j.Estimate != nil {
			est += *j.Estimate * 60
		}
	}
	for _, j := range d.Tasks {
		if j.Estimate != nil {
			remaining += max(0, *j.Estimate*60-j.LoggedTotal)
		}
	}
	for _, c := range d.Breadcrumbs {
		logged += c.Logged
	}
	d.Workload = map[string]int{"logged": logged, "estimate": est, "remaining": remaining}
	_, d.Planned = s.st.UIGet("planned:" + d.Date)
	_, d.Shutdown = s.st.UIGet("shutdown:" + d.Date)
	return d
}

func (s *Server) getDays(r *http.Request, _ []byte) (reply, error) {
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	ds, err := v.dates(r)
	if err != nil {
		return reply{}, err
	}
	days := []dayJSON{}
	if len(ds) > 0 {
		orders, err := s.st.DayOrder(ds[0], ds[len(ds)-1])
		if err != nil {
			return reply{}, err
		}
		for _, d := range ds {
			days = append(days, s.dayOf(v, d, orders[d]))
		}
	}
	threshold := 360
	if t, ok := s.st.UIGet("workload_threshold"); ok {
		if n, err := strconv.Atoi(t); err == nil {
			threshold = n
		}
	}
	return reply{body: map[string]any{"today": v.d.Today.String(), "now": v.d.Now.Format(time.RFC3339), "threshold": threshold, "days": days}}, nil
}

func (s *Server) putOrder(r *http.Request, body []byte) (reply, error) {
	date, err := pathDate(r)
	if err != nil {
		return reply{}, err
	}
	var ids []store.ID
	if err := decode(body, &ids); err != nil {
		return reply{}, err
	}
	old, err := s.st.DayOrder(date, date)
	if err != nil {
		return reply{}, err
	}
	if err := s.st.SetDayOrder(date, ids); err != nil {
		return reply{}, err
	}
	return reply{change: &change{Kind: "order", Date: date.String()}, undo: func() error { return s.st.SetDayOrder(date, old[date]) }}, nil
}

// putDayState sets the planned and shutdown flags; shutting a day down stops the timer.
func (s *Server) putDayState(r *http.Request, body []byte) (reply, error) {
	date, err := pathDate(r)
	if err != nil {
		return reply{}, err
	}
	var in struct{ Planned, Shutdown *bool }
	if err := decode(body, &in); err != nil {
		return reply{}, err
	}
	var undos []undo
	set := func(k string, on *bool) error {
		if on == nil {
			return nil
		}
		key := k + ":" + date.String()
		undos = append(undos, s.restoreUI(key))
		if *on {
			return s.st.UISet(key, "1")
		}
		return s.st.UIDel(key)
	}
	if err := set("planned", in.Planned); err != nil {
		return reply{}, err
	}
	if err := set("shutdown", in.Shutdown); err != nil {
		return reply{}, err
	}
	if in.Shutdown != nil && *in.Shutdown {
		v, err := s.view()
		if err != nil {
			return reply{}, err
		}
		undos = append(undos, s.restoreTimer(v))
		if _, err := s.st.Stop(s.now()); err != nil {
			return reply{}, err
		}
	}
	return reply{change: &change{Kind: "day", Date: date.String()}, undo: func() error {
		for i := len(undos) - 1; i >= 0; i-- {
			if err := undos[i](); err != nil {
				return err
			}
		}
		return nil
	}}, nil
}

// review is the shutdown summary: tasks worked on, planned tasks not reached,
// the total, the planned estimate, and time per project.
func (s *Server) review(r *http.Request, _ []byte) (reply, error) {
	date, err := pathDate(r)
	if err != nil {
		return reply{}, err
	}
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	orders, err := s.st.DayOrder(date, date)
	if err != nil {
		return reply{}, err
	}
	a, b := v.day(date)
	worked := []crumb{}
	seen := map[store.ID]bool{}
	byProject := map[store.ID]int{}
	total := 0
	for _, n := range v.all() {
		var own time.Duration
		for _, se := range v.own[n.ID] {
			own += v.overlap(se, a, b)
		}
		if own == 0 {
			continue
		}
		seen[n.ID] = true
		total += int(own.Seconds())
		byProject[n.Project] += int(own.Seconds())
		worked = append(worked, crumb{v.task(n), int(own.Seconds())})
	}
	day := s.dayOf(v, date, orders[date])
	missed := []taskJSON{}
	est := 0
	for _, j := range append(append([]taskJSON{}, day.Tasks...), day.Done...) {
		if j.Estimate != nil {
			est += *j.Estimate * 60
		}
	}
	for _, j := range day.Tasks {
		if !seen[j.ID] && len(j.Children) == 0 {
			missed = append(missed, j)
		}
	}
	bp := []map[string]any{}
	for _, pt := range v.d.Trees {
		if l := byProject[pt.ID]; l > 0 {
			bp = append(bp, map[string]any{"project": pt.ID, "name": pt.Name, "hue": hue(pt.Project), "logged": l})
		}
	}
	return reply{body: map[string]any{"date": date.String(), "worked": worked, "missed": missed, "total": total, "estimate": est, "by_project": bp}}, nil
}

// span is [start of from, end of to) for the range in the query.
func (v *view) span(r *http.Request) (time.Time, time.Time, []store.Date, error) {
	ds, err := v.dates(r)
	if err != nil || len(ds) == 0 {
		return time.Time{}, time.Time{}, nil, err
	}
	a, _ := v.day(ds[0])
	_, b := v.day(ds[len(ds)-1])
	return a, b, ds, nil
}

func (s *Server) sessions(r *http.Request, _ []byte) (reply, error) {
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	a, b, _, err := v.span(r)
	if err != nil {
		return reply{}, err
	}
	out := []map[string]any{}
	for _, se := range v.sn.Clock.Sessions {
		i := v.d.Tasks[se.Task]
		if i == nil || v.overlap(se, a, b) == 0 {
			continue
		}
		var end any
		if se.End != nil {
			end = se.End.Format(time.RFC3339)
		}
		out = append(out, map[string]any{"task": se.Task, "title": i.Node.Title, "project": i.Node.Project, "hue": hue(i.Project.Project),
			"start": se.Start.Format(time.RFC3339), "end": end})
	}
	return reply{body: out}, nil
}

// timeReport: totals, a stack per day by project, and per project the
// top-level tasks with their descendants' time.
func (s *Server) timeReport(r *http.Request, _ []byte) (reply, error) {
	v, err := s.view()
	if err != nil {
		return reply{}, err
	}
	_, _, ds, err := v.span(r)
	if err != nil {
		return reply{}, err
	}
	taskTotal := map[store.ID]int{}
	total, active, doneCount, estimated := 0, 0, 0, 0
	days := []map[string]any{}
	for _, d := range ds {
		a, b := v.day(d)
		bp := map[store.ID]int{}
		for _, se := range v.sn.Clock.Sessions {
			i := v.d.Tasks[se.Task]
			if i == nil {
				continue
			}
			if sec := int(v.overlap(se, a, b).Seconds()); sec > 0 {
				bp[i.Node.Project] += sec
				taskTotal[se.Task] += sec
				total += sec
			}
		}
		est := 0
		for _, n := range v.all() {
			if n.Planned != nil && *n.Planned == d && len(n.Children) == 0 && n.Estimate != nil {
				est += *n.Estimate * 60
			}
			if t, ok := v.d.DoneAt[n.ID]; ok && n.Status == store.StatusDone && t.After(a) && t.Before(b) {
				doneCount++
			}
		}
		estimated += est
		if len(bp) > 0 {
			active++
		}
		days = append(days, map[string]any{"date": d.String(), "by_project": bp, "estimate": est})
	}
	projects := []map[string]any{}
	for _, pt := range v.d.Trees {
		groups := []map[string]any{}
		sum := 0
		for _, top := range pt.Roots {
			g := 0
			store.Walk([]*store.Node{top}, func(n *store.Node, _ int) bool {
				g += taskTotal[n.ID]
				return true
			})
			if g > 0 {
				groups = append(groups, map[string]any{"task": top.ID, "title": top.Title, "logged": g})
				sum += g
			}
		}
		if sum > 0 {
			sortBy(groups, func(x, y map[string]any) bool { return x["logged"].(int) > y["logged"].(int) })
			projects = append(projects, map[string]any{"project": pt.ID, "name": pt.Name, "hue": hue(pt.Project), "logged": sum, "groups": groups})
		}
	}
	avg := 0
	if active > 0 {
		avg = total / active
	}
	return reply{body: map[string]any{"total": total, "daily_avg": avg, "done": doneCount, "estimated": estimated, "days": days, "projects": projects}}, nil
}
