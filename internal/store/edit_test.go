package store_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Chase-Horton/tick/internal/store"
)

func titles(t *testing.T, s *store.Store, project string) []string {
	t.Helper()
	sn := load(t, s)
	var out []string
	for _, pt := range sn.Trees() {
		if pt.Name != project {
			continue
		}
		store.Walk(pt.Roots, func(n *store.Node, depth int) bool {
			out = append(out, string(rune('0'+depth))+n.Title)
			return true
		})
	}
	return out
}

func jsonl(t *testing.T, dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, "tk.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestDeleteAndReinsert(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	add(t, s, "acme", "a", "")
	b := add(t, s, "acme", "b", "")
	b1 := add(t, s, "acme", "b1", b)
	c := add(t, s, "acme", "c", "")
	os.WriteFile(s.TaskFile(b), []byte("# b\n\nbody\n"), 0o644)
	day := store.Date{Year: 2026, Month: 12, Day: 9}
	if err := s.SetDayOrder(day, []store.ID{c, b1}); err != nil {
		t.Fatal(err)
	}
	before := jsonl(t, dir)
	if !strings.Contains(before, `{"table":"day_order","date":"2026-12-09","task":"`+string(b1)+`","position":1}`) {
		t.Errorf("tk.jsonl lacks the day order:\n%s", before)
	}
	r, err := s.Delete(b, at("2026-12-09 09:00"))
	if err != nil || len(r.Tasks) != 2 {
		t.Fatalf("delete = %+v, %v", r, err)
	}
	if got := titles(t, s, "acme"); !reflect.DeepEqual(got, []string{"0a", "0c"}) {
		t.Errorf("after delete = %v", got)
	}
	if order, _ := s.DayOrder(day, day); !reflect.DeepEqual(order[day], []store.ID{c}) {
		t.Errorf("day order after delete = %v", order)
	}
	if err := s.Reinsert(r); err != nil {
		t.Fatal(err)
	}
	if after := jsonl(t, dir); after != before {
		t.Errorf("reinsert changed tk.jsonl:\n%s\nwant\n%s", after, before)
	}
	if body, _ := os.ReadFile(s.TaskFile(b)); string(body) != "# b\n\nbody\n" {
		t.Errorf("file not restored: %q", body)
	}
}

func TestMove(t *testing.T) {
	s := open(t, t.TempDir())
	a := add(t, s, "acme", "a", "")
	b := add(t, s, "acme", "b", "")
	c := add(t, s, "acme", "c", "")
	now := at("2026-12-09 09:00")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.Move(c, store.Place{Parent: a, Position: 0}, now)) // the parent names the project
	sn := load(t, s)
	pid := sn.Tasks[0].Project
	must(s.Move(b, store.Place{Project: pid, Parent: a, Position: 0}, now))
	if got := titles(t, s, "acme"); !reflect.DeepEqual(got, []string{"0a", "1b", "1c"}) {
		t.Errorf("indent = %v", got)
	}
	must(s.Move(c, store.Place{Project: pid, Position: 0}, now))
	if got := titles(t, s, "acme"); !reflect.DeepEqual(got, []string{"0c", "0a", "1b"}) {
		t.Errorf("outdent to the top = %v", got)
	}
	must(s.Move(c, store.Place{Project: pid, Position: 1}, now))
	if got := titles(t, s, "acme"); !reflect.DeepEqual(got, []string{"0a", "1b", "0c"}) {
		t.Errorf("reorder down = %v", got)
	}
	must(s.Move(c, store.Place{Project: pid, Position: 0}, now))
	if got := titles(t, s, "acme"); !reflect.DeepEqual(got, []string{"0c", "0a", "1b"}) {
		t.Errorf("reorder up = %v", got)
	}
	if err := s.Move(a, store.Place{Project: pid, Parent: b, Position: 0}, now); err == nil {
		t.Error("moved a task under its own child")
	}
	other, _ := s.AddProject("other")
	must(s.Move(a, store.Place{Project: other.ID, Position: 0}, now))
	if got := titles(t, s, "other"); !reflect.DeepEqual(got, []string{"0a", "1b"}) {
		t.Errorf("move project = %v", got)
	}
	if tk, _, _ := s.Task(b); tk.Project != other.ID {
		t.Error("child did not follow to the other project")
	}
}

func TestRemoveProjectAndReinsert(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	add(t, s, "keep", "k", "")
	x := add(t, s, "gone", "x", "")
	add(t, s, "gone", "y", x)
	id, _ := s.NewNoteID()
	os.WriteFile(s.NoteFile(id), []byte("# n\n\ntext\n"), 0o644)
	s.AddNote(id, "gone", "n", at("2026-12-09 09:00"))
	add(t, s, "last", "z", "")
	before := jsonl(t, dir)
	r, err := s.RemoveProject("gone")
	if err != nil || len(r.Tasks) != 2 || len(r.Notes) != 1 {
		t.Fatalf("remove = %+v, %v", r, err)
	}
	if err := s.Reinsert(r); err != nil {
		t.Fatal(err)
	}
	if after := jsonl(t, dir); after != before {
		t.Errorf("reinsert changed tk.jsonl:\n%s\nwant\n%s", after, before)
	}
	if _, err := os.Stat(s.NoteFile(id)); err != nil {
		t.Error("note file not restored")
	}
}

func TestReopenAndAddAt(t *testing.T) {
	s := open(t, t.TempDir())
	p := add(t, s, "acme", "p", "")
	add(t, s, "acme", "c1", p)
	_, done, err := s.Complete(p, at("2026-12-09 09:00"))
	if err != nil || len(done) != 2 {
		t.Fatalf("complete = %v, %v", done, err)
	}
	if err := s.Reopen(done, at("2026-12-09 09:01")); err != nil {
		t.Fatal(err)
	}
	for _, task := range load(t, s).Tasks {
		if task.Status != store.StatusOpen {
			t.Errorf("%s is %s after reopen", task.Title, task.Status)
		}
	}
	zero := 0
	if _, err := s.Add(store.NewTask{Parent: p, Title: "c0", At: &zero}, at("2026-12-09 09:02")); err != nil {
		t.Fatal(err)
	}
	if got := titles(t, s, "acme"); !reflect.DeepEqual(got, []string{"0p", "1c0", "1c1"}) {
		t.Errorf("add at 0 = %v", got)
	}
}
