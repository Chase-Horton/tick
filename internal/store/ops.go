package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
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
	Estimate    *int // minutes
	Tags        []string
	Description string  // written below the heading in the task's file
	At          *int    // index among the siblings; nil adds at the end
	Card        *AzLink // links the new task to this card; its Task is filled in
}

// Add creates the task row, its created event and tasks/<id>.md together.
func (s *Store) Add(nt NewTask, now time.Time) (Task, error) {
	var t Task
	var file string
	err := s.write(func(tx *sql.Tx) (bool, error) {
		t = Task{Parent: nt.Parent, Title: nt.Title, Status: StatusOpen, Priority: nt.Priority,
			Due: nt.Due, Planned: nt.Planned, Estimate: nt.Estimate, Tags: nt.Tags, Created: now}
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
		_, err = tx.Exec(`INSERT INTO tasks (id, project, parent, position, title, status, priority, due, planned, estimate, tags, created)
			VALUES (?, ?, ?, (SELECT count(*) FROM tasks WHERE project = ?2 AND parent IS ?3), ?, 'open', ?, ?, ?, ?, ?, ?)`,
			t.ID, t.Project, nullID(t.Parent), t.Title, prio, dateArg(t.Due), dateArg(t.Planned), intArg(t.Estimate), strings.Join(t.Tags, " "), stamp(now))
		if err != nil {
			return false, err
		}
		if nt.At != nil {
			if _, err := tx.Exec(`UPDATE tasks SET position = position + 1 WHERE project = ? AND parent IS ? AND position >= ?`,
				t.Project, nullID(t.Parent), *nt.At); err != nil {
				return false, err
			}
			if _, err := tx.Exec(`UPDATE tasks SET position = ? WHERE id = ?`, *nt.At, t.ID); err != nil {
				return false, err
			}
		}
		if err := renumber(tx, t.Project, t.Parent); err != nil {
			return false, err
		}
		if err := addEvent(tx, t.ID, now, EvCreated, ""); err != nil {
			return false, err
		}
		if nt.Card != nil {
			l := *nt.Card
			l.Task = t.ID
			if err := insertAzLink(tx, l); err != nil {
				return false, err
			}
		}
		file = s.TaskFile(t.ID)
		return true, os.WriteFile(file, taskFileBody(t.Title, nt.Description), 0o644)
	})
	if err != nil && file != "" {
		os.Remove(file)
	}
	return t, err
}

func intArg(n *int) any {
	if n == nil {
		return nil
	}
	return *n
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
// each, and stops the timer if it runs on one of them. It returns the tasks it
// completed, for undo.
func (s *Store) Complete(id ID, now time.Time) (stopped *Session, completed []ID, err error) {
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
			completed = append(completed, t.ID)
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
	return stopped, completed, err
}

// Finish sets one task done or cancelled with a done or cancelled event,
// leaving its subtasks as they are, and stops the timer if it runs on the
// task itself. A task already at st is left alone.
func (s *Store) Finish(id ID, st Status, now time.Time) (stopped *Session, err error) {
	kind := map[Status]EventKind{StatusDone: EvDone, StatusCancelled: EvCancelled}[st]
	if kind == "" {
		return nil, fmt.Errorf("finish with status %q", st)
	}
	err = s.write(func(tx *sql.Tx) (bool, error) {
		res, err := tx.Exec(`UPDATE tasks SET status = ? WHERE id = ? AND status != ?`, st, id, st)
		if err != nil {
			return false, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			var n int
			err := tx.QueryRow(`SELECT count(*) FROM tasks WHERE id = ?`, id).Scan(&n)
			if err == nil && n == 0 {
				err = fmt.Errorf("task %s: %w", id, ErrNotFound)
			}
			return false, err
		}
		if err := addEvent(tx, id, now, kind, ""); err != nil {
			return false, err
		}
		stopped, err = stopIfRunning(tx, map[ID]bool{id: true}, now)
		return true, err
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
	return s.Update(id, Patch{Title: Some(title)}, now)
}

// Update applies a patch. A new title writes a renamed event and rewrites the
// file's heading; other fields write no event.
func (s *Store) Update(id ID, p Patch, now time.Time) error {
	if p.Title.Set && strings.TrimSpace(p.Title.V) == "" {
		return errors.New("a task needs a title")
	}
	return s.write(func(tx *sql.Tx) (bool, error) {
		ts, err := readTasks(tx, `WHERE id = ?`, id)
		if err != nil || len(ts) == 0 {
			return false, cmpErr(err, fmt.Errorf("task %s: %w", id, ErrNotFound))
		}
		old := ts[0]
		var sets []string
		var args []any
		set := func(col string, v any) { sets, args = append(sets, col+" = ?"), append(args, v) }
		renamed := p.Title.Set && p.Title.V != old.Title
		if renamed {
			set("title", p.Title.V)
		}
		if p.Priority.Set {
			var v any
			if p.Priority.V != NoPriority {
				v = string(p.Priority.V)
			}
			set("priority", v)
		}
		if p.Due.Set {
			set("due", dateArg(p.Due.V))
		}
		if p.Planned.Set {
			set("planned", dateArg(p.Planned.V))
		}
		if p.Estimate.Set {
			set("estimate", intArg(p.Estimate.V))
		}
		if p.Tags.Set {
			set("tags", strings.Join(p.Tags.V, " "))
		}
		if p.Sequential.Set {
			set("sequential", p.Sequential.V)
		}
		if len(sets) == 0 {
			return false, nil
		}
		res, err := tx.Exec(`UPDATE tasks SET `+strings.Join(sets, ", ")+` WHERE id = ?`, append(args, id)...)
		if err != nil {
			return false, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return false, nil
		}
		if !renamed {
			return true, nil
		}
		if err := addEvent(tx, id, now, EvRenamed, old.Title); err != nil {
			return false, err
		}
		if t, ok, err := s.FileTitle(id); err == nil && ok && t == p.Title.V {
			return true, nil
		}
		return true, s.rewriteHeading(id, p.Title.V)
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

// RemoveProject deletes a project with its tasks and notes, moving their
// files to trash/ so no text is lost. Events stay, so logged time survives.
// Reinsert undoes it.
func (s *Store) RemoveProject(name string) (Removed, error) {
	var r Removed
	err := s.write(func(tx *sql.Tx) (bool, error) {
		var p Project
		if err := tx.QueryRow(`SELECT id, name, position FROM projects WHERE name = ?`, name).Scan(&p.ID, &p.Name, &p.Position); err != nil {
			return false, notFound(err, "project "+name)
		}
		r.Project = &p
		var err error
		if r.Tasks, err = readTasks(tx, `WHERE project = ?`, p.ID); err != nil {
			return false, err
		}
		sortParentsFirst(r.Tasks)
		if r.DayOrder, err = dayEntries(tx, r.Tasks); err != nil {
			return false, err
		}
		if r.AzLinks, err = azLinksOf(tx, r.Tasks); err != nil {
			return false, err
		}
		rows, err := tx.Query(`SELECT id, title, created FROM notes WHERE project = ?`, p.ID)
		if err != nil {
			return false, err
		}
		for rows.Next() {
			var id, title, created string
			if err := rows.Scan(&id, &title, &created); err != nil {
				rows.Close()
				return false, err
			}
			at, _ := time.Parse(time.RFC3339, created)
			r.Notes = append(r.Notes, Note{ID(id), p.ID, title, at})
		}
		rows.Close()
		if _, err := tx.Exec(`PRAGMA defer_foreign_keys = ON`); err != nil {
			return false, err
		}
		for _, q := range []string{`DELETE FROM az_links WHERE task IN (SELECT id FROM tasks WHERE project = ?)`, `DELETE FROM tasks WHERE project = ?`, `DELETE FROM notes WHERE project = ?`, `DELETE FROM projects WHERE id = ?`} {
			if _, err := tx.Exec(q, p.ID); err != nil {
				return false, err
			}
		}
		return true, renumberProjects(tx)
	})
	if err != nil {
		return r, err
	}
	return r, s.moveFiles(r, true)
}
