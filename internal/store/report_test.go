package store_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/Chase-Horton/tick/internal/store"
)

func TestUrgencyOrder(t *testing.T) {
	s := open(t, t.TempDir())
	now := at("2026-12-09 12:00")
	mk := func(title string, mod func(*store.NewTask)) store.ID {
		nt := store.NewTask{Project: "work", Title: title}
		if mod != nil {
			mod(&nt)
		}
		task, err := s.Add(nt, at("2026-12-01 08:00"))
		if err != nil {
			t.Fatal(err)
		}
		return task.ID
	}
	d := func(day int) *store.Date { x := store.Date{Year: 2026, Month: 12, Day: day}; return &x }
	mk("plain", nil)
	mk("low", func(n *store.NewTask) { n.Priority = store.Low })
	mk("high", func(n *store.NewTask) { n.Priority = store.High })
	mk("overdue", func(n *store.NewTask) { n.Due = d(8) })
	mk("due in a month", func(n *store.NewTask) { n.Due = d(31) })
	running := mk("running", nil)
	seq := mk("sequence", nil)
	first := mk("first step", func(n *store.NewTask) { n.Parent = seq })
	mk("second step", func(n *store.NewTask) { n.Parent = seq })
	s.ToggleSequential(seq)
	blocked := mk("blocked", func(n *store.NewTask) { n.Priority = store.High })
	s.Block(blocked, "", now)
	s.Start(running, now)
	_ = first

	sn := load(t, s)
	var got []string
	for _, r := range store.Next(sn.Trees(), running, store.Filter{}, now) {
		got = append(got, r.Node.Title)
	}
	// overdue 12; first step (blocks a later step) 8; high 6; running 4;
	// due in a month 2.4; low 1.8; plain 0. Each carries the same small age term.
	want := []string{"overdue", "first step", "high", "running", "due in a month", "low", "plain"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("next order = %v\nwant %v", got, want)
	}
	f, rest, err := store.ParseFilter([]string{"pri:h", "-A"}, store.DateOf(now))
	if err != nil || !reflect.DeepEqual(rest, []string{"-A"}) {
		t.Fatalf("ParseFilter = %+v %v %v", f, rest, err)
	}
	if r := store.Next(sn.Trees(), running, f, now); len(r) != 1 || r[0].Node.Title != "high" {
		t.Errorf("pri:h = %v", r)
	}
}

// tk blocked names the task holding up each red group and the red project.
func TestHolds(t *testing.T) {
	s, ids := exampleTree(t)
	s.Block(ids["API endpoints"], "waiting on bob", at("2026-12-06 10:00"))
	s.Block(ids["Wireframes"], "", at("2026-12-08 10:00"))
	s.Block(ids["Deploy"], "", at("2026-12-08 10:00")) // waiting: holds nothing up, not listed
	holds := store.Holds(load(t, s).Trees(), store.Filter{})
	got := map[string][]string{}
	for _, h := range holds {
		var up []string
		for _, g := range h.Groups {
			up = append(up, g.Title)
		}
		if h.HoldsUp {
			up = append(up, "project "+h.Project.Name)
		}
		got[h.Node.Title] = up
	}
	want := map[string][]string{
		"API endpoints": {"Backend", "project acme"},
		"Wireframes":    {"Design", "project acme"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("holds = %v\nwant %v", got, want)
	}
}

// tk time totals match the sessions to the minute, across midnight.
func TestTimeTotals(t *testing.T) {
	s := open(t, t.TempDir())
	a, b := add(t, s, "work", "a", ""), add(t, s, "home", "b", "")
	s.Start(a, at("2026-12-08 23:20"))
	s.Start(b, at("2026-12-09 00:47"))
	s.Stop(at("2026-12-09 02:00"))
	s.Start(a, at("2026-12-09 09:13"))
	now := at("2026-12-09 10:00")
	sn := load(t, s)
	from, to := at("2026-12-09 00:00"), at("2026-12-10 00:00")
	got := store.TimeReport(sn.Clock.Sessions, sn.Owners(), from, to, store.ByProject, now)
	want := []store.Row{{Key: "work", Dur: 47*time.Minute + 47*time.Minute}, {Key: "home", Dur: 73 * time.Minute}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("today by project = %v, want %v", got, want)
	}
	days := store.TimeReport(sn.Clock.Sessions, sn.Owners(), at("2026-12-08 00:00"), to, store.ByDay, now)
	if len(days) != 2 || days[0].Dur != 40*time.Minute || days[1].Dur != 167*time.Minute {
		t.Errorf("by day = %v", days)
	}
}
