package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Chase-Horton/tick/internal/store"
)

func TestNotesAndMentions(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	task := add(t, s, "acme-api", "API endpoints", "")
	id, err := s.NewNoteID()
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(s.NoteFile(id), []byte("# Vendor list\n\nWaiting on ^"+string(task)+" before we announce.\n"), 0o644)
	if title, _ := s.NoteTitle(id); title != "Vendor list" {
		t.Errorf("NoteTitle = %q", title)
	}
	if _, err := s.AddNote(id, "acme-api", "Vendor list", at("2026-12-09 09:00")); err != nil {
		t.Fatal(err)
	}
	m, err := s.Mentions()
	if err != nil || len(m[task]) != 1 || m[task][0].Title != "Vendor list" {
		t.Fatalf("Mentions = %v, %v", m, err)
	}
	text, _ := os.ReadFile(s.NoteFile(id))
	got := store.ReplaceMentions(string(text), func(i store.ID) (string, bool) { return "API endpoints", i == task })
	if want := "# Vendor list\n\nWaiting on ^API endpoints before we announce.\n"; got != want {
		t.Errorf("ReplaceMentions = %q", got)
	}
	if err := s.RemoveNote(id); err != nil {
		t.Fatal(err)
	}
	if ns, _ := s.Notes(""); len(ns) != 0 {
		t.Errorf("notes after remove = %v", ns)
	}
	if _, err := os.Stat(filepath.Join(dir, "trash", string(id)+".md")); err != nil {
		t.Errorf("removed note not in trash: %v", err)
	}
}
