package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type NewTask struct {
	Project     string // name; created when missing. Ignored with Parent.
	Parent      ID
	Title       string
	Priority    Priority
	Due         *Date
	Planned     *Date
	Tags        []string
	Description string // written below the heading in the task's file
}

// Add creates the task row, its created event and tasks/<id>.md together.
func (s *Store) Add(nt NewTask, now time.Time) (Task, error) {
	var t Task
	var file string
	err := s.write(func(tx *sql.Tx) (bool, error) {
		t = Task{Parent: nt.Parent, Title: nt.Title, Status: StatusOpen, Priority: nt.Priority,
			Due: nt.Due, Planned: nt.Planned, Tags: nt.Tags, Created: now}
		if nt.Parent != "" {
			if err := tx.QueryRow(`SELECT project FROM tasks WHERE id = ?`, nt.Parent).Scan(&t.Project); err != nil {
				return false, notFound(err, "task "+string(nt.Parent))
			}
		} else {
			p, err := ensureProject(tx, nt.Project)
			if err != nil {
				return false, err
			}
			t.Project = p.ID
		}
		var err error
		if t.ID, err = newID(tx); err != nil {
			return false, err
		}
		var prio any
		if t.Priority != NoPriority {
			prio = string(t.Priority)
		}
		_, err = tx.Exec(`INSERT INTO tasks (id, project, parent, position, title, status, priority, due, planned, tags, created)
			VALUES (?, ?, ?, (SELECT count(*) FROM tasks WHERE project = ?2 AND parent IS ?3), ?, 'open', ?, ?, ?, ?, ?)`,
			t.ID, t.Project, nullID(t.Parent), t.Title, prio, dateArg(t.Due), dateArg(t.Planned), strings.Join(t.Tags, " "), stamp(now))
		if err != nil {
			return false, err
		}
		if err := renumber(tx, t.Project, t.Parent); err != nil {
			return false, err
		}
		if err := addEvent(tx, t.ID, now, EvCreated, ""); err != nil {
			return false, err
		}
		file = s.TaskFile(t.ID)
		return true, os.WriteFile(file, taskFileBody(t.Title, nt.Description), 0o644)
	})
	if err != nil && file != "" {
		os.Remove(file)
	}
	return t, err
}

func nullID(id ID) any {
	if id == "" {
		return nil
	}
	return string(id)
}

func notFound(err error, what string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%s: %w", what, ErrNotFound)
	}
	return err
}

// renumber sets position 0..n among a parent's children.
func renumber(tx *sql.Tx, project ID, parent ID) error {
	_, err := tx.Exec(`UPDATE tasks SET position = o.n FROM (
		SELECT id, row_number() OVER (ORDER BY position, created, id) - 1 AS n FROM tasks WHERE project = ? AND parent IS ?
	) AS o WHERE tasks.id = o.id AND tasks.position != o.n`, project, nullID(parent))
	return err
}

func renumberProjects(tx *sql.Tx) error {
	_, err := tx.Exec(`UPDATE projects SET position = o.n FROM (
		SELECT id, row_number() OVER (ORDER BY position, name) - 1 AS n FROM projects
	) AS o WHERE projects.id = o.id AND projects.position != o.n`)
	return err
}

func ensureProject(tx *sql.Tx, name string) (Project, error) {
	p := Project{Name: name}
	err := tx.QueryRow(`SELECT id, position FROM projects WHERE name = ?`, name).Scan(&p.ID, &p.Position)
	if !errors.Is(err, sql.ErrNoRows) {
		return p, err
	}
	if !ValidProjectName(name) {
		return p, fmt.Errorf("bad project name %q", name)
	}
	if p.ID, err = newID(tx); err != nil {
		return p, err
	}
	err = tx.QueryRow(`INSERT INTO projects (id, name, position) VALUES (?, ?, (SELECT count(*) FROM projects)) RETURNING position`, p.ID, name).Scan(&p.Position)
	return p, err
}

// subtree returns id and every descendant.
func subtree(tx *sql.Tx, id ID) ([]Task, error) {
	return readTasks(tx, `WHERE id IN (
		WITH RECURSIVE sub(id) AS (SELECT ? UNION ALL SELECT t.id FROM tasks t JOIN sub ON t.parent = sub.id)
		SELECT id FROM sub)`, id)
}

// Complete marks id and its active descendants done, writing a done event for
// each, and stops the timer if it runs on one of them.
func (s *Store) Complete(id ID, now time.Time) (stopped *Session, err error) {
	err = s.write(func(tx *sql.Tx) (bool, error) {
		ts, err := subtree(tx, id)
		if err != nil {
			return false, err
		}
		if len(ts) == 0 {
			return false, fmt.Errorf("task %s: %w", id, ErrNotFound)
		}
		ids := map[ID]bool{}
		for _, t := range ts {
			if !t.Status.Active() {
				continue
			}
			ids[t.ID] = true
			if _, err := tx.Exec(`UPDATE tasks SET status = 'done' WHERE id = ?`, t.ID); err != nil {
				return false, err
			}
			if err := addEvent(tx, t.ID, now, EvDone, ""); err != nil {
				return false, err
			}
		}
		if stopped, err = stopIfRunning(tx, ids, now); err != nil {
			return false, err
		}
		return len(ids) > 0, nil
	})
	return stopped, err
}

// Block sets status blocked with a block event holding the reason, and stops
// the timer when it runs on the task or below it.
func (s *Store) Block(id ID, reason string, now time.Time) (stopped *Session, err error) {
	err = s.write(func(tx *sql.Tx) (bool, error) {
		ts, err := subtree(tx, id)
		if err != nil {
			return false, err
		}
		if len(ts) == 0 {
			return false, fmt.Errorf("task %s: %w", id, ErrNotFound)
		}
		ids := map[ID]bool{}
		for _, t := range ts {
			ids[t.ID] = true
			if t.ID == id && !t.Status.Active() {
				return false, fmt.Errorf("%q is %s", t.Title, t.Status)
			}
		}
		if _, err := tx.Exec(`UPDATE tasks SET status = 'blocked' WHERE id = ?`, id); err != nil {
			return false, err
		}
		if err := addEvent(tx, id, now, EvBlock, reason); err != nil {
			return false, err
		}
		stopped, err = stopIfRunning(tx, ids, now)
		return true, err
	})
	return stopped, err
}

// Unblock sets a blocked task back to open. It reports false when it was not blocked.
func (s *Store) Unblock(id ID, now time.Time) (bool, error) {
	var was bool
	err := s.write(func(tx *sql.Tx) (bool, error) {
		res, err := tx.Exec(`UPDATE tasks SET status = 'open' WHERE id = ? AND status = 'blocked'`, id)
		if err != nil {
			return false, err
		}
		n, _ := res.RowsAffected()
		if was = n == 1; !was {
			return false, nil
		}
		return true, addEvent(tx, id, now, EvUnblock, "")
	})
	return was, err
}

// ToggleSequential flips sequence order and returns the new setting.
func (s *Store) ToggleSequential(id ID) (bool, error) {
	var on bool
	err := s.write(func(tx *sql.Tx) (bool, error) {
		err := tx.QueryRow(`UPDATE tasks SET sequential = 1 - sequential WHERE id = ? RETURNING sequential`, id).Scan(&on)
		return true, notFound(err, "task "+string(id))
	})
	return on, err
}

// Rename sets the title with a renamed event holding the old title, and makes
// the file's first "# " line match.
func (s *Store) Rename(id ID, title string, now time.Time) error {
	return s.write(func(tx *sql.Tx) (bool, error) {
		var old string
		if err := tx.QueryRow(`SELECT title FROM tasks WHERE id = ?`, id).Scan(&old); err != nil {
			return false, notFound(err, "task "+string(id))
		}
		if old == title {
			return false, nil
		}
		if _, err := tx.Exec(`UPDATE tasks SET title = ? WHERE id = ?`, title, id); err != nil {
			return false, err
		}
		if err := addEvent(tx, id, now, EvRenamed, old); err != nil {
			return false, err
		}
		if t, ok, err := s.FileTitle(id); err == nil && ok && t == title {
			return true, nil
		}
		return true, s.rewriteHeading(id, title)
	})
}

func (s *Store) AddProject(name string) (Project, error) {
	var p Project
	err := s.write(func(tx *sql.Tx) (bool, error) {
		var n int
		if err := tx.QueryRow(`SELECT count(*) FROM projects WHERE name = ?`, name).Scan(&n); err != nil {
			return false, err
		}
		if n > 0 {
			return false, fmt.Errorf("project %q: %w", name, ErrExists)
		}
		var err error
		p, err = ensureProject(tx, name)
		return true, err
	})
	return p, err
}

func (s *Store) RenameProject(old, name string) error {
	if !ValidProjectName(name) {
		return fmt.Errorf("bad project name %q", name)
	}
	return s.write(func(tx *sql.Tx) (bool, error) {
		var n int
		if err := tx.QueryRow(`SELECT count(*) FROM projects WHERE name = ?`, name).Scan(&n); err != nil {
			return false, err
		}
		if n > 0 {
			return false, fmt.Errorf("project %q: %w", name, ErrExists)
		}
		res, err := tx.Exec(`UPDATE projects SET name = ? WHERE name = ?`, name, old)
		if err != nil {
			return false, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return false, fmt.Errorf("project %q: %w", old, ErrNotFound)
		}
		return true, nil
	})
}

// RemoveProject deletes a project and its tasks, moving their files to
// trash/<id>.md so no text is lost. Events stay, so logged time survives.
func (s *Store) RemoveProject(name string) (removed int, err error) {
	var ids []ID
	err = s.write(func(tx *sql.Tx) (bool, error) {
		var pid ID
		if err := tx.QueryRow(`SELECT id FROM projects WHERE name = ?`, name).Scan(&pid); err != nil {
			return false, notFound(err, "project "+name)
		}
		ts, err := readTasks(tx, `WHERE project = ?`, pid)
		if err != nil {
			return false, err
		}
		for _, t := range ts {
			ids = append(ids, t.ID)
		}
		if _, err := tx.Exec(`PRAGMA defer_foreign_keys = ON`); err != nil {
			return false, err
		}
		for _, q := range []string{`DELETE FROM tasks WHERE project = ?`, `DELETE FROM notes WHERE project = ?`, `DELETE FROM projects WHERE id = ?`} {
			if _, err := tx.Exec(q, pid); err != nil {
				return false, err
			}
		}
		if err := renumberProjects(tx); err != nil {
			return false, err
		}
		if len(ids) > 0 {
			if err := os.MkdirAll(filepath.Dir(s.trashFile(ids[0])), 0o755); err != nil {
				return false, err
			}
		}
		return true, nil
	})
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := os.Rename(s.TaskFile(id), s.trashFile(id)); err != nil && !os.IsNotExist(err) {
			return len(ids), err
		}
	}
	return len(ids), nil
}
