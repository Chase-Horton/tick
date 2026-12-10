package store

import (
	"database/sql"
	"errors"
	"sort"
	"time"
)

type Session struct {
	Task  ID
	Start time.Time
	End   *time.Time // nil while running
}

type Clock struct {
	Sessions []Session
	Running  *Session  // points into Sessions
	Last     ID        // task of the latest start, for resume
	LastAt   time.Time // time of the latest start or stop
}

// replay turns start and stop events, in seq order, into sessions. Start X
// while Y runs closes Y; a duplicate start and a stop while idle are ignored.
func replay(events []Event) Clock {
	var c Clock
	running := -1
	for _, e := range events {
		if e.At.After(c.LastAt) {
			c.LastAt = e.At
		}
		switch {
		case e.Kind == EvStart && running >= 0 && c.Sessions[running].Task == e.Task:
		case e.Kind == EvStart:
			if running >= 0 {
				at := e.At
				c.Sessions[running].End = &at
			}
			c.Sessions = append(c.Sessions, Session{Task: e.Task, Start: e.At})
			running = len(c.Sessions) - 1
			c.Last = e.Task
		case e.Kind == EvStop && running >= 0:
			at := e.At
			c.Sessions[running].End = &at
			running = -1
		}
	}
	if running >= 0 {
		c.Running = &c.Sessions[running]
	}
	return c
}

// after returns now, or the latest clock event when that is later. A process
// that read the time before waiting on the write lock must not write a
// session that ends before it starts.
func (c Clock) after(now time.Time) time.Time {
	if c.LastAt.After(now) {
		return c.LastAt
	}
	return now
}

// readClock replays every start and stop, for session history.
func readClock(q querier) (Clock, error) {
	return replayQuery(q, `SELECT seq, task, at, kind FROM events WHERE kind IN ('start','stop') ORDER BY seq`)
}

// readTimer replays only from the latest stop on: after any stop the timer is
// idle, so the tail gives the same Running, Last and LastAt as the whole
// history, while Sessions holds only the tail.
func readTimer(q querier) (Clock, error) {
	c, err := replayQuery(q, `SELECT seq, task, at, kind FROM events WHERE kind IN ('start','stop')
		AND seq >= coalesce((SELECT max(seq) FROM events WHERE kind = 'stop'), 0) ORDER BY seq`)
	if err != nil || c.Last != "" {
		return c, err
	}
	err = q.QueryRow(`SELECT task FROM events WHERE kind = 'start' ORDER BY seq DESC LIMIT 1`).Scan(&c.Last)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return c, err
}

// Timer reads the running session and the task resume would restart.
func (s *Store) Timer() (Clock, error) { return readTimer(s.db) }

func replayQuery(q querier, query string) (Clock, error) {
	rows, err := q.Query(query)
	if err != nil {
		return Clock{}, err
	}
	defer rows.Close()
	var events []Event
	for rows.Next() {
		var e Event
		var at string
		if err := rows.Scan(&e.Seq, &e.Task, &at, &e.Kind); err != nil {
			return Clock{}, err
		}
		if e.At, err = time.Parse(time.RFC3339, at); err != nil {
			return Clock{}, err
		}
		events = append(events, e)
	}
	return replay(events), rows.Err()
}

// Start runs the timer on id, stopping any other. It writes only the difference.
func (s *Store) Start(id ID, now time.Time) error {
	return s.write(func(tx *sql.Tx) (bool, error) {
		c, err := readTimer(tx)
		if err != nil {
			return false, err
		}
		return startTx(tx, c, id, now)
	})
}

func startTx(tx *sql.Tx, c Clock, id ID, now time.Time) (bool, error) {
	now = c.after(now)
	if c.Running != nil {
		if c.Running.Task == id {
			return false, nil
		}
		if err := addEvent(tx, c.Running.Task, now, EvStop, ""); err != nil {
			return false, err
		}
	}
	return true, addEvent(tx, id, now, EvStart, "")
}

// Stop ends the running session and returns it, or nil when idle.
func (s *Store) Stop(now time.Time) (*Session, error) {
	var stopped *Session
	err := s.write(func(tx *sql.Tx) (bool, error) {
		c, err := readTimer(tx)
		if err != nil || c.Running == nil {
			return false, err
		}
		now = c.after(now)
		stopped = c.Running
		stopped.End = &now
		return true, addEvent(tx, c.Running.Task, now, EvStop, "")
	})
	return stopped, err
}

// Resume restarts the last task and returns it, or "" when there is nothing to
// resume. Resuming while running changes nothing and returns the running task.
func (s *Store) Resume(now time.Time) (ID, error) {
	var id ID
	err := s.write(func(tx *sql.Tx) (bool, error) {
		c, err := readTimer(tx)
		if err != nil || c.Last == "" {
			return false, err
		}
		id = c.Last
		return startTx(tx, c, c.Last, now)
	})
	return id, err
}

// stopIfRunning writes a stop when the running task is in ids.
func stopIfRunning(tx *sql.Tx, ids map[ID]bool, now time.Time) (*Session, error) {
	c, err := readTimer(tx)
	if err != nil || c.Running == nil || !ids[c.Running.Task] {
		return nil, err
	}
	now = c.after(now)
	s := *c.Running
	s.End = &now
	return &s, addEvent(tx, s.Task, now, EvStop, "")
}

type By uint8

const (
	ByTask By = iota
	ByProject
	ByDay
)

type Row struct {
	Key string
	Dur time.Duration
}

// TimeReport sums sessions clipped to [from, to). owner maps a task to its
// project name; tasks it lacks count as "deleted". ByDay splits at local midnight.
func TimeReport(sessions []Session, owner map[ID]string, from, to time.Time, by By, now time.Time) []Row {
	totals := map[string]time.Duration{}
	for _, s := range sessions {
		start, end := s.Start, now
		if s.End != nil {
			end = *s.End
		}
		if start.Before(from) {
			start = from
		}
		if end.After(to) {
			end = to
		}
		for start.Before(end) {
			cut := end
			var key string
			switch by {
			case ByTask:
				key = string(s.Task)
			case ByProject:
				key = owner[s.Task]
				if key == "" {
					key = "deleted"
				}
			case ByDay:
				local := start.In(now.Location())
				y, m, d := local.Date()
				if midnight := time.Date(y, m, d+1, 0, 0, 0, 0, now.Location()); midnight.Before(cut) {
					cut = midnight
				}
				key = local.Format("2006-01-02")
			}
			totals[key] += cut.Sub(start)
			start = cut
		}
	}
	rows := make([]Row, 0, len(totals))
	for k, d := range totals {
		rows = append(rows, Row{k, d})
	}
	sort.Slice(rows, func(i, j int) bool {
		if by != ByDay && rows[i].Dur != rows[j].Dur {
			return rows[i].Dur > rows[j].Dur
		}
		return rows[i].Key < rows[j].Key
	})
	return rows
}
