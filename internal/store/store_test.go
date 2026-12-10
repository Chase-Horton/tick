package store_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Chase-Horton/tick/internal/store"
)

var est = time.FixedZone("EST", -5*3600)

func at(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, est)
	if err != nil {
		panic(err)
	}
	return t
}

func open(t *testing.T, dir string) *store.Store {
	t.Helper()
	s, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func add(t *testing.T, s *store.Store, project, title string, parent store.ID) store.ID {
	t.Helper()
	task, err := s.Add(store.NewTask{Project: project, Title: title, Parent: parent}, at("2026-12-01 08:00"))
	if err != nil {
		t.Fatal(err)
	}
	return task.ID
}

func load(t *testing.T, s *store.Store) *store.Snapshot {
	t.Helper()
	sn, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	return sn
}

// clockEvents returns the start and stop lines of tk.jsonl as "kind task at".
func clockEvents(t *testing.T, dir string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "tk.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		for _, kind := range []string{"start", "stop"} {
			if strings.Contains(line, `"kind":"`+kind+`"`) {
				task := between(line, `"task":"`, `"`)
				out = append(out, kind+" "+task+" "+between(line, `"at":"`, `"`))
			}
		}
	}
	return out
}

func between(s, from, to string) string {
	_, rest, _ := strings.Cut(s, from)
	v, _, _ := strings.Cut(rest, to)
	return v
}

func TestStartTwiceEqualsStartOnce(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	a := add(t, s, "work", "a", "")
	s.Start(a, at("2026-12-09 09:00"))
	once := clockEvents(t, dir)
	s.Start(a, at("2026-12-09 09:05"))
	if twice := clockEvents(t, dir); !reflect.DeepEqual(twice, once) {
		t.Errorf("second start changed events: %v", twice)
	}
	want := []string{"start " + string(a) + " 2026-12-09T09:00:00-05:00"}
	if !reflect.DeepEqual(once, want) {
		t.Errorf("events = %v", once)
	}
}

func TestStartWhileRunningClosesPrevious(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	x, y := add(t, s, "work", "x", ""), add(t, s, "work", "y", "")
	s.Start(x, at("2026-12-09 09:00"))
	s.Start(y, at("2026-12-09 10:00"))
	want := []string{
		"start " + string(x) + " 2026-12-09T09:00:00-05:00",
		"stop " + string(x) + " 2026-12-09T10:00:00-05:00",
		"start " + string(y) + " 2026-12-09T10:00:00-05:00",
	}
	if got := clockEvents(t, dir); !reflect.DeepEqual(got, want) {
		t.Errorf("events = %v", got)
	}
	c := load(t, s).Clock
	if c.Running == nil || c.Running.Task != y || len(c.Sessions) != 2 || !c.Sessions[0].End.Equal(at("2026-12-09 10:00")) {
		t.Errorf("clock = %+v", c)
	}
}

func TestStopAndResumeWriteOnlyTheDifference(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	if got, err := s.Stop(at("2026-12-09 08:00")); got != nil || err != nil {
		t.Fatalf("stop while idle = %v, %v", got, err)
	}
	if id, err := s.Resume(at("2026-12-09 08:00")); id != "" || err != nil {
		t.Fatalf("resume with no history = %q, %v", id, err)
	}
	a := add(t, s, "work", "a", "")
	s.Start(a, at("2026-12-09 09:00"))
	s.Stop(at("2026-12-09 09:30"))
	s.Stop(at("2026-12-09 09:40"))
	s.Resume(at("2026-12-09 10:00"))
	s.Resume(at("2026-12-09 10:10"))
	want := []string{
		"start " + string(a) + " 2026-12-09T09:00:00-05:00",
		"stop " + string(a) + " 2026-12-09T09:30:00-05:00",
		"start " + string(a) + " 2026-12-09T10:00:00-05:00",
	}
	if got := clockEvents(t, dir); !reflect.DeepEqual(got, want) {
		t.Errorf("events = %v", got)
	}
}

// restoreFrom builds a database from hand-written tk.jsonl lines.
func restoreFrom(t *testing.T, lines ...string) *store.Store {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tk.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := store.Restore(dir); err != nil {
		t.Fatal(err)
	}
	return open(t, dir)
}

func ev(seq int, task, at, kind string) string {
	return fmt.Sprintf(`{"table":"events","seq":%d,"task":"%s","at":"%s","kind":"%s","detail":""}`, seq, task, at, kind)
}

func TestStrayStarts(t *testing.T) {
	s := restoreFrom(t,
		ev(1, "aaaa", "2026-12-09T09:00:00-05:00", "start"),
		ev(2, "bbbb", "2026-12-09T09:30:00-05:00", "start"), // no stop for aaaa
		ev(3, "bbbb", "2026-12-09T09:40:00-05:00", "stop"),
		ev(4, "cccc", "2026-12-09T11:00:00-05:00", "start"), // still running
	)
	c := load(t, s).Clock
	if len(c.Sessions) != 3 || !c.Sessions[0].End.Equal(at("2026-12-09 09:30")) {
		t.Errorf("a start without a stop closes the running session: %+v", c.Sessions)
	}
	if c.Running == nil || c.Running.Task != "cccc" || c.Running.End != nil {
		t.Fatalf("running = %+v", c.Running)
	}
	rows := store.TimeReport(c.Sessions, nil, at("2026-12-09 00:00"), at("2026-12-10 00:00"), store.ByTask, at("2026-12-09 11:45"))
	want := []store.Row{{"cccc", 45 * time.Minute}, {"aaaa", 30 * time.Minute}, {"bbbb", 10 * time.Minute}}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %v", rows)
	}
}

func TestTimeAcrossMidnightAndMonth(t *testing.T) {
	s := open(t, t.TempDir())
	a := add(t, s, "work", "a", "")
	s.Start(a, at("2026-11-30 22:00"))
	s.Stop(at("2026-12-01 01:30"))
	sessions := load(t, s).Clock.Sessions
	now := at("2026-12-09 12:00")
	byDay := store.TimeReport(sessions, nil, at("2026-11-01 00:00"), at("2027-01-01 00:00"), store.ByDay, now)
	if want := []store.Row{{"2026-11-30", 2 * time.Hour}, {"2026-12-01", 90 * time.Minute}}; !reflect.DeepEqual(byDay, want) {
		t.Errorf("by day = %v", byDay)
	}
	byTask := store.TimeReport(sessions, nil, at("2026-11-30 00:00"), at("2026-12-02 00:00"), store.ByTask, now)
	if !reflect.DeepEqual(byTask, []store.Row{{string(a), 210 * time.Minute}}) {
		t.Errorf("a session across a month boundary counts in full: %v", byTask)
	}
	december := store.TimeReport(sessions, nil, at("2026-12-01 00:00"), at("2027-01-01 00:00"), store.ByTask, now)
	if !reflect.DeepEqual(december, []store.Row{{string(a), 90 * time.Minute}}) {
		t.Errorf("clipped to range: %v", december)
	}
}

func TestDeletedTaskTimeSurvives(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	keep, gone := add(t, s, "keep", "k", ""), add(t, s, "gone", "g", "")
	s.Start(keep, at("2026-12-09 09:00"))
	s.Start(gone, at("2026-12-09 10:00"))
	s.Stop(at("2026-12-09 10:20"))
	if r, err := s.RemoveProject("gone"); len(r.Tasks) != 1 || err != nil {
		t.Fatalf("remove = %d, %v", len(r.Tasks), err)
	}
	if _, err := os.Stat(filepath.Join(dir, "trash", string(gone)+".md")); err != nil {
		t.Errorf("task file not moved to trash: %v", err)
	}
	sn := load(t, s)
	rows := store.TimeReport(sn.Clock.Sessions, sn.Owners(), at("2026-12-09 00:00"), at("2026-12-10 00:00"), store.ByProject, at("2026-12-09 18:00"))
	if want := []store.Row{{"keep", time.Hour}, {"deleted", 20 * time.Minute}}; !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %v", rows)
	}
}

// The example tree: Design holds Wireframes; Backend is a sequence of API
// endpoints, Auth, Deploy.
func exampleTree(t *testing.T) (*store.Store, map[string]store.ID) {
	s := open(t, t.TempDir())
	ids := map[string]store.ID{}
	ids["Design"] = add(t, s, "acme", "Design", "")
	ids["Wireframes"] = add(t, s, "acme", "Wireframes", ids["Design"])
	ids["Backend"] = add(t, s, "acme", "Backend", "")
	for _, name := range []string{"API endpoints", "Auth", "Deploy"} {
		ids[name] = add(t, s, "acme", name, ids["Backend"])
	}
	if on, err := s.ToggleSequential(ids["Backend"]); !on || err != nil {
		t.Fatal(on, err)
	}
	return s, ids
}

func states(t *testing.T, s *store.Store) (map[string]store.State, *store.ProjectTree) {
	sn := load(t, s)
	pt := sn.Trees()[0]
	got := map[string]store.State{}
	store.Walk(pt.Roots, func(n *store.Node, _ int) bool {
		got[n.Title] = n.State
		return true
	})
	return got, pt
}

func TestBlockedAndWaiting(t *testing.T) {
	s, ids := exampleTree(t)
	got, pt := states(t, s)
	want := map[string]store.State{"Design": store.StateOpen, "Wireframes": store.StateOpen, "Backend": store.StateOpen,
		"API endpoints": store.StateOpen, "Auth": store.StateWaiting, "Deploy": store.StateWaiting}
	if !reflect.DeepEqual(got, want) || pt.Red {
		t.Errorf("fresh tree: %v red=%v", got, pt.Red)
	}

	if _, err := s.Block(ids["API endpoints"], "waiting on bob", at("2026-12-06 10:00")); err != nil {
		t.Fatal(err)
	}
	got, pt = states(t, s)
	want["API endpoints"], want["Backend"] = store.StateBlocked, store.StateRed
	if !reflect.DeepEqual(got, want) || pt.Red {
		t.Errorf("API blocked: %v red=%v", got, pt.Red)
	}

	if _, err := s.Block(ids["Wireframes"], "", at("2026-12-08 10:00")); err != nil {
		t.Fatal(err)
	}
	got, pt = states(t, s)
	want["Wireframes"], want["Design"] = store.StateBlocked, store.StateRed
	if !reflect.DeepEqual(got, want) || !pt.Red || !pt.Since.Equal(at("2026-12-08 10:00")) {
		t.Errorf("both blocked: %v red=%v since=%v", got, pt.Red, pt.Since)
	}

	if was, err := s.Unblock(ids["API endpoints"], at("2026-12-09 10:00")); !was || err != nil {
		t.Fatal(was, err)
	}
	got, pt = states(t, s)
	want["API endpoints"], want["Backend"] = store.StateOpen, store.StateOpen
	if !reflect.DeepEqual(got, want) || pt.Red {
		t.Errorf("API unblocked: %v red=%v", got, pt.Red)
	}

	if _, _, err := s.Complete(ids["API endpoints"], at("2026-12-09 11:00")); err != nil {
		t.Fatal(err)
	}
	got, _ = states(t, s)
	if got["Auth"] != store.StateOpen || got["Deploy"] != store.StateWaiting {
		t.Errorf("after the first step, Auth is current: %v", got)
	}
}

func TestBlockStopsRunningTimer(t *testing.T) {
	s, ids := exampleTree(t)
	s.Start(ids["API endpoints"], at("2026-12-09 09:00"))
	stopped, err := s.Block(ids["Backend"], "", at("2026-12-09 09:30"))
	if err != nil || stopped == nil || stopped.Task != ids["API endpoints"] {
		t.Fatalf("stopped = %+v, %v", stopped, err)
	}
	if load(t, s).Clock.Running != nil {
		t.Error("timer still running")
	}
}

func TestCompleteParentCompletesSubtree(t *testing.T) {
	s, ids := exampleTree(t)
	s.Start(ids["Auth"], at("2026-12-09 09:00"))
	stopped, _, err := s.Complete(ids["Backend"], at("2026-12-09 09:30"))
	if err != nil || stopped == nil {
		t.Fatalf("stopped = %+v, %v", stopped, err)
	}
	sn := load(t, s)
	for _, name := range []string{"Backend", "API endpoints", "Auth", "Deploy"} {
		if task, _ := sn.Find(ids[name]); task.Status != store.StatusDone {
			t.Errorf("%s is %s", name, task.Status)
		}
	}
	if task, _ := sn.Find(ids["Wireframes"]); task.Status != store.StatusOpen {
		t.Errorf("Wireframes is %s", task.Status)
	}
}

func TestRestoreRoundTrip(t *testing.T) {
	s, ids := exampleTree(t)
	dir := s.Dir
	s.Block(ids["Auth"], `quotes " and <html> & unicode ✔`, at("2026-12-09 09:00"))
	s.Start(ids["Wireframes"], at("2026-12-09 09:10"))
	s.Rename(ids["Deploy"], "Ship it", at("2026-12-09 09:20"))
	before, err := os.ReadFile(filepath.Join(dir, "tk.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if err := store.Restore(dir); err != nil {
		t.Fatal(err)
	}
	after, err := open(t, dir).Export()
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Errorf("restore changed the export:\n%s\nvs\n%s", before, after)
	}
}

func TestRestoreRejectsNonCanonicalCopy(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	add(t, s, "work", "keep me", "")
	s.Close()
	jsonl := filepath.Join(dir, "tk.jsonl")
	good, _ := os.ReadFile(jsonl)
	// Same data, keys out of order: the rebuilt export differs, so restore must refuse.
	os.WriteFile(jsonl, []byte(`{"name":"work","table":"projects","id":"zzzz","position":0}`+"\n"), 0o644)
	if err := store.Restore(dir); !errors.Is(err, store.ErrRestoreMismatch) {
		t.Fatalf("err = %v", err)
	}
	if got, _ := open(t, dir).Export(); string(got) != string(good) {
		t.Errorf("backup not put back: %s", got)
	}
}

func TestTaskFiles(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	task, err := s.Add(store.NewTask{Project: "work", Title: "Write spec", Description: "first line\nsecond"}, at("2026-12-09 09:00"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "tasks", string(task.ID)+".md")
	b, _ := os.ReadFile(path)
	if string(b) != "# Write spec\n\nfirst line\nsecond\n" {
		t.Errorf("file = %q", b)
	}
	os.WriteFile(path, []byte("intro\n# Write spec\r\nbody # kept\n# second heading\n"), 0o644)
	if err := s.Rename(task.ID, "Write the spec", at("2026-12-09 09:10")); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(path)
	if string(b) != "intro\n# Write the spec\r\nbody # kept\n# second heading\n" {
		t.Errorf("rename must touch only the first heading: %q", b)
	}
	if got, _ := s.Load(); got.Tasks[0].Title != "Write the spec" {
		t.Errorf("title = %q", got.Tasks[0].Title)
	}
	export, _ := s.Export()
	if !strings.Contains(string(export), `"kind":"renamed","detail":"Write spec"`) {
		t.Errorf("no renamed event with the old title:\n%s", export)
	}
}

func TestIDsAndPositions(t *testing.T) {
	s := open(t, t.TempDir())
	seen := map[store.ID]bool{}
	for i := range 30 {
		id := add(t, s, fmt.Sprintf("p%d", i%3), "t", "")
		if _, ok := store.ParseID(string(id)); !ok || seen[id] {
			t.Fatalf("bad or repeated id %q", id)
		}
		seen[id] = true
	}
	sn := load(t, s)
	for _, pt := range sn.Trees() {
		if seen[pt.ID] {
			t.Errorf("project id %s reused by a task", pt.ID)
		}
		for i, n := range pt.Roots {
			if n.Position != i {
				t.Errorf("%s: position %d at index %d", pt.Name, n.Position, i)
			}
		}
	}
	if names := []string{sn.Projects[0].Name, sn.Projects[1].Name, sn.Projects[2].Name}; !reflect.DeepEqual(names, []string{"p0", "p1", "p2"}) {
		t.Errorf("projects = %v", names)
	}
}

func TestProjects(t *testing.T) {
	s := open(t, t.TempDir())
	if _, err := s.AddProject("a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddProject("a"); !errors.Is(err, store.ErrExists) {
		t.Errorf("duplicate add: %v", err)
	}
	if err := s.RenameProject("nope", "b"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("rename missing: %v", err)
	}
	if err := s.RenameProject("a", "b"); err != nil {
		t.Fatal(err)
	}
	if _, ok := load(t, s).ProjectNamed("b"); !ok {
		t.Error("rename lost")
	}
	if _, err := s.RemoveProject("a"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("remove missing: %v", err)
	}
}

func TestParseDate(t *testing.T) {
	wed := store.Date{Year: 2026, Month: 12, Day: 9} // a Wednesday
	cases := map[string]string{
		"2026-12-12": "2026-12-12", "today": "2026-12-09", "tomorrow": "2026-12-10",
		"fri": "2026-12-11", "Friday": "2026-12-11", "wed": "2026-12-16", "tue": "2026-12-15",
		"+0d": "2026-12-09", "+3d": "2026-12-12", "+30d": "2027-01-08",
		"fr": "", "+3": "", "+-1d": "", "2026-13-01": "", "someday": "", "": "",
	}
	for in, want := range cases {
		d, ok := store.ParseDate(in, wed)
		if got := map[bool]string{true: d.String(), false: ""}[ok]; got != want {
			t.Errorf("ParseDate(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestConcurrentClock(t *testing.T) {
	dir := t.TempDir()
	first := open(t, dir)
	ids := []store.ID{add(t, first, "w", "a", ""), add(t, first, "w", "b", ""), add(t, first, "w", "c", "")}
	base := at("2026-12-09 09:00")
	var mu sync.Mutex
	tick := 0
	now := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		tick++
		return base.Add(time.Duration(tick) * time.Second)
	}
	var wg sync.WaitGroup
	for w := range 2 {
		s := open(t, dir) // its own handle, as a second process would have
		wg.Go(func() {
			r := rand.New(rand.NewPCG(uint64(w), 9))
			for range 100 {
				var err error
				switch r.IntN(3) {
				case 0:
					err = s.Start(ids[r.IntN(len(ids))], now())
				case 1:
					_, err = s.Stop(now())
				case 2:
					_, err = s.Resume(now())
				}
				if err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	sessions := load(t, first).Clock.Sessions
	for _, ss := range sessions {
		if ss.End != nil && ss.End.Before(ss.Start) {
			t.Fatalf("session ends before it starts: %+v", ss)
		}
	}
	for i := 1; i < len(sessions); i++ {
		prev := sessions[i-1]
		if prev.End == nil || prev.End.After(sessions[i].Start) {
			t.Fatalf("sessions overlap: %+v and %+v", prev, sessions[i])
		}
	}
	t.Logf("%d sessions, no overlap", len(sessions))
}

// Timer replays only the tail of the history; it must agree with the full
// replay on every history, including stray starts and stops.
func TestTimerMatchesFullReplay(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 7))
	for trial := range 40 {
		var lines []string
		for i := range 1 + r.IntN(12) {
			kind := []string{"start", "stop"}[r.IntN(2)]
			task := []string{"aaaa", "bbbb"}[r.IntN(2)]
			lines = append(lines, ev(i+1, task, at("2026-12-09 09:00").Add(time.Duration(i)*time.Minute).Format(time.RFC3339), kind))
		}
		s := restoreFrom(t, lines...)
		full := load(t, s).Clock
		tail, err := s.Timer()
		if err != nil {
			t.Fatal(err)
		}
		same := (full.Running == nil) == (tail.Running == nil) && full.Last == tail.Last && full.LastAt.Equal(tail.LastAt)
		if same && full.Running != nil {
			same = *full.Running == *tail.Running
		}
		if !same {
			t.Fatalf("trial %d: history\n%s\nfull %+v running %+v\ntail %+v running %+v", trial, strings.Join(lines, "\n"), full, full.Running, tail, tail.Running)
		}
	}
}
