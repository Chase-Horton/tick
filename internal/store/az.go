package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// AzLink ties a task to an Azure Boards card. The Base fields hold the card as
// of the last sync, the base that tk az status compares both sides to.
type AzLink struct {
	Task      ID
	Org       string // organization URL, https://dev.azure.com/<org>
	Project   string
	Card      int
	URL       string // the card in the browser
	BaseRev   int
	BaseState string
	BaseTitle string
	SyncedAt  time.Time
	BaseDesc  string // hash of the card's description HTML, "" when empty
	BaseBody  string // hash of the task file's body, "" when empty
}

// ErrLinked means the task or the card already has a link.
var ErrLinked = errors.New("already linked")

const azCols = `task, org, project, card, url, base_rev, base_state, base_title, synced_at, base_desc, base_body`

func readAzLinks(q querier, where string, args ...any) ([]AzLink, error) {
	rows, err := q.Query(`SELECT `+azCols+` FROM az_links `+where+` ORDER BY card, org`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AzLink
	for rows.Next() {
		var l AzLink
		var task, at string
		if err := rows.Scan(&task, &l.Org, &l.Project, &l.Card, &l.URL, &l.BaseRev, &l.BaseState, &l.BaseTitle, &at, &l.BaseDesc, &l.BaseBody); err != nil {
			return nil, err
		}
		l.Task = ID(task)
		l.SyncedAt, _ = time.Parse(time.RFC3339, at)
		out = append(out, l)
	}
	return out, rows.Err()
}

func insertAzLink(tx *sql.Tx, l AzLink) error {
	var title string
	err := tx.QueryRow(`SELECT t.title FROM az_links a JOIN tasks t ON t.id = a.task WHERE a.org = ? AND a.card = ?`, l.Org, l.Card).Scan(&title)
	if err == nil {
		return fmt.Errorf("card #%d is linked to %q: %w", l.Card, title, ErrLinked)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var card int
	err = tx.QueryRow(`SELECT card FROM az_links WHERE task = ?`, l.Task).Scan(&card)
	if err == nil {
		return fmt.Errorf("that task is linked to card #%d: %w", card, ErrLinked)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	_, err = tx.Exec(`INSERT INTO az_links (`+azCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		l.Task, l.Org, l.Project, l.Card, l.URL, l.BaseRev, l.BaseState, l.BaseTitle, stamp(l.SyncedAt), l.BaseDesc, l.BaseBody)
	return err
}

// AzLinks lists every link by card number.
func (s *Store) AzLinks() ([]AzLink, error) { return readAzLinks(s.db, "") }

// AzLinkOf reads a task's link, and false when it has none.
func (s *Store) AzLinkOf(task ID) (AzLink, bool, error) {
	ls, err := readAzLinks(s.db, `WHERE task = ?`, task)
	if err != nil || len(ls) == 0 {
		return AzLink{}, false, err
	}
	return ls[0], true, nil
}

// LinkCard links an existing task to a card. A task links to one card and a
// card to one task; either already taken fails with ErrLinked.
func (s *Store) LinkCard(l AzLink) error {
	return s.write(func(tx *sql.Tx) (bool, error) {
		var n int
		if err := tx.QueryRow(`SELECT count(*) FROM tasks WHERE id = ?`, l.Task).Scan(&n); err != nil {
			return false, err
		}
		if n == 0 {
			return false, fmt.Errorf("task %s: %w", l.Task, ErrNotFound)
		}
		return true, insertAzLink(tx, l)
	})
}

// UnlinkCard removes a task's link and returns it.
func (s *Store) UnlinkCard(task ID) (AzLink, error) {
	var l AzLink
	err := s.write(func(tx *sql.Tx) (bool, error) {
		ls, err := readAzLinks(tx, `WHERE task = ?`, task)
		if err != nil || len(ls) == 0 {
			return false, cmpErr(err, fmt.Errorf("task %s has no card: %w", task, ErrNotFound))
		}
		l = ls[0]
		_, err = tx.Exec(`DELETE FROM az_links WHERE task = ?`, task)
		return true, err
	})
	return l, err
}

// SetAzBase records the card as it is after a sync. Only the base columns and
// synced_at change.
func (s *Store) SetAzBase(l AzLink) error {
	return s.write(func(tx *sql.Tx) (bool, error) {
		res, err := tx.Exec(`UPDATE az_links SET base_rev = ?, base_state = ?, base_title = ?, synced_at = ?, base_desc = ?, base_body = ? WHERE task = ?`,
			l.BaseRev, l.BaseState, l.BaseTitle, stamp(l.SyncedAt), l.BaseDesc, l.BaseBody, l.Task)
		if err != nil {
			return false, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return false, fmt.Errorf("task %s has no card: %w", l.Task, ErrNotFound)
		}
		return true, nil
	})
}

// azLinksOf reads the links of a set of tasks, for a delete to give back on undo.
func azLinksOf(tx *sql.Tx, ts []Task) ([]AzLink, error) {
	var out []AzLink
	for _, t := range ts {
		ls, err := readAzLinks(tx, `WHERE task = ?`, t.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, ls...)
	}
	return out, nil
}
