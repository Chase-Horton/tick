package az_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/Chase-Horton/tick/internal/az"
	"github.com/Chase-Horton/tick/internal/store"
)

var cfg = store.Az{BlockedState: "Blocked"}

// Links in these tests were last synced at base; tasks started after it.
var (
	base    = time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	started = base.Add(time.Hour)
	synced  = base.Add(2 * time.Hour)
)

// The states responses of the stock process templates, in the order Azure lists them.
var (
	agileStory = []az.State{{Name: "New", Category: "Proposed"}, {Name: "Active", Category: "InProgress"}, {Name: "Resolved", Category: "Resolved"}, {Name: "Closed", Category: "Completed"}, {Name: "Removed", Category: "Removed"}}
	agileTask  = []az.State{{Name: "New", Category: "Proposed"}, {Name: "Active", Category: "InProgress"}, {Name: "Closed", Category: "Completed"}, {Name: "Removed", Category: "Removed"}}
	scrumPBI   = []az.State{{Name: "New", Category: "Proposed"}, {Name: "Approved", Category: "Proposed"}, {Name: "Committed", Category: "InProgress"}, {Name: "Done", Category: "Completed"}, {Name: "Removed", Category: "Removed"}}
	scrumTask  = []az.State{{Name: "To Do", Category: "Proposed"}, {Name: "In Progress", Category: "InProgress"}, {Name: "Done", Category: "Completed"}, {Name: "Removed", Category: "Removed"}}
	basicIssue = []az.State{{Name: "To Do", Category: "Proposed"}, {Name: "Doing", Category: "InProgress"}, {Name: "Done", Category: "Completed"}}
	// A custom type whose Blocked state comes before Active in the list.
	customBug = []az.State{{Name: "New", Category: "Proposed"}, {Name: "Blocked", Category: "InProgress"}, {Name: "Active", Category: "InProgress"}, {Name: "Resolved", Category: "Resolved"}, {Name: "Closed", Category: "Completed"}, {Name: "Removed", Category: "Removed"}}
)

func TestMapStates(t *testing.T) {
	for _, tc := range []struct {
		name     string
		list     []az.State
		cfg      store.Az
		want     [5]string // open, started, blocked, done, cancelled
		fallback bool
	}{
		{"agile user story", agileStory, cfg, [5]string{"New", "Active", "Active", "Closed", "Removed"}, true},
		{"agile task", agileTask, cfg, [5]string{"New", "Active", "Active", "Closed", "Removed"}, true},
		{"scrum backlog item", scrumPBI, cfg, [5]string{"New", "Committed", "Committed", "Done", "Removed"}, true},
		{"scrum task", scrumTask, cfg, [5]string{"To Do", "In Progress", "In Progress", "Done", "Removed"}, true},
		{"basic issue has no Removed", basicIssue, cfg, [5]string{"To Do", "Doing", "Doing", "Done", "Done"}, true},
		{"custom Blocked state", customBug, cfg, [5]string{"New", "Active", "Blocked", "Closed", "Removed"}, false},
		{"config names the blocked state", scrumTask, store.Az{BlockedState: "On Hold"}, [5]string{"To Do", "In Progress", "In Progress", "Done", "Removed"}, true},
		{"config overrides per type", agileStory, store.Az{BlockedState: "Blocked", States: map[string]map[string]string{"T": {"done": "Resolved", "blocked": "Active"}}},
			[5]string{"New", "Active", "Active", "Resolved", "Removed"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := az.MapStates("T", tc.list, tc.cfg)
			if got := [5]string(s.Target[:]); got != tc.want {
				t.Errorf("targets = %q, want %q", got, tc.want)
			}
			if s.BlockedFallback != tc.fallback {
				t.Errorf("blocked fallback = %v, want %v", s.BlockedFallback, tc.fallback)
			}
		})
	}
	custom := az.MapStates("Bug", customBug, cfg)
	for name, want := range map[string]az.Level{"New": az.Open, "Blocked": az.Blocked, "Active": az.Started, "Resolved": az.Done, "Closed": az.Done, "Removed": az.Cancelled} {
		if got, ok := custom.Level(name); !ok || got != want {
			t.Errorf("Level(%q) = %v %v, want %v", name, got, ok, want)
		}
	}
	if _, ok := custom.Level("Nope"); ok {
		t.Error("Level of an unknown state reports ok")
	}
	if !custom.Closed("Removed") || !custom.Closed("Closed") || custom.Closed("Resolved") {
		t.Error("Closed is wrong for Removed, Closed or Resolved")
	}
}

// world is a small two-sided fixture: links with their bases, the tk tasks
// and the Azure cards, of the Agile User Story, Task and a Bug with a
// Blocked state.
type world struct {
	links  []store.AzLink
	local  map[store.ID]az.Local
	remote az.Remote
	states map[string]az.States
}

func newWorld() *world {
	return &world{local: map[store.ID]az.Local{}, remote: az.Remote{Cards: map[int]az.Card{}},
		states: map[string]az.States{
			"User Story": az.MapStates("User Story", agileStory, cfg),
			"Task":       az.MapStates("Task", agileTask, cfg),
			"Bug":        az.MapStates("Bug", customBug, cfg),
		}}
}

// link adds a linked pair whose base matches both sides as given.
func (w *world) link(task store.ID, c az.Card, loc az.Local) {
	c.Rev = max(c.Rev, 1)
	w.links = append(w.links, store.AzLink{Task: task, Card: c.ID, BaseRev: c.Rev, BaseState: c.State, BaseTitle: c.Title,
		SyncedAt: base, BaseDesc: az.Hash(c.Description), BaseBody: az.Hash(loc.Body)})
	w.local[task] = loc
	w.remote.Cards[c.ID] = c
	w.remote.Mine = append(w.remote.Mine, c.ID)
}

// card edits a card as someone in Azure would.
func (w *world) card(id int, f func(*az.Card)) {
	c := w.remote.Cards[id]
	f(&c)
	c.Rev++
	w.remote.Cards[id] = c
}

// task edits a task as tk would.
func (w *world) task(id store.ID, f func(*az.Local)) {
	l := w.local[id]
	f(&l)
	w.local[id] = l
}

func (w *world) plan(res az.Resolution) []az.Change {
	return az.Plan(w.links, w.local, w.remote, w.states, res)
}

// stored is HTML as Azure keeps a description it is sent: wrapped in a div,
// so the HTML it returns differs from the HTML it got.
func stored(h string) string {
	if h == "" {
		return ""
	}
	return "<div>" + h + "</div>"
}

var statusOf = map[az.Level]store.Status{az.Open: store.StatusOpen, az.Started: store.StatusOpen, az.Blocked: store.StatusBlocked, az.Done: store.StatusDone, az.Cancelled: store.StatusCancelled}

// sync applies a plan the way tk az sync does: Azure takes pushed fields in
// one write with a new revision, tk takes pulled ones, and a link that is
// neither deleted nor reassigned takes its base from Next when sync wrote
// something or the base moved.
func (w *world) sync(cs []az.Change) {
	byCard := map[int][]az.Change{}
	for _, c := range cs {
		byCard[c.Card] = append(byCard[c.Card], c)
	}
	for i, l := range w.links {
		g := byCard[l.Card]
		if len(g) > 0 && (g[0].Kind == az.Deleted || g[0].Kind == az.Reassigned) {
			continue
		}
		card, loc := w.remote.Cards[l.Card], w.local[l.Task]
		read := card
		pushed, writes := false, false
		for _, c := range g {
			writes = writes || c.Writes()
			switch {
			case c.Kind == az.Push && c.Field == az.FieldTitle:
				card.Title, pushed = loc.Title, true
			case c.Kind == az.Push && c.Field == az.FieldState:
				card.State, pushed = c.To, true
			case c.Kind == az.Push && c.Field == az.FieldDesc:
				card.Description, pushed = stored(az.HTML(loc.Body)), true
			case c.Kind == az.Pull && c.Field == az.FieldTitle:
				loc.Title = c.To
			case c.Kind == az.Pull && c.Field == az.FieldState:
				loc.Status = statusOf[c.Theirs]
			case c.Kind == az.Pull && c.Field == az.FieldDesc:
				loc.Body = "\n" + az.Markdown(read.Description) + "\n"
			}
		}
		if pushed {
			card.Rev++
		}
		w.remote.Cards[l.Card], w.local[l.Task] = card, loc
		if next, moved := az.Next(l, card, loc.Body, g, synced); moved || writes {
			w.links[i] = next
		}
	}
}

// fields lists a plan as "kind field" pairs per card, for compact asserts.
func fields(cs []az.Change) map[int][]string {
	name := map[az.Kind]string{az.Push: "push", az.Pull: "pull", az.Conflict: "conflict", az.Deleted: "deleted", az.Reassigned: "reassigned", az.Untracked: "untracked"}
	out := map[int][]string{}
	for _, c := range cs {
		s := name[c.Kind]
		if c.Kind <= az.Conflict {
			s += " " + c.Field.String()
		}
		out[c.Card] = append(out[c.Card], s)
	}
	return out
}

// settled checks the property tk az status relies on: after a sync, a plan
// with nothing changed on either side lists no change for any field.
func settled(t *testing.T, w *world) {
	t.Helper()
	if again := w.plan(az.Resolution{}); len(again) != 0 {
		t.Errorf("plan right after sync:\n%+v", again)
	}
}

const desc = "<div>Run <b>k6</b> &amp; report</div><ul><li>p95</li><li>errors</li></ul>"

func TestEachFieldEachDirection(t *testing.T) {
	w := newWorld()
	open := az.Local{Status: store.StatusOpen, LastStart: started, Body: "\nRun **k6** & report\n\n- p95\n- errors\n"}
	add := func(id int, task store.ID, title string) {
		loc := open
		loc.Title = title
		w.link(task, az.Card{ID: id, Type: "Task", Title: title, State: "Active", Description: desc}, loc)
	}
	add(1, "t1", "push title")
	w.task("t1", func(l *az.Local) { l.Title = "renamed in tk" })
	add(2, "t2", "pull title")
	w.card(2, func(c *az.Card) { c.Title = "renamed in Azure" })
	add(3, "t3", "push state")
	w.task("t3", func(l *az.Local) { l.Status = store.StatusDone })
	add(4, "t4", "pull state")
	w.card(4, func(c *az.Card) { c.State = "Closed" })
	add(5, "t5", "push desc")
	w.task("t5", func(l *az.Local) { l.Body = "\nRun **k6** & report\n\n- p95\n- p99\n- errors\n\nNotes from tk.\n" })
	add(6, "t6", "pull desc")
	w.card(6, func(c *az.Card) { c.Description = "<div>Run <b>k6</b> nightly</div>" })

	got := w.plan(az.Resolution{})
	want := []az.Change{
		{Kind: az.Push, Field: az.FieldTitle, Task: "t1", Card: 1, Title: "renamed in tk", From: "push title", To: "renamed in tk", Tk: az.Started},
		{Kind: az.Pull, Field: az.FieldTitle, Task: "t2", Card: 2, Title: "renamed in Azure", From: "pull title", To: "renamed in Azure", Tk: az.Started},
		{Kind: az.Push, Field: az.FieldState, Task: "t3", Card: 3, Title: "push state", From: "Active", To: "Closed", Tk: az.Done},
		{Kind: az.Pull, Field: az.FieldState, Task: "t4", Card: 4, Title: "pull state", From: "Active", To: "Closed", Tk: az.Started, Theirs: az.Done},
		{Kind: az.Push, Field: az.FieldDesc, Task: "t5", Card: 5, Title: "push desc", Tk: az.Started, Added: 3, Removed: 0},
		{Kind: az.Pull, Field: az.FieldDesc, Task: "t6", Card: 6, Title: "pull desc", Tk: az.Started, Added: 1, Removed: 4},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("plan:\n got  %+v\n want %+v", got, want)
	}
	w.sync(got)
	if c := w.remote.Cards[1]; c.Title != "renamed in tk" || c.Rev != 2 {
		t.Errorf("card 1 after the title push: %+v", c)
	}
	if l := w.local["t2"]; l.Title != "renamed in Azure" {
		t.Errorf("t2 after the title pull: %+v", l)
	}
	if c := w.remote.Cards[3]; c.State != "Closed" {
		t.Errorf("card 3 after the state push: %+v", c)
	}
	if l := w.local["t4"]; l.Status != store.StatusDone {
		t.Errorf("t4 after the state pull: %+v", l)
	}
	if c := w.remote.Cards[5]; c.Description != "<div><p>Run <strong>k6</strong> &amp; report</p>\n<ul>\n<li>p95</li>\n<li>p99</li>\n<li>errors</li>\n</ul>\n<p>Notes from tk.</p></div>" {
		t.Errorf("card 5 description after the push: %q", c.Description)
	}
	if l := w.local["t6"]; l.Body != "\nRun **k6** nightly\n" {
		t.Errorf("t6 body after the pull: %q", l.Body)
	}
	settled(t, w)
}

func TestSameValueOnBothSidesOnlyMovesTheBase(t *testing.T) {
	w := newWorld()
	w.link("t1", az.Card{ID: 1, Type: "Task", Title: "old", State: "Active", Description: desc}, az.Local{Title: "old", Status: store.StatusOpen, LastStart: started, Body: "\nRun **k6** & report\n\n- p95\n- errors\n"})
	w.task("t1", func(l *az.Local) {
		l.Title, l.Status, l.Body = "new", store.StatusDone, "\nRun **k6** nightly\n"
	})
	w.card(1, func(c *az.Card) {
		c.Title, c.State, c.Description = "new", "Closed", "<p>Run <b>k6</b> nightly</p>"
	})
	if got := w.plan(az.Resolution{}); len(got) != 0 {
		t.Fatalf("plan: %+v, want nothing to write", got)
	}
	next, moved := az.Next(w.links[0], w.remote.Cards[1], w.local["t1"].Body, nil, synced)
	if !moved || next.BaseTitle != "new" || next.BaseState != "Closed" || next.BaseDesc != az.Hash("<p>Run <b>k6</b> nightly</p>") || next.BaseBody != az.Hash("Run **k6** nightly") {
		t.Errorf("base after converging = %+v moved %v", next, moved)
	}
	w.links[0] = next
	// With the base moved, a later edit on one side is a plain push or pull.
	w.card(1, func(c *az.Card) { c.Title = "newer" })
	if got := fields(w.plan(az.Resolution{})); !reflect.DeepEqual(got, map[int][]string{1: {"pull title"}}) {
		t.Errorf("plan after a later Azure rename: %v", got)
	}
}

// conflictWorld has every field changed on both sides, to different values.
func conflictWorld() *world {
	w := newWorld()
	w.link("t1", az.Card{ID: 1, Type: "User Story", Title: "Deploy", State: "Active", Description: desc}, az.Local{Title: "Deploy", Status: store.StatusOpen, LastStart: started, Body: "\nRun **k6** & report\n\n- p95\n- errors\n"})
	w.task("t1", func(l *az.Local) {
		l.Title, l.Status, l.Body = "Deploy to prod", store.StatusDone, "\nShipped.\n"
	})
	w.card(1, func(c *az.Card) {
		c.Title, c.State, c.Description = "Deploy v2", "New", "<p>Waiting on QA.</p>"
	})
	return w
}

func TestConflictPerField(t *testing.T) {
	w := newWorld()
	// Title changed on both sides; state changed in tk only; the description in Azure only.
	w.link("t1", az.Card{ID: 1, Type: "Task", Title: "Deploy", State: "Active", Description: desc}, az.Local{Title: "Deploy", Status: store.StatusOpen, LastStart: started, Body: "\nRun **k6** & report\n\n- p95\n- errors\n"})
	w.task("t1", func(l *az.Local) { l.Title, l.Status = "Deploy to prod", store.StatusDone })
	w.card(1, func(c *az.Card) { c.Title, c.Description = "Deploy v2", "<p>Waiting on QA.</p>" })
	got := w.plan(az.Resolution{})
	if f := fields(got); !reflect.DeepEqual(f, map[int][]string{1: {"conflict title", "push state", "pull desc"}}) {
		t.Fatalf("plan: %v", f)
	}
	if c := got[0]; c.From != "Deploy v2" || c.To != "Deploy to prod" {
		t.Errorf("title conflict: %+v", c)
	}
	w.sync(got)
	if c, l := w.remote.Cards[1], w.local["t1"]; c.Title != "Deploy v2" || l.Title != "Deploy to prod" || c.State != "Closed" || l.Body != "\nWaiting on QA.\n" {
		t.Errorf("after sync: card %+v, task %+v", c, l)
	}
	if b := w.links[0]; b.BaseTitle != "Deploy" || b.BaseState != "Closed" {
		t.Errorf("the conflicted title's base moved, or the state's did not: %+v", b)
	}
	if f := fields(w.plan(az.Resolution{})); !reflect.DeepEqual(f, map[int][]string{1: {"conflict title"}}) {
		t.Errorf("plan after sync: %v, want the title conflict alone", f)
	}
}

func TestConflictEveryFieldStaysUnwritten(t *testing.T) {
	w := conflictWorld()
	got := w.plan(az.Resolution{})
	if f := fields(got); !reflect.DeepEqual(f, map[int][]string{1: {"conflict title", "conflict state", "conflict desc"}}) {
		t.Fatalf("plan: %v", f)
	}
	if c := got[1]; c.From != "New" || c.To != "Closed" || c.Tk != az.Done {
		t.Errorf("state conflict: %+v", c)
	}
	before := w.links[0]
	w.sync(got)
	if w.links[0] != before {
		t.Errorf("an unsettled sync moved the base: %+v", w.links[0])
	}
}

func TestOursAndTheirsSettleEveryField(t *testing.T) {
	w := conflictWorld()
	ours := w.plan(az.All(az.Ours))
	if f := fields(ours); !reflect.DeepEqual(f, map[int][]string{1: {"push title", "push state", "push desc"}}) {
		t.Fatalf("--ours: %v", f)
	}
	w.sync(ours)
	if c := w.remote.Cards[1]; c.Title != "Deploy to prod" || c.State != "Closed" || c.Description != "<div><p>Shipped.</p></div>" {
		t.Errorf("card after --ours: %+v", c)
	}
	settled(t, w)

	w = conflictWorld()
	theirs := w.plan(az.All(az.Theirs))
	if f := fields(theirs); !reflect.DeepEqual(f, map[int][]string{1: {"pull title", "pull state", "pull desc"}}) {
		t.Fatalf("--theirs: %v", f)
	}
	w.sync(theirs)
	if l := w.local["t1"]; l.Title != "Deploy v2" || l.Status != store.StatusOpen || l.Body != "\nWaiting on QA.\n" {
		t.Errorf("task after --theirs: %+v", l)
	}
	settled(t, w)
}

func TestOursTitleTheirsDesc(t *testing.T) {
	w := conflictWorld()
	var res az.Resolution
	res[az.FieldTitle], res[az.FieldDesc] = az.Ours, az.Theirs
	got := w.plan(res)
	if f := fields(got); !reflect.DeepEqual(f, map[int][]string{1: {"push title", "conflict state", "pull desc"}}) {
		t.Fatalf("--ours=title --theirs=desc: %v", f)
	}
	w.sync(got)
	if c, l := w.remote.Cards[1], w.local["t1"]; c.Title != "Deploy to prod" || l.Body != "\nWaiting on QA.\n" || c.State != "New" || l.Status != store.StatusDone {
		t.Errorf("after sync: card %+v, task %+v", c, l)
	}
	if f := fields(w.plan(az.Resolution{})); !reflect.DeepEqual(f, map[int][]string{1: {"conflict state"}}) {
		t.Errorf("plan after sync: %v, want the state conflict alone", f)
	}
}

func TestPullStateMapping(t *testing.T) {
	for _, tc := range []struct {
		name   string
		typ    string
		from   string
		tk     store.Status
		to     string
		theirs az.Level
		open   int // open subtasks
		note   string
	}{
		{"Proposed reopens a done task", "Task", "Closed", store.StatusDone, "New", az.Open, 0, ""},
		{"Proposed unblocks a blocked task", "Bug", "Blocked", store.StatusBlocked, "New", az.Open, 0, ""},
		{"In Progress reopens a cancelled task", "Task", "Removed", store.StatusCancelled, "Active", az.Started, 0, ""},
		{"In Progress unblocks", "Bug", "Blocked", store.StatusBlocked, "Active", az.Started, 0, ""},
		{"the blocked state blocks", "Bug", "Active", store.StatusOpen, "Blocked", az.Blocked, 0, ""},
		{"Resolved is done", "Bug", "Active", store.StatusOpen, "Resolved", az.Done, 0, ""},
		{"Completed is done, subtasks reported", "Task", "Active", store.StatusOpen, "Closed", az.Done, 2, "2 subtasks still open"},
		{"Completed with one open subtask", "Task", "Active", store.StatusOpen, "Closed", az.Done, 1, "1 subtask still open"},
		{"Removed is cancelled", "Task", "Active", store.StatusOpen, "Removed", az.Cancelled, 1, "1 subtask still open"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld()
			loc := az.Local{Title: "a", Status: tc.tk, LastStart: started, OpenSubtasks: tc.open}
			// The base already has the task's status, so only Azure moved.
			w.link("t1", az.Card{ID: 1, Type: tc.typ, Title: "a", State: tc.from}, loc)
			w.card(1, func(c *az.Card) { c.State = tc.to })
			got := w.plan(az.Resolution{})
			want := []az.Change{{Kind: az.Pull, Field: az.FieldState, Task: "t1", Card: 1, Title: "a", From: tc.from, To: tc.to, Tk: loc.Level(), Theirs: tc.theirs, Note: tc.note}}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("plan:\n got  %+v\n want %+v", got, want)
			}
			w.sync(got)
			settled(t, w)
		})
	}
}

func TestReportOnly(t *testing.T) {
	w := newWorld()
	w.link("t1", az.Card{ID: 1, Type: "Task", Title: "gone", State: "New"}, az.Local{Title: "gone", Status: store.StatusOpen})
	delete(w.remote.Cards, 1)
	w.link("t2", az.Card{ID: 2, Type: "Task", Title: "handover", State: "Active"}, az.Local{Title: "handover", Status: store.StatusDone, LastStart: started})
	w.remote.Cards[3] = az.Card{ID: 3, Type: "User Story", Title: "Rate limit docs", State: "New"}
	// Card 2 is assigned to someone else, so my query no longer has it.
	w.remote.Mine = []int{3}
	got := w.plan(az.Resolution{})
	want := []az.Change{
		{Kind: az.Deleted, Task: "t1", Card: 1, Title: "gone", From: "New", Tk: az.Open},
		{Kind: az.Reassigned, Task: "t2", Card: 2, Title: "handover", Tk: az.Done},
		{Kind: az.Untracked, Card: 3, Title: "Rate limit docs", To: "New", Note: "User Story"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("plan:\n got  %+v\n want %+v", got, want)
	}
	before := append([]store.AzLink{}, w.links...)
	w.sync(got)
	if !reflect.DeepEqual(w.links, before) {
		t.Errorf("sync moved the base of a card it reports only")
	}
}

func TestPlanQuietCases(t *testing.T) {
	w := newWorld()
	// Never started in tk, in progress in Azure since the link: no push back to New.
	w.link("t1", az.Card{ID: 1, Type: "User Story", Title: "a", State: "Active"}, az.Local{Title: "a", Status: store.StatusOpen})
	// Blocked in tk, and the type's fallback state is already the base.
	w.link("t2", az.Card{ID: 2, Type: "Task", Title: "b", State: "Active"}, az.Local{Title: "b", Status: store.StatusBlocked, LastStart: started})
	// Started before the link's base on a card that is New: the base already had it.
	w.link("t3", az.Card{ID: 3, Type: "Task", Title: "c", State: "New"}, az.Local{Title: "c", Status: store.StatusOpen, LastStart: base.Add(-time.Hour)})
	// A save that only adds blank lines and trailing newlines.
	w.link("t4", az.Card{ID: 4, Type: "Task", Title: "d", State: "New", Description: desc}, az.Local{Title: "d", Status: store.StatusOpen, Body: "\nRun **k6** & report\n\n- p95\n- errors\n"})
	w.task("t4", func(l *az.Local) { l.Body = "\r\n\r\nRun **k6** & report\r\n\r\n\r\n\r\n- p95\r\n- errors\r\n\r\n\r\n" })
	// Linked with no shared text, and both sides already hold the same text.
	w.link("t5", az.Card{ID: 5, Type: "Task", Title: "e", State: "New", Description: desc}, az.Local{Title: "e", Status: store.StatusOpen, Body: "Run **k6** & report\n\n- p95\n- errors"})
	w.links[4].BaseDesc, w.links[4].BaseBody = "", ""
	if got := w.plan(az.Resolution{}); len(got) != 0 {
		t.Errorf("plan: %+v, want nothing", got)
	}
}

func TestUnknownTextBase(t *testing.T) {
	// A link from schema 4, or one made by tk az link, has no text base: both
	// sides count as having started empty.
	w := newWorld()
	w.link("t1", az.Card{ID: 1, Type: "Task", Title: "a", State: "New", Description: desc}, az.Local{Title: "a", Status: store.StatusOpen})
	w.link("t2", az.Card{ID: 2, Type: "Task", Title: "b", State: "New"}, az.Local{Title: "b", Status: store.StatusOpen, Body: "notes"})
	w.link("t3", az.Card{ID: 3, Type: "Task", Title: "c", State: "New", Description: desc}, az.Local{Title: "c", Status: store.StatusOpen, Body: "notes"})
	for i := range w.links {
		w.links[i].BaseDesc, w.links[i].BaseBody = "", ""
	}
	if got := fields(w.plan(az.Resolution{})); !reflect.DeepEqual(got, map[int][]string{1: {"pull desc"}, 2: {"push desc"}, 3: {"conflict desc"}}) {
		t.Errorf("plan: %v", got)
	}
}

func TestStartingPushesTheStartedState(t *testing.T) {
	w := newWorld()
	w.link("t1", az.Card{ID: 1, Type: "Task", Title: "a", State: "New"}, az.Local{Title: "a", Status: store.StatusOpen, LastStart: started})
	got := w.plan(az.Resolution{})
	want := []az.Change{{Kind: az.Push, Field: az.FieldState, Task: "t1", Card: 1, Title: "a", From: "New", To: "Active", Tk: az.Started}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("plan:\n got  %+v\n want %+v", got, want)
	}
	w.sync(got)
	settled(t, w)
}

func TestBlockedPushOnATypeWithoutBlocked(t *testing.T) {
	w := newWorld()
	w.link("t1", az.Card{ID: 1, Type: "User Story", Title: "a", State: "New"}, az.Local{Title: "a", Status: store.StatusBlocked, Reason: "waiting on infra"})
	got := w.plan(az.Resolution{})
	want := []az.Change{{Kind: az.Push, Field: az.FieldState, Task: "t1", Card: 1, Title: "a", From: "New", To: "Active", Tk: az.Blocked, Note: "no Blocked state"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("plan:\n got  %+v\n want %+v", got, want)
	}
}

func TestNormalizeAndHash(t *testing.T) {
	if got := az.Normalize("\r\n  \nfirst  \r\n\r\n\r\n \t\nsecond\n\n"); got != "first  \n\nsecond" {
		t.Errorf("Normalize = %q", got)
	}
	if az.Hash("\n \n") != "" || az.Hash("a") == "" || az.Hash("a\n\n\nb") != az.Hash("a\r\n\r\nb\n") {
		t.Error("Hash does not follow Normalize, or empty text is not \"\"")
	}
}

func TestConversionRoundTrip(t *testing.T) {
	md := az.Markdown(desc)
	if md != "Run **k6** & report\n\n- p95\n- errors" {
		t.Errorf("Markdown = %q", md)
	}
	if back := az.Markdown(az.HTML(md)); back != md {
		t.Errorf("markdown -> HTML -> markdown = %q, want %q", back, md)
	}
	if h := az.HTML(""); h != "" {
		t.Errorf("HTML of an empty body = %q", h)
	}
}
