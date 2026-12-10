package store_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chase-Horton/tick/internal/store"
)

func TestParseEstimate(t *testing.T) {
	for in, want := range map[string]int{"90m": 90, "90": 90, "2h": 120, "1h30": 90, "1h30m": 90, "1:30": 90, "0:05": 5} {
		if got, ok := store.ParseEstimate(in); !ok || got != want {
			t.Errorf("ParseEstimate(%q) = %d, %v; want %d", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "h", "0", "-5m", "1:3", "1:75", "abc", "+3"} {
		if got, ok := store.ParseEstimate(in); ok {
			t.Errorf("ParseEstimate(%q) = %d, want rejection", in, got)
		}
	}
}

// A version 1 database gains the estimate column in schema order, so its
// tk.jsonl survives a restore byte for byte.
func TestMigrateV1(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "tasks"), 0o755)
	db, err := sql.Open("sqlite", filepath.Join(dir, "tk.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
CREATE TABLE projects (id TEXT PRIMARY KEY, name TEXT NOT NULL UNIQUE, position INTEGER NOT NULL);
CREATE TABLE tasks (id TEXT PRIMARY KEY, project TEXT NOT NULL REFERENCES projects(id), parent TEXT REFERENCES tasks(id),
  position INTEGER NOT NULL, sequential INTEGER NOT NULL DEFAULT 0, title TEXT NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('open','done','cancelled','blocked')), priority TEXT CHECK (priority IN ('h','m','l')),
  due TEXT, planned TEXT, tags TEXT NOT NULL DEFAULT '', created TEXT NOT NULL);
CREATE TABLE notes (id TEXT PRIMARY KEY, project TEXT NOT NULL REFERENCES projects(id), title TEXT NOT NULL, created TEXT NOT NULL);
CREATE TABLE events (seq INTEGER PRIMARY KEY, task TEXT NOT NULL, at TEXT NOT NULL, kind TEXT NOT NULL, detail TEXT NOT NULL DEFAULT '');
CREATE TABLE ui_state (key TEXT PRIMARY KEY, value TEXT NOT NULL);
INSERT INTO projects VALUES ('p000', 'work', 0);
INSERT INTO tasks VALUES ('a000', 'p000', NULL, 0, 1, 'parent', 'open', 'h', '2026-12-10', NULL, 'x', '2026-12-01T08:00:00Z');
INSERT INTO tasks VALUES ('b000', 'p000', 'a000', 0, 0, 'child', 'open', NULL, NULL, NULL, '', '2026-12-01T08:00:00Z');
PRAGMA user_version = 1;`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	s := open(t, dir)
	n := 90
	if err := s.Update("b000", store.Patch{Estimate: store.Some(&n)}, at("2026-12-09 09:00")); err != nil {
		t.Fatal(err)
	}
	b, err := s.Export()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"table":"tasks","id":"b000","project":"p000","parent":"a000","position":0,"sequential":0,"title":"child","status":"open","estimate":90,"tags":"","created":"2026-12-01T08:00:00Z"}`
	if !strings.Contains(string(b), want+"\n") {
		t.Errorf("export lacks the migrated row:\n%s", b)
	}
	s.Close()
	if err := store.Restore(dir); err != nil {
		t.Fatalf("restore after migration: %v", err)
	}
	if tk, _, err := open(t, dir).Task("b000"); err != nil || tk.Estimate == nil || *tk.Estimate != 90 {
		t.Errorf("restored task = %+v, %v", tk, err)
	}
}
