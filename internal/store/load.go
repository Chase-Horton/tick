package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// Snapshot is everything a list or a lookup needs, read in one pass.
type Snapshot struct {
	Projects  []Project // by position
	Tasks     []Task
	Clock     Clock
	BlockedAt map[ID]time.Time // latest block event per task
	Reason    map[ID]string    // its detail, the block reason
	DoneAt    map[ID]time.Time // latest done event per task
	Az        map[ID]AzLink    // Azure Boards link per linked task
}

// Load reads every project and task.
func (s *Store) Load() (*Snapshot, error) {
	return s.read(func(q querier) (*Snapshot, error) { return load(q, "") })
}

// LoadProject reads one project and its tasks, for commands that act on one
// task. It leaves Clock empty.
func (s *Store) LoadProject(id ID) (*Snapshot, error) {
	return s.read(func(q querier) (*Snapshot, error) { return load(q, id) })
}

func (s *Store) read(fn func(q querier) (*Snapshot, error)) (*Snapshot, error) {
	tx, err := s.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	return fn(tx)
}

func load(q querier, project ID) (*Snapshot, error) {
	sn := &Snapshot{BlockedAt: map[ID]time.Time{}, Reason: map[ID]string{}, DoneAt: map[ID]time.Time{}, Az: map[ID]AzLink{}}
	var err error
	if sn.Projects, err = readProjects(q); err != nil {
		return nil, err
	}
	where, args := "", []any{}
	if project != "" {
		for _, p := range sn.Projects {
			if p.ID == project {
				sn.Projects = []Project{p}
			}
		}
		where, args = "WHERE project = ?", []any{project}
	}
	if sn.Tasks, err = readTasks(q, where, args...); err != nil {
		return nil, err
	}
	if project == "" {
		if sn.Clock, err = readClock(q); err != nil {
			return nil, err
		}
	}
	links, err := readAzLinks(q, "")
	if err != nil {
		return nil, err
	}
	for _, l := range links {
		sn.Az[l.Task] = l
	}
	// SQLite fills bare columns from the row holding max(seq).
	rows, err := q.Query(`SELECT task, kind, max(seq), at, detail FROM events WHERE kind IN ('block','done') GROUP BY task, kind`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, kind, at, detail string
		var seq int64
		if err := rows.Scan(&id, &kind, &seq, &at, &detail); err != nil {
			return nil, err
		}
		t, err := time.Parse(time.RFC3339, at)
		if err != nil {
			return nil, err
		}
		if EventKind(kind) == EvBlock {
			sn.BlockedAt[ID(id)], sn.Reason[ID(id)] = t, detail
		} else {
			sn.DoneAt[ID(id)] = t
		}
	}
	return sn, rows.Err()
}

// Hit is an open or blocked task found by title.
type Hit struct {
	ID, Project ID
	Title       string
	ProjectName string
}

// ActiveTasks lists open and blocked tasks with their project names, in project
// and sibling order, for title lookups.
func (s *Store) ActiveTasks() ([]Hit, error) {
	rows, err := s.db.Query(`SELECT t.id, t.project, t.title, p.name FROM tasks t JOIN projects p ON p.id = t.project
		WHERE t.status IN ('open', 'blocked') ORDER BY p.position, t.project, t.parent IS NOT NULL, t.parent, t.position`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hits []Hit
	for rows.Next() {
		var id, project, title, name string
		if err := rows.Scan(&id, &project, &title, &name); err != nil {
			return nil, err
		}
		hits = append(hits, Hit{ID(id), ID(project), title, name})
	}
	return hits, rows.Err()
}

// Task reads one task and its project name.
func (s *Store) Task(id ID) (Task, string, error) {
	ts, err := readTasks(s.db, `WHERE id = ?`, id)
	if err != nil || len(ts) == 0 {
		return Task{}, "", cmpErr(err, fmt.Errorf("task %s: %w", id, ErrNotFound))
	}
	var name string
	err = s.db.QueryRow(`SELECT name FROM projects WHERE id = ?`, ts[0].Project).Scan(&name)
	return ts[0], name, err
}

func cmpErr(err, otherwise error) error {
	if err != nil {
		return err
	}
	return otherwise
}

func readProjects(q querier) ([]Project, error) {
	rows, err := q.Query(`SELECT id, name, position FROM projects ORDER BY position, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ps []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Name, &p.Position); err != nil {
			return nil, err
		}
		ps = append(ps, p)
	}
	return ps, rows.Err()
}

const taskCols = `id, project, coalesce(parent, ''), position, sequential, title, status, coalesce(priority, ''), due, planned, estimate, tags, created`

func readTasks(q querier, where string, args ...any) ([]Task, error) {
	rows, err := q.Query(`SELECT `+taskCols+` FROM tasks `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ts []Task
	for rows.Next() {
		// Plain destinations: named types like *ID take database/sql's reflection path.
		var t Task
		var id, project, parent, status, priority, tags, created string
		var due, planned sql.NullString
		var estimate sql.NullInt64
		var position, sequential int64
		if err := rows.Scan(&id, &project, &parent, &position, &sequential, &t.Title, &status, &priority, &due, &planned, &estimate, &tags, &created); err != nil {
			return nil, err
		}
		t.ID, t.Project, t.Parent, t.Status, t.Priority = ID(id), ID(project), ID(parent), Status(status), Priority(priority)
		t.Position, t.Sequential = int(position), sequential != 0
		t.Due, t.Planned = dateOrNil(due), dateOrNil(planned)
		if estimate.Valid {
			m := int(estimate.Int64)
			t.Estimate = &m
		}
		t.Tags = strings.Fields(tags)
		t.Created, _ = time.Parse(time.RFC3339, created)
		ts = append(ts, t)
	}
	return ts, rows.Err()
}

func dateOrNil(s sql.NullString) *Date {
	if !s.Valid {
		return nil
	}
	t, err := time.Parse("2006-01-02", s.String)
	if err != nil {
		return nil
	}
	d := DateOf(t)
	return &d
}

func dateArg(d *Date) any {
	if d == nil {
		return nil
	}
	return d.String()
}

// Trees builds every project's tree in project order.
func (sn *Snapshot) Trees() []*ProjectTree {
	byProject := map[ID][]Task{}
	for _, t := range sn.Tasks {
		byProject[t.Project] = append(byProject[t.Project], t)
	}
	trees := make([]*ProjectTree, len(sn.Projects))
	for i, p := range sn.Projects {
		trees[i] = BuildTree(p, byProject[p.ID], sn.BlockedAt)
	}
	return trees
}

func (sn *Snapshot) Find(id ID) (Task, bool) {
	for _, t := range sn.Tasks {
		if t.ID == id {
			return t, true
		}
	}
	return Task{}, false
}

func (sn *Snapshot) ProjectNamed(name string) (Project, bool) {
	for _, p := range sn.Projects {
		if p.Name == name {
			return p, true
		}
	}
	return Project{}, false
}

// Owners maps each task to its project name, for time reports.
func (sn *Snapshot) Owners() map[ID]string {
	names := map[ID]string{}
	for _, p := range sn.Projects {
		names[p.ID] = p.Name
	}
	owner := map[ID]string{}
	for _, t := range sn.Tasks {
		owner[t.ID] = names[t.Project]
	}
	return owner
}
