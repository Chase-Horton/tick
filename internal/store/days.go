package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// DayEntry places a task in one day's plan.
type DayEntry struct {
	Date     Date
	Task     ID
	Position int
}

// DayOrder reads the saved order of each day from from to to, inclusive.
func (s *Store) DayOrder(from, to Date) (map[Date][]ID, error) {
	rows, err := s.db.Query(`SELECT date, task FROM day_order WHERE date >= ? AND date <= ? ORDER BY date, position`, from.String(), to.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[Date][]ID{}
	for rows.Next() {
		var d string
		var id ID
		if err := rows.Scan(&d, &id); err != nil {
			return nil, err
		}
		date, ok := ParseDate(d, Date{})
		if !ok {
			return nil, fmt.Errorf("day_order: bad date %q", d)
		}
		out[date] = append(out[date], id)
	}
	return out, rows.Err()
}

// SetDayOrder replaces one day's order. Unknown ids are an error.
func (s *Store) SetDayOrder(date Date, ids []ID) error {
	return s.write(func(tx *sql.Tx) (bool, error) {
		if _, err := tx.Exec(`DELETE FROM day_order WHERE date = ?`, date.String()); err != nil {
			return false, err
		}
		seen := map[ID]bool{}
		for i, id := range ids {
			if seen[id] {
				continue
			}
			seen[id] = true
			if _, err := tx.Exec(`INSERT INTO day_order (date, task, position) VALUES (?, ?, ?)`, date.String(), id, i); err != nil {
				if strings.Contains(err.Error(), "FOREIGN KEY") {
					return false, fmt.Errorf("task %s: %w", id, ErrNotFound)
				}
				return false, err
			}
		}
		return true, nil
	})
}

// dayEntries reads the day plan entries of ts before a delete cascades them away.
func dayEntries(tx *sql.Tx, ts []Task) ([]DayEntry, error) {
	var out []DayEntry
	for _, t := range ts {
		rows, err := tx.Query(`SELECT date, position FROM day_order WHERE task = ? ORDER BY date`, t.ID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var d string
			e := DayEntry{Task: t.ID}
			if err := rows.Scan(&d, &e.Position); err != nil {
				rows.Close()
				return nil, err
			}
			date, ok := ParseDate(d, Date{})
			if !ok {
				rows.Close()
				return nil, errors.New("day_order: bad date " + d)
			}
			e.Date = date
			out = append(out, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// AddToken reads one word of `tk add` text: !h, due:<date>, @<date>,
// est:<duration> and #tag set fields; any other word joins the title.
func AddToken(nt *NewTask, f string, today Date, words *[]string) error {
	date := func(s, tok string) (*Date, error) {
		d, ok := ParseDate(s, today)
		if !ok {
			return nil, fmt.Errorf("bad date %q, want YYYY-MM-DD, today, tomorrow, a weekday or +Nd", tok)
		}
		return &d, nil
	}
	var err error
	switch {
	case strings.HasPrefix(f, "!") && len(f) == 2:
		p, ok := ParsePriority(f[1:])
		if !ok {
			return fmt.Errorf("bad priority %q, want !h, !m or !l", f)
		}
		nt.Priority = p
	case strings.HasPrefix(f, "due:"):
		nt.Due, err = date(f[4:], f)
	case strings.HasPrefix(f, "est:"):
		m, ok := ParseEstimate(f[4:])
		if !ok {
			return fmt.Errorf("bad estimate %q, want est:90m, est:1h30 or est:2h", f)
		}
		nt.Estimate = &m
	case strings.HasPrefix(f, "@") && len(f) > 1:
		nt.Planned, err = date(f[1:], f)
	case strings.HasPrefix(f, "#"):
		if len(f) == 1 {
			return errors.New("empty #tag")
		}
		nt.Tags = append(nt.Tags, f[1:])
	default:
		*words = append(*words, f)
	}
	return err
}
