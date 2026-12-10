package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Removed is everything a delete took away, so undo can put it back.
type Removed struct {
	Project  *Project // set when a whole project went
	Tasks    []Task
	Notes    []Note
	DayOrder []DayEntry // day plan entries of the removed tasks
	AzLinks  []AzLink   // Azure Boards links of the removed tasks
}

// Delete removes a task and its subtree, moving their files to trash/ and
// stopping the timer when it runs on one of them. Events stay, so logged time survives.
func (s *Store) Delete(id ID, now time.Time) (Removed, error) {
	var r Removed
	err := s.write(func(tx *sql.Tx) (bool, error) {
		ts, err := subtree(tx, id)
		if err != nil || len(ts) == 0 {
			return false, cmpErr(err, fmt.Errorf("task %s: %w", id, ErrNotFound))
		}
		r.Tasks = ts
		if r.DayOrder, err = dayEntries(tx, ts); err != nil {
			return false, err
		}
		if r.AzLinks, err = azLinksOf(tx, ts); err != nil {
			return false, err
		}
		ids := map[ID]bool{}
		for _, t := range ts {
			ids[t.ID] = true
		}
		if _, err := stopIfRunning(tx, ids, now); err != nil {
			return false, err
		}
		if _, err := tx.Exec(`PRAGMA defer_foreign_keys = ON`); err != nil {
			return false, err
		}
		for _, t := range ts {
			if _, err := tx.Exec(`DELETE FROM az_links WHERE task = ?`, t.ID); err != nil {
				return false, err
			}
			if _, err := tx.Exec(`DELETE FROM tasks WHERE id = ?`, t.ID); err != nil {
				return false, err
			}
		}
		sortParentsFirst(r.Tasks)
		return true, renumber(tx, r.Tasks[0].Project, r.Tasks[0].Parent)
	})
	if err != nil {
		return r, err
	}
	return r, s.moveFiles(r, true)
}

// moveFiles moves the task and note files of r into trash/, or back out.
func (s *Store) moveFiles(r Removed, toTrash bool) error {
	if err := os.MkdirAll(filepath.Join(s.Dir, "trash"), 0o755); err != nil {
		return err
	}
	var errs []error
	move := func(live, trash string) {
		from, to := live, trash
		if !toTrash {
			from, to = trash, live
		}
		if err := os.Rename(from, to); err != nil && !os.IsNotExist(err) {
			errs = append(errs, err)
		}
	}
	for _, t := range r.Tasks {
		move(s.TaskFile(t.ID), s.trashFile(t.ID))
	}
	for _, n := range r.Notes {
		move(s.NoteFile(n.ID), s.trashFile(n.ID))
	}
	return errors.Join(errs...)
}

// Reinsert puts back what Delete or RemoveProject took, at the same places.
func (s *Store) Reinsert(r Removed) error {
	err := s.write(func(tx *sql.Tx) (bool, error) {
		if _, err := tx.Exec(`PRAGMA defer_foreign_keys = ON`); err != nil {
			return false, err
		}
		if p := r.Project; p != nil {
			if _, err := tx.Exec(`UPDATE projects SET position = position + 1 WHERE position >= ?`, p.Position); err != nil {
				return false, err
			}
			if _, err := tx.Exec(`INSERT INTO projects (id, name, position) VALUES (?, ?, ?)`, p.ID, p.Name, p.Position); err != nil {
				return false, err
			}
		}
		inSet := map[ID]bool{}
		for _, t := range r.Tasks {
			inSet[t.ID] = true
		}
		for _, t := range r.Tasks {
			if !inSet[t.Parent] && r.Project == nil { // the subtree root makes room among its siblings
				if _, err := tx.Exec(`UPDATE tasks SET position = position + 1 WHERE project = ? AND parent IS ? AND position >= ?`,
					t.Project, nullID(t.Parent), t.Position); err != nil {
					return false, err
				}
			}
			if err := insertTask(tx, t); err != nil {
				return false, err
			}
		}
		for _, n := range r.Notes {
			if _, err := tx.Exec(`INSERT INTO notes (id, project, title, created) VALUES (?, ?, ?, ?)`, n.ID, n.Project, n.Title, stamp(n.Created)); err != nil {
				return false, err
			}
		}
		for _, e := range r.DayOrder {
			if _, err := tx.Exec(`INSERT INTO day_order (date, task, position) VALUES (?, ?, ?)`, e.Date.String(), e.Task, e.Position); err != nil {
				return false, err
			}
		}
		for _, l := range r.AzLinks {
			if err := insertAzLink(tx, l); err != nil {
				return false, err
			}
		}
		return true, nil
	})
	if err != nil {
		return err
	}
	return s.moveFiles(r, false)
}

func insertTask(tx *sql.Tx, t Task) error {
	var prio any
	if t.Priority != NoPriority {
		prio = string(t.Priority)
	}
	_, err := tx.Exec(`INSERT INTO tasks (id, project, parent, position, sequential, title, status, priority, due, planned, estimate, tags, created)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.Project, nullID(t.Parent), t.Position, t.Sequential, t.Title, string(t.Status), prio,
		dateArg(t.Due), dateArg(t.Planned), intArg(t.Estimate), strings.Join(t.Tags, " "), stamp(t.Created))
	return err
}

// Reopen sets done or cancelled tasks back to open with a reopened event each.
func (s *Store) Reopen(ids []ID, now time.Time) error {
	return s.write(func(tx *sql.Tx) (bool, error) {
		changed := false
		for _, id := range ids {
			res, err := tx.Exec(`UPDATE tasks SET status = 'open' WHERE id = ? AND status IN ('done', 'cancelled')`, id)
			if err != nil {
				return false, err
			}
			if n, _ := res.RowsAffected(); n == 1 {
				changed = true
				if err := addEvent(tx, id, now, EvReopened, ""); err != nil {
					return false, err
				}
			}
		}
		return changed, nil
	})
}

// Place is where a task sits: its project, its parent ("" at the top) and its
// index among the siblings.
type Place struct {
	Project  ID
	Parent   ID
	Position int
}

// PlaceOf reads where a task sits now.
func (s *Store) PlaceOf(id ID) (Place, error) {
	t, _, err := s.Task(id)
	return Place{t.Project, t.Parent, t.Position}, err
}

// Move puts a task and its subtree at a new place. A change of project writes
// a moved event holding the old project's id.
func (s *Store) Move(id ID, to Place, now time.Time) error {
	return s.write(func(tx *sql.Tx) (bool, error) {
		ts, err := subtree(tx, id)
		if err != nil || len(ts) == 0 {
			return false, cmpErr(err, fmt.Errorf("task %s: %w", id, ErrNotFound))
		}
		var t Task
		inSub := map[ID]bool{}
		for _, x := range ts {
			inSub[x.ID] = true
			if x.ID == id {
				t = x
			}
		}
		if to.Parent != "" {
			if inSub[to.Parent] {
				return false, errors.New("a task cannot move under itself")
			}
			if err := tx.QueryRow(`SELECT project FROM tasks WHERE id = ?`, to.Parent).Scan(&to.Project); err != nil {
				return false, notFound(err, "task "+string(to.Parent))
			}
		}
		if to == (Place{t.Project, t.Parent, t.Position}) {
			return false, nil
		}
		// Close the gap in the old list, then make room in the new one.
		if _, err := tx.Exec(`UPDATE tasks SET position = position - 1 WHERE project = ? AND parent IS ? AND position > ? AND id != ?`,
			t.Project, nullID(t.Parent), t.Position, id); err != nil {
			return false, err
		}
		if _, err := tx.Exec(`UPDATE tasks SET position = position + 1 WHERE project = ? AND parent IS ? AND position >= ? AND id != ?`,
			to.Project, nullID(to.Parent), to.Position, id); err != nil {
			return false, err
		}
		if _, err := tx.Exec(`UPDATE tasks SET project = ?, parent = ?, position = ? WHERE id = ?`, to.Project, nullID(to.Parent), to.Position, id); err != nil {
			return false, err
		}
		if to.Project != t.Project {
			for _, x := range ts {
				if _, err := tx.Exec(`UPDATE tasks SET project = ? WHERE id = ?`, to.Project, x.ID); err != nil {
					return false, err
				}
			}
			if err := addEvent(tx, id, now, EvMoved, string(t.Project)); err != nil {
				return false, err
			}
		}
		return true, renumber(tx, to.Project, to.Parent)
	})
}

// MoveProject sets a project's position among the projects.
func (s *Store) MoveProject(id ID, position int) error {
	return s.write(func(tx *sql.Tx) (bool, error) {
		var old int
		if err := tx.QueryRow(`SELECT position FROM projects WHERE id = ?`, id).Scan(&old); err != nil {
			return false, notFound(err, "project "+string(id))
		}
		if old == position {
			return false, nil
		}
		if _, err := tx.Exec(`UPDATE projects SET position = -1 WHERE id = ?`, id); err != nil {
			return false, err
		}
		if err := renumberProjects(tx); err != nil {
			return false, err
		}
		if _, err := tx.Exec(`UPDATE projects SET position = position + 1 WHERE position >= ? AND id != ?`, position, id); err != nil {
			return false, err
		}
		if _, err := tx.Exec(`UPDATE projects SET position = ? WHERE id = ?`, position, id); err != nil {
			return false, err
		}
		return true, renumberProjects(tx)
	})
}

// UIGet reads a ui_state value. ui_state belongs to one machine, so it is
// written without rewriting tk.jsonl.
func (s *Store) UIGet(key string) (string, bool) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM ui_state WHERE key = ?`, key).Scan(&v)
	return v, err == nil
}

func (s *Store) UISet(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO ui_state (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// UIAll lists every ui_state key and value.
func (s *Store) UIAll() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT key, value FROM ui_state`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// DataVersion changes whenever another connection commits to the database.
func (s *Store) DataVersion() (int64, error) {
	var v int64
	err := s.db.QueryRow(`PRAGMA data_version`).Scan(&v)
	return v, err
}

// sortParentsFirst orders a subtree so each task follows its parent.
func sortParentsFirst(ts []Task) {
	depth := map[ID]int{}
	byID := map[ID]Task{}
	for _, t := range ts {
		byID[t.ID] = t
	}
	var d func(id ID) int
	d = func(id ID) int {
		if v, ok := depth[id]; ok {
			return v
		}
		t, ok := byID[id]
		if !ok || t.Parent == "" {
			return 0
		}
		depth[id] = d(t.Parent) + 1
		return depth[id]
	}
	sort.SliceStable(ts, func(i, j int) bool { return d(ts[i].ID) < d(ts[j].ID) })
}

// UIDel removes a ui_state key.
func (s *Store) UIDel(key string) error {
	_, err := s.db.Exec(`DELETE FROM ui_state WHERE key = ?`, key)
	return err
}

// EventsAfter reads events with seq above after, oldest first.
func (s *Store) EventsAfter(after int64) ([]Event, error) {
	rows, err := s.db.Query(`SELECT seq, task, at, kind, detail FROM events WHERE seq > ? ORDER BY seq`, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		var at, kind string
		if err := rows.Scan(&e.Seq, &e.Task, &at, &kind, &e.Detail); err != nil {
			return nil, err
		}
		if e.At, err = time.Parse(time.RFC3339, at); err != nil {
			return nil, err
		}
		e.Kind = EventKind(kind)
		out = append(out, e)
	}
	return out, rows.Err()
}

// LastSeq is the seq of the newest event, 0 when there is none.
func (s *Store) LastSeq() (int64, error) {
	var n int64
	err := s.db.QueryRow(`SELECT coalesce(max(seq), 0) FROM events`).Scan(&n)
	return n, err
}
