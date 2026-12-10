package store_test

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Chase-Horton/tick/internal/store"
)

func card(n int, state, title string) store.AzLink {
	return store.AzLink{Org: "https://dev.azure.com/acme", Project: "Shop", Card: n, URL: "https://dev.azure.com/acme/Shop/_workitems/edit/" + strconv.Itoa(n),
		BaseRev: 3, BaseState: state, BaseTitle: title, SyncedAt: stored(at("2026-12-09 10:00"))}
}

// stored is t as it reads back from the database: RFC3339, offset kept, zone name lost.
func stored(t time.Time) time.Time {
	r, _ := time.Parse(time.RFC3339, t.Format(time.RFC3339))
	return r
}

func TestLinkAndUnlink(t *testing.T) {
	s := open(t, t.TempDir())
	a := add(t, s, "acme", "Fix token race", "")
	b := add(t, s, "acme", "Load test", "")
	l := card(4301, "Active", "Fix token race")
	l.Task = a
	if err := s.LinkCard(l); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.AzLinkOf(a)
	if err != nil || !ok || got != l {
		t.Fatalf("AzLinkOf = %+v %v %v, want %+v", got, ok, err, l)
	}
	if sn := load(t, s); sn.Az[a].Card != 4301 || len(sn.Az) != 1 {
		t.Errorf("snapshot links = %+v", sn.Az)
	}

	again := card(4301, "Active", "x")
	again.Task = b
	if err := s.LinkCard(again); !errors.Is(err, store.ErrLinked) {
		t.Errorf("linking a linked card: %v, want ErrLinked", err)
	}
	other := card(4302, "New", "y")
	other.Task = a
	if err := s.LinkCard(other); !errors.Is(err, store.ErrLinked) {
		t.Errorf("linking a linked task: %v, want ErrLinked", err)
	}
	missing := card(4303, "New", "z")
	missing.Task = "zzzz"
	if err := s.LinkCard(missing); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("linking a missing task: %v, want ErrNotFound", err)
	}

	l.BaseRev, l.BaseState, l.BaseDesc, l.BaseBody = 5, "Resolved", "d1", "b1"
	if err := s.SetAzBase(l); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := s.AzLinkOf(a); got != l {
		t.Errorf("base after SetAzBase = %+v", got)
	}
	if _, err := s.UnlinkCard(a); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UnlinkCard(a); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("second unlink: %v, want ErrNotFound", err)
	}
	if ls, _ := s.AzLinks(); len(ls) != 0 {
		t.Errorf("links after unlink = %+v", ls)
	}
}

func TestAddWithCardIsOneWrite(t *testing.T) {
	s := open(t, t.TempDir())
	l := card(4320, "New", "Rate limit docs")
	task, err := s.Add(store.NewTask{Project: "acme", Title: "Rate limit docs", Card: &l}, at("2026-12-09 10:00"))
	if err != nil {
		t.Fatal(err)
	}
	if got, ok, _ := s.AzLinkOf(task.ID); !ok || got.Card != 4320 {
		t.Errorf("new task's link = %+v %v", got, ok)
	}
	// A second task for the same card fails and leaves nothing behind.
	if _, err := s.Add(store.NewTask{Project: "acme", Title: "dup", Card: &l}, at("2026-12-09 10:00")); !errors.Is(err, store.ErrLinked) {
		t.Fatalf("second task for the card: %v", err)
	}
	if n := len(load(t, s).Tasks); n != 1 {
		t.Errorf("%d tasks after the failed add, want 1", n)
	}
}

func TestDeleteTakesTheLinkAndUndoPutsItBack(t *testing.T) {
	s := open(t, t.TempDir())
	parent := add(t, s, "acme", "Auth", "")
	child := add(t, s, "acme", "Login", parent)
	l := card(4310, "Active", "Login")
	l.Task = child
	if err := s.LinkCard(l); err != nil {
		t.Fatal(err)
	}
	r, err := s.Delete(parent, at("2026-12-09 11:00"))
	if err != nil {
		t.Fatal(err)
	}
	if ls, _ := s.AzLinks(); len(ls) != 0 {
		t.Errorf("links after delete = %+v", ls)
	}
	if err := s.Reinsert(r); err != nil {
		t.Fatal(err)
	}
	if got, ok, _ := s.AzLinkOf(child); !ok || got != l {
		t.Errorf("link after undo = %+v %v, want %+v", got, ok, l)
	}

	rp, err := s.RemoveProject("acme")
	if err != nil {
		t.Fatal(err)
	}
	if ls, _ := s.AzLinks(); len(ls) != 0 {
		t.Errorf("links after removing the project = %+v", ls)
	}
	if err := s.Reinsert(rp); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.AzLinkOf(child); !ok {
		t.Error("undoing the project removal lost the link")
	}
}

func TestRestoreKeepsLinks(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	a := add(t, s, "acme", "Fix token race", "")
	l := card(4301, "Active", `quotes " and ✔`)
	l.Task = a
	if err := s.LinkCard(l); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(dir, "tk.jsonl"))
	if !strings.Contains(string(before), `{"table":"az_links","task":"`+string(a)+`","org":"https://dev.azure.com/acme","project":"Shop","card":4301,`) {
		t.Fatalf("tk.jsonl has no az_links row:\n%s", before)
	}
	s.Close()
	if err := store.Restore(dir); err != nil {
		t.Fatal(err)
	}
	s2 := open(t, dir)
	after, _ := s2.Export()
	if string(after) != string(before) {
		t.Errorf("restore changed the export:\n%s\nvs\n%s", before, after)
	}
	if got, ok, _ := s2.AzLinkOf(a); !ok || got != l {
		t.Errorf("restored link = %+v, want %+v", got, l)
	}
}

func TestMigrateFromV3AddsLinks(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	add(t, s, "acme", "Old task", "")
	s.Close()
	// Take the database back to schema 3: no az_links table.
	db, err := sql.Open("sqlite", filepath.Join(dir, "tk.db"))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`DROP TABLE az_links`, `PRAGMA user_version = 3`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	s2 := open(t, dir)
	id := load(t, s2).Tasks[0].ID
	l := card(1, "New", "Old task")
	l.Task = id
	if err := s2.LinkCard(l); err != nil {
		t.Fatalf("link after migration: %v", err)
	}
}

// v4 is the schema the phase 13 build shipped as user_version 4: az_links
// with base_pushed, and events without the cancelled kind.
var v4 = []string{
	`DROP TABLE az_links`,
	`CREATE TABLE az_links (
  task        TEXT PRIMARY KEY REFERENCES tasks(id),
  org         TEXT NOT NULL,
  project     TEXT NOT NULL,
  card        INTEGER NOT NULL,
  url         TEXT NOT NULL,
  base_rev    INTEGER NOT NULL,
  base_state  TEXT NOT NULL,
  base_title  TEXT NOT NULL,
  base_pushed INTEGER NOT NULL DEFAULT 0,
  synced_at   TEXT NOT NULL,
  UNIQUE (org, card)
)`,
	`CREATE TABLE events_v4 (
  seq    INTEGER PRIMARY KEY,
  task   TEXT NOT NULL,
  at     TEXT NOT NULL,
  kind   TEXT NOT NULL CHECK (kind IN ('created','renamed','moved','start','stop',
                                       'block','unblock','done','reopened')),
  detail TEXT NOT NULL DEFAULT ''
)`,
	`INSERT INTO events_v4 SELECT * FROM events`,
	`DROP TABLE events`,
	`ALTER TABLE events_v4 RENAME TO events`,
	`CREATE INDEX events_kind ON events (kind, seq)`,
	`PRAGMA user_version = 4`,
}

func TestMigrateFromV4KeepsLinks(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	a := add(t, s, "acme", "Fix token race", "")
	s.Close()
	db, err := sql.Open("sqlite", filepath.Join(dir, "tk.db"))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range append(v4, `INSERT INTO az_links VALUES ('`+string(a)+`', 'https://dev.azure.com/acme', 'Shop', 4301, 'u', 7, 'Active', 'Fix token race', 5400, '2026-12-09T10:00:00Z')`) {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	db.Close()
	// tk.jsonl as a v4 tk wrote it, with base_pushed.
	jsonl := filepath.Join(dir, "tk.jsonl")
	b, _ := os.ReadFile(jsonl)
	os.WriteFile(jsonl, []byte(strings.Replace(string(b), `{"table":"events"`, `{"table":"az_links","task":"`+string(a)+`","base_pushed":5400}`+"\n"+`{"table":"events"`, 1)), 0o644)

	s2 := open(t, dir)
	got, ok, err := s2.AzLinkOf(a)
	syncedAt, _ := time.Parse(time.RFC3339, "2026-12-09T10:00:00Z")
	want := store.AzLink{Task: a, Org: "https://dev.azure.com/acme", Project: "Shop", Card: 4301, URL: "u", BaseRev: 7, BaseState: "Active", BaseTitle: "Fix token race", SyncedAt: syncedAt}
	if err != nil || !ok || got != want {
		t.Fatalf("link after migration = %+v %v %v\nwant %+v", got, ok, err, want)
	}
	after, _ := os.ReadFile(jsonl)
	if !strings.Contains(string(after), `"base_title":"Fix token race","synced_at":"2026-12-09T10:00:00Z","base_desc":"","base_body":""}`) || strings.Contains(string(after), "base_pushed") {
		t.Errorf("tk.jsonl after the migration:\n%s", after)
	}
	if _, err := s2.Finish(a, store.StatusCancelled, at("2026-12-10 09:00")); err != nil {
		t.Fatalf("a cancelled event after the migration: %v", err)
	}
	s2.Close()
	if err := store.Restore(dir); err != nil {
		t.Fatalf("restore after the migration: %v", err)
	}
}

func TestFinishLeavesSubtasks(t *testing.T) {
	s := open(t, t.TempDir())
	parent := add(t, s, "acme", "Auth", "")
	child := add(t, s, "acme", "Login", parent)
	if _, err := s.Finish(parent, store.StatusDone, at("2026-12-10 09:00")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Finish(parent, store.StatusCancelled, at("2026-12-10 09:05")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Finish(parent, store.StatusCancelled, at("2026-12-10 09:10")); err != nil {
		t.Fatal(err)
	}
	sn := load(t, s)
	status := map[store.ID]store.Status{}
	for _, x := range sn.Tasks {
		status[x.ID] = x.Status
	}
	if status[parent] != store.StatusCancelled || status[child] != store.StatusOpen {
		t.Errorf("statuses = %v, want the parent cancelled and the child open", status)
	}
	b, _ := s.Export()
	var kinds []string
	for _, line := range strings.Split(string(b), "\n") {
		if strings.Contains(line, `"table":"events"`) && strings.Contains(line, string(parent)) && !strings.Contains(line, `"created"`) {
			kinds = append(kinds, line[strings.Index(line, `"kind":`):])
		}
	}
	if len(kinds) != 2 || !strings.HasPrefix(kinds[0], `"kind":"done"`) || !strings.HasPrefix(kinds[1], `"kind":"cancelled"`) {
		t.Errorf("events = %q, want one done and one cancelled", kinds)
	}
	if _, err := s.Finish(parent, store.StatusOpen, at("2026-12-10 09:15")); err == nil {
		t.Error("Finish with status open did not fail")
	}
	if _, err := s.Finish("zzzz", store.StatusDone, at("2026-12-10 09:15")); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("Finish of a missing task: %v", err)
	}
}

func TestBodyKeepsTheHeading(t *testing.T) {
	s := open(t, t.TempDir())
	a := add(t, s, "acme", "Fix token race", "")
	path := s.TaskFile(a)
	os.WriteFile(path, []byte("<!-- kept -->\n# Fix token race\r\n\nold notes\n"), 0o644)
	if b, err := s.Body(a); err != nil || b != "\nold notes\n" {
		t.Errorf("Body = %q %v", b, err)
	}
	if err := s.SetBody(a, "\n\nnew **notes**\n\n"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "<!-- kept -->\n# Fix token race\r\n\nnew **notes**\n" {
		t.Errorf("file after SetBody = %q", b)
	}
	if err := s.SetBody(a, ""); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "<!-- kept -->\n# Fix token race\r\n" {
		t.Errorf("file after clearing the body = %q", b)
	}
	os.Remove(path)
	if b, err := s.Body(a); err != nil || b != "" {
		t.Errorf("Body of a missing file = %q %v", b, err)
	}
	if err := s.SetBody(a, "back"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "# Fix token race\n\nback\n" {
		t.Errorf("SetBody on a missing file = %q", b)
	}
}
