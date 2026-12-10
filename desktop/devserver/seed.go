package main

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// seed builds a store relative to the store's clock, so "today" always has a plan.
func seed(skew time.Duration) *Store {
	s := &Store{Tasks: map[string]*TaskRow{}, Notes: map[string]*Note{}, Files: map[string]*File{},
		DayOrder: map[string][]string{}, UI: map[string]string{}, clockSkew: skew}
	now := s.now()
	day := func(off int) string { return now.AddDate(0, 0, off).Format(dateFmt) }
	at := func(off, h, m int) time.Time {
		d := mustDay(day(off))
		return d.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
	}
	s.Projects = []*Project{{"p1", "website-launch", 0}, {"p2", "acme-api", 1}, {"p3", "inbox", 2}, {"p4", "hiring", 3}}

	add := func(id, project, parent, title string, f func(t *TaskRow)) *TaskRow {
		t := &TaskRow{ID: id, Project: project, Parent: parent, Title: title, Status: "open", Created: at(-12, 9, 0)}
		t.Position = len(s.children(project, parent))
		if f != nil {
			f(t)
		}
		s.Tasks[id] = t
		s.Files["task:"+id] = &File{Text: "# " + title + "\n", MTime: t.Created}
		s.Events = append(s.Events, Event{Task: id, At: t.Created, Kind: "created"})
		return t
	}
	text := func(id, body string) { s.Files["task:"+id].Text += "\n" + body }

	backend := add("b100", "p1", "", "Backend", nil)
	add("b101", "p1", backend.ID, "Rate limiter", func(t *TaskRow) { t.Estimate = 60; t.Planned = day(0); t.Status = "done" })
	add("b102", "p1", backend.ID, "API endpoints", func(t *TaskRow) { t.Priority = "h"; t.Estimate = 90; t.Planned = day(0); t.Status = "blocked" })
	text("b102", "Endpoints for the launch. Waiting on the pricing call.\n\n- [ ] /v1/plans\n- [ ] /v1/checkout\n")
	auth := add("b103", "p1", backend.ID, "Auth", nil)
	add("b104", "p1", auth.ID, "Login", func(t *TaskRow) { t.Estimate = 45; t.Planned = day(1) })
	add("b105", "p1", auth.ID, "Token refresh", func(t *TaskRow) { t.Estimate = 30 })
	front := add("b110", "p1", "", "Frontend", func(t *TaskRow) { t.Sequential = true })
	add("b111", "p1", front.ID, "Wireframes", func(t *TaskRow) { t.Priority = "m"; t.Estimate = 60; t.Planned = day(0) })
	text("b111", "Sketch the three launch pages first.\n\n- [x] Home\n- [ ] Pricing\n- [ ] Signup\n")
	add("b112", "p1", front.ID, "Build pages", func(t *TaskRow) { t.Estimate = 120; t.Planned = day(0) })
	add("b120", "p1", "", "Write launch email", func(t *TaskRow) { t.Priority = "l"; t.Tags = []string{"comms"}; t.Due = day(-1); t.Planned = day(-1); t.Estimate = 30 })
	add("b121", "p1", "", "Review analytics plan", func(t *TaskRow) { t.Tags = []string{"data"}; t.Due = day(0); t.Planned = day(0); t.Estimate = 30 })

	add("a200", "p2", "", "Fix token refresh race", func(t *TaskRow) {
		t.Priority = "h"; t.Tags = []string{"backend"}; t.Due = day(1); t.Planned = day(0); t.Estimate = 45
	})
	text("a200", "Two refreshes in flight can both win. Reproduce with the parallel client test.\n")
	s.Tasks["a200"].Az = &AzJSON{4301, "https://dev.azure.com/acme/Shop/_workitems/edit/4301"}
	add("a201", "p2", "", "Load test checkout", func(t *TaskRow) { t.Status = "blocked"; t.Estimate = 90; t.Az = &AzJSON{4302, "https://dev.azure.com/acme/Shop/_workitems/edit/4302"} })
	add("a202", "p2", "", "Upgrade Go 1.25", func(t *TaskRow) { t.Priority = "m"; t.Due = day(4); t.Estimate = 60 })
	add("a203", "p2", "", "Rotate signing keys", func(t *TaskRow) { t.Planned = day(1); t.Estimate = 30; t.Tags = []string{"security"} })
	add("a204", "p2", "", "Document webhooks", func(t *TaskRow) { t.Planned = day(2); t.Estimate = 60 })
	add("a205", "p2", "", "Cache warmup", func(t *TaskRow) { t.Planned = day(-1); t.Estimate = 40; t.Status = "done" })

	add("c300", "p3", "", "Book dentist", func(t *TaskRow) { t.Planned = day(0); t.Estimate = 15 })
	add("c301", "p3", "", "Renew passport", func(t *TaskRow) { t.Due = day(20) })
	add("c302", "p3", "", "Expense report", func(t *TaskRow) { t.Priority = "m"; t.Due = day(-2); t.Estimate = 20 })
	add("d400", "p4", "", "Screen backend candidates", func(t *TaskRow) { t.Planned = day(1); t.Estimate = 60; t.Tags = []string{"people"} })
	add("d401", "p4", "", "Write interview loop doc", func(t *TaskRow) { t.Due = day(9) })

	s.Events = append(s.Events,
		Event{Task: "b102", At: at(-3, 14, 0), Kind: "block", Detail: "waiting on business sign-off"},
		Event{Task: "a201", At: at(-6, 11, 0), Kind: "block", Detail: "staging cluster down"},
		Event{Task: "b101", At: at(0, 10, 17), Kind: "done"},
		Event{Task: "a205", At: at(-1, 16, 0), Kind: "done"},
	)
	s.NextID = 500

	sess := func(id string, off, h, m, mins int) {
		a := at(off, h, m)
		b := a.Add(time.Duration(mins) * time.Minute)
		s.Sessions = append(s.Sessions, &Session{Task: id, Start: a, End: &b})
		s.Events = append(s.Events, Event{Task: id, At: a, Kind: "start"}, Event{Task: id, At: b, Kind: "stop"})
	}
	// A week of history for the Time view.
	for off, list := range map[int][][4]int{
		-6: {{0, 9, 30, 90}, {1, 13, 0, 120}},
		-5: {{2, 9, 0, 60}, {1, 10, 30, 150}, {3, 15, 0, 45}},
		-4: {{4, 9, 15, 75}, {0, 11, 0, 60}, {2, 14, 0, 120}},
		-3: {{5, 9, 0, 120}, {1, 13, 30, 90}},
		-2: {{3, 10, 0, 45}, {4, 11, 0, 90}, {0, 14, 30, 60}},
		-1: {{6, 9, 0, 40}, {7, 10, 0, 55}, {1, 13, 0, 80}, {8, 15, 0, 30}},
	} {
		ids := []string{"b104", "b102", "a205", "c302", "b101", "a202", "a201", "d401", "d400"}
		for _, x := range list {
			sess(ids[x[0]], off, x[1], x[2], x[3])
		}
	}
	// Today: Rate limiter done this morning, Wireframes running since 10:05 or 40 minutes ago.
	sess("b101", 0, 9, 12, 65)
	startW := at(0, 10, 25)
	if now.Sub(startW) < 10*time.Minute || now.Sub(startW) > 3*time.Hour {
		startW = now.Add(-42 * time.Minute)
	}
	s.Sessions = append(s.Sessions, &Session{Task: "b111", Start: startW})
	s.Events = append(s.Events, Event{Task: "b111", At: startW, Kind: "start"})

	s.DayOrder[day(0)] = []string{"b111", "a200", "b121", "b102", "b112", "c300"}
	s.UI["planned:"+day(-1)] = "1"
	s.UI["workload_threshold"] = "480"
	s.UI["planning_time"] = "08:30"
	s.UI["shutdown_time"] = "17:30"

	s.Notes["n001"] = &Note{ID: "n001", Project: "p1", Title: "Launch checklist", Created: at(-1, 9, 0), Updated: at(-1, 9, 0)}
	s.Files["note:n001"] = &File{Text: "# Launch checklist\n\nWaiting on ^b102 before we announce.\n\n- [ ] DNS cutover\n- [ ] Status page\n- [ ] Ping ^a200 owners\n", MTime: at(-1, 9, 0)}
	s.Notes["n002"] = &Note{ID: "n002", Project: "p1", Title: "Pricing call", Created: at(-6, 15, 0), Updated: at(-6, 15, 0)}
	s.Files["note:n002"] = &File{Text: "# Pricing call\n\nThree tiers. Annual discount 15%.\n", MTime: at(-6, 15, 0)}
	s.Notes["n003"] = &Note{ID: "n003", Project: "p2", Title: "Incident 4411 notes", Created: at(-11, 10, 0), Updated: at(-11, 10, 0)}
	s.Files["note:n003"] = &File{Text: "# Incident 4411 notes\n\nRefresh race seen twice in prod.\n", MTime: at(-11, 10, 0)}
	return s
}

var (
	reEstimate = regexp.MustCompile(`^~(?:(\d+)h)?(?:(\d+)m?)?$`)
	weekdays   = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}
)

// parseDate reads tk's relative dates: today, tomorrow, mon..sun, +3d, or YYYY-MM-DD.
func (s *Store) parseDate(v string) string {
	v = strings.ToLower(v)
	now := mustDay(s.today())
	switch v {
	case "today", "tod":
		return now.Format(dateFmt)
	case "tomorrow", "tom":
		return now.AddDate(0, 0, 1).Format(dateFmt)
	}
	for i, w := range weekdays {
		if strings.HasPrefix(v, w) {
			diff := (i - int(now.Weekday()) + 7) % 7
			if diff == 0 {
				diff = 7
			}
			return now.AddDate(0, 0, diff).Format(dateFmt)
		}
	}
	if strings.HasPrefix(v, "+") && strings.HasSuffix(v, "d") {
		if n, err := strconv.Atoi(v[1 : len(v)-1]); err == nil {
			return now.AddDate(0, 0, n).Format(dateFmt)
		}
	}
	if _, err := time.Parse(dateFmt, v); err == nil {
		return v
	}
	return ""
}

// parseDirectives applies `tk add` directives to a new task and returns the remaining title.
func (s *Store) parseDirectives(text string, t *TaskRow) string {
	words := strings.Fields(text)
	var title []string
	for i := 0; i < len(words); i++ {
		w := words[i]
		switch {
		case len(w) == 2 && w[0] == '!' && strings.Contains("hml", w[1:]):
			t.Priority = w[1:]
		case strings.HasPrefix(w, "due:"):
			t.Due = s.parseDate(w[4:])
		case strings.HasPrefix(w, "@") && len(w) > 1:
			t.Planned = s.parseDate(w[1:])
		case strings.HasPrefix(w, "#") && len(w) > 1:
			t.Tags = append(t.Tags, w[1:])
		case w == "-p" && i+1 < len(words):
			if p := s.projectByName(words[i+1]); p != nil {
				t.Project = p.ID
			}
			i++
		case reEstimate.MatchString(w) && len(w) > 1:
			m := reEstimate.FindStringSubmatch(w)
			h, _ := strconv.Atoi(m[1])
			mm, _ := strconv.Atoi(m[2])
			t.Estimate = h*60 + mm
		default:
			title = append(title, w)
		}
	}
	return strings.Join(title, " ")
}
