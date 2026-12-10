package store

import (
	"bytes"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Note struct {
	ID      ID
	Project ID
	Title   string
	Created time.Time
}

func (s *Store) NoteFile(id ID) string { return filepath.Join(s.Dir, "notes", string(id)+".md") }

// NewNoteID picks an unused id for a note whose file is written before its row.
func (s *Store) NewNoteID() (ID, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	return newID(tx)
}

// AddNote records a note whose file already exists, in the named project,
// which is created when missing.
func (s *Store) AddNote(id ID, project, title string, now time.Time) (Note, error) {
	n := Note{ID: id, Title: title, Created: now}
	err := s.write(func(tx *sql.Tx) (bool, error) {
		p, err := ensureProject(tx, project)
		if err != nil {
			return false, err
		}
		n.Project = p.ID
		_, err = tx.Exec(`INSERT INTO notes (id, project, title, created) VALUES (?, ?, ?, ?)`, id, p.ID, title, stamp(now))
		return true, err
	})
	return n, err
}

func (s *Store) RenameNote(id ID, title string) error {
	return s.write(func(tx *sql.Tx) (bool, error) {
		res, err := tx.Exec(`UPDATE notes SET title = ? WHERE id = ? AND title != ?`, title, id, title)
		if err != nil {
			return false, err
		}
		n, _ := res.RowsAffected()
		return n > 0, nil
	})
}

// RemoveNote deletes the row and moves the file to trash/.
func (s *Store) RemoveNote(id ID) error {
	err := s.write(func(tx *sql.Tx) (bool, error) {
		res, err := tx.Exec(`DELETE FROM notes WHERE id = ?`, id)
		if err != nil {
			return false, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return false, fmt.Errorf("note %s: %w", id, ErrNotFound)
		}
		return true, nil
	})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(s.Dir, "trash"), 0o755); err != nil {
		return err
	}
	if err := os.Rename(s.NoteFile(id), s.trashFile(id)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Notes lists notes newest first; project "" lists every project's.
func (s *Store) Notes(project ID) ([]Note, error) {
	rows, err := s.db.Query(`SELECT id, project, title, created FROM notes WHERE ?1 = '' OR project = ?1 ORDER BY created DESC, id`, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Note
	for rows.Next() {
		var n Note
		var id, p, created string
		if err := rows.Scan(&id, &p, &n.Title, &created); err != nil {
			return nil, err
		}
		n.ID, n.Project = ID(id), ID(p)
		n.Created, _ = time.Parse(time.RFC3339, created)
		out = append(out, n)
	}
	return out, rows.Err()
}

// NoteTitle reads a note file's first "# " heading, or its first non-blank
// line, with ^id mentions shown as task titles.
func (s *Store) NoteTitle(id ID) (string, error) {
	t, err := s.rawNoteTitle(id)
	return s.ShowMentions(t), err
}

// ShowMentions rewrites ^id mentions as ^title for display.
func (s *Store) ShowMentions(text string) string {
	return ReplaceMentions(text, func(id ID) (string, bool) {
		var title string
		err := s.db.QueryRow(`SELECT title FROM tasks WHERE id = ?`, id).Scan(&title)
		return title, err == nil
	})
}

func (s *Store) rawNoteTitle(id ID) (string, error) {
	b, err := os.ReadFile(s.NoteFile(id))
	if err != nil {
		return "", err
	}
	first := ""
	for line := range bytes.Lines(b) {
		l := strings.TrimSpace(string(line))
		if t, ok := strings.CutPrefix(l, "# "); ok && strings.TrimSpace(t) != "" {
			return strings.TrimSpace(t), nil
		}
		if first == "" && l != "" && l != "#" {
			first = l
		}
	}
	if r := []rune(first); len(r) > 60 {
		first = string(r[:59]) + "…"
	}
	return first, nil
}

var mention = regexp.MustCompile(`\^([0-9a-z]{4})\b`)

// Mentions maps each task id that a note mentions as ^id to those notes.
func (s *Store) Mentions() (map[ID][]Note, error) {
	notes, err := s.Notes("")
	if err != nil {
		return nil, err
	}
	out := map[ID][]Note{}
	for _, n := range notes {
		b, err := os.ReadFile(s.NoteFile(n.ID))
		if err != nil {
			continue // a missing file mentions nothing
		}
		seen := map[ID]bool{}
		for _, m := range mention.FindAllSubmatch(b, -1) {
			if id := ID(m[1]); !seen[id] {
				seen[id] = true
				out[id] = append(out[id], n)
			}
		}
	}
	return out, nil
}

// ReplaceMentions rewrites each ^id in text as ^title, so no id reaches a display.
func ReplaceMentions(text string, title func(ID) (string, bool)) string {
	return mention.ReplaceAllStringFunc(text, func(m string) string {
		if t, ok := title(ID(m[1:])); ok {
			return "^" + t
		}
		return m
	})
}
