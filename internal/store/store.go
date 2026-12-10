package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const schemaVersion = 5

// tasksTable is the tasks definition; the v2 migration rebuilds the table from
// it so a migrated database lists columns in the same order as a fresh one.
const tasksTable = `CREATE TABLE %s (
  id         TEXT PRIMARY KEY,
  project    TEXT NOT NULL REFERENCES projects(id),
  parent     TEXT REFERENCES tasks(id),
  position   INTEGER NOT NULL,
  sequential INTEGER NOT NULL DEFAULT 0,
  title      TEXT NOT NULL,
  status     TEXT NOT NULL CHECK (status IN ('open','done','cancelled','blocked')),
  priority   TEXT CHECK (priority IN ('h','m','l')),
  due        TEXT,
  planned    TEXT,
  estimate   INTEGER,
  tags       TEXT NOT NULL DEFAULT '',
  created    TEXT NOT NULL
);
`

// eventsTable is the events definition; the v5 migration rebuilds the table
// from it to add the cancelled kind.
const eventsTable = `CREATE TABLE %s (
  seq    INTEGER PRIMARY KEY,
  task   TEXT NOT NULL,
  at     TEXT NOT NULL,
  kind   TEXT NOT NULL CHECK (kind IN ('created','renamed','moved','start','stop',
                                       'block','unblock','done','cancelled','reopened')),
  detail TEXT NOT NULL DEFAULT ''
);
`

var schema = `
CREATE TABLE projects (
  id       TEXT PRIMARY KEY,
  name     TEXT NOT NULL UNIQUE,
  position INTEGER NOT NULL
);
` + fmt.Sprintf(tasksTable, "tasks") + `
CREATE TABLE notes (
  id      TEXT PRIMARY KEY,
  project TEXT NOT NULL REFERENCES projects(id),
  title   TEXT NOT NULL,
  created TEXT NOT NULL
);
` + fmt.Sprintf(eventsTable, "events") + `CREATE INDEX events_kind ON events (kind, seq);
CREATE TABLE day_order (
  date     TEXT NOT NULL,
  task     TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
  position INTEGER NOT NULL,
  PRIMARY KEY (date, task)
);
CREATE TABLE ui_state (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
` + azLinksTable

// azLinksTable links a task to an Azure Boards card, with both sides as of
// the last sync: the base that tk az status compares each side to. base_desc
// and base_body hash the card's description and the task file's body, ""
// when empty. The columns are in the order the v5 migration leaves them.
const azLinksTable = `CREATE TABLE az_links (
  task       TEXT PRIMARY KEY REFERENCES tasks(id),
  org        TEXT NOT NULL,
  project    TEXT NOT NULL,
  card       INTEGER NOT NULL,
  url        TEXT NOT NULL,
  base_rev   INTEGER NOT NULL,
  base_state TEXT NOT NULL,
  base_title TEXT NOT NULL,
  synced_at  TEXT NOT NULL,
  base_desc  TEXT NOT NULL DEFAULT '',
  base_body  TEXT NOT NULL DEFAULT '',
  UNIQUE (org, card)
);
`

// migrations[v] takes a database at user_version v to v+1. A new database
// gets the full schema instead.
var migrations = map[int]string{
	1: fmt.Sprintf(tasksTable, "tasks_v2") + `
INSERT INTO tasks_v2 (id, project, parent, position, sequential, title, status, priority, due, planned, tags, created)
  SELECT id, project, parent, position, sequential, title, status, priority, due, planned, tags, created FROM tasks;
DROP TABLE tasks;
ALTER TABLE tasks_v2 RENAME TO tasks;
`,
	// The order of each day's plan, for the Windows app's day views.
	2: `CREATE TABLE day_order (
  date     TEXT NOT NULL,
  task     TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
  position INTEGER NOT NULL,
  PRIMARY KEY (date, task)
);
`,
	// Azure Boards links, phase 13, as schema 4 shipped them.
	3: `CREATE TABLE az_links (
  task        TEXT PRIMARY KEY REFERENCES tasks(id),
  org         TEXT NOT NULL,
  project     TEXT NOT NULL,
  card        INTEGER NOT NULL,
  url         TEXT NOT NULL,
  base_rev    INTEGER NOT NULL,
  base_state  TEXT NOT NULL,
  base_title  TEXT NOT NULL,
  base_pushed INTEGER NOT NULL DEFAULT 0,
  synced_at   TEXT NOT NULL,
  UNIQUE (org, card)
);
`,
	// Azure sync of descriptions instead of logged time, and the cancelled
	// event. A link from schema 4 starts with both texts as empty, so its
	// first sync pulls into an empty body, pushes over an empty description,
	// and calls two different texts a conflict.
	4: fmt.Sprintf(eventsTable, "events_v5") + `
INSERT INTO events_v5 (seq, task, at, kind, detail) SELECT seq, task, at, kind, detail FROM events;
DROP TABLE events;
ALTER TABLE events_v5 RENAME TO events;
CREATE INDEX events_kind ON events (kind, seq);
ALTER TABLE az_links DROP COLUMN base_pushed;
ALTER TABLE az_links ADD COLUMN base_desc TEXT NOT NULL DEFAULT '';
ALTER TABLE az_links ADD COLUMN base_body TEXT NOT NULL DEFAULT '';
`,
}

// exported lists the tables tk.jsonl holds, in file order, with their sort key.
// ui_state stays out: it belongs to one machine.
var exported = []struct{ table, key string }{
	{"projects", "id"},
	{"tasks", "id"},
	{"notes", "id"},
	{"day_order", "date, position"},
	{"az_links", "task"},
	{"events", "seq"},
}

type Store struct {
	Dir string
	db  *sql.DB
}

func dbPath(dir string) string    { return filepath.Join(dir, "tk.db") }
func jsonlPath(dir string) string { return filepath.Join(dir, "tk.jsonl") }

// Open creates the data folder and schema on first use.
func Open(dir string) (*Store, error) {
	for _, sub := range []string{"tasks", "notes"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return nil, err
		}
	}
	return openDB(dir, dbPath(dir))
}

func openDB(dir, path string) (*Store, error) {
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "synchronous(NORMAL)") // WAL: commits skip fsync; a crash loses at most the last commit
	q.Set("_txlock", "immediate")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{Dir: dir, db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	var v int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	if v == schemaVersion {
		return nil
	}
	// A table rebuild must run with foreign keys off, and the pragma is a no-op
	// inside a transaction. The pool holds one connection, so this sticks.
	if _, err := s.db.Exec("PRAGMA foreign_keys = OFF"); err != nil {
		return err
	}
	defer s.db.Exec("PRAGMA foreign_keys = ON")
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := tx.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	if v > schemaVersion {
		return fmt.Errorf("tk.db has schema version %d, this tk knows %d", v, schemaVersion)
	}
	fresh := v == 0
	if fresh {
		if _, err := tx.Exec(schema); err != nil {
			return err
		}
		v = schemaVersion
	}
	for ; v < schemaVersion; v++ {
		if _, err := tx.Exec(migrations[v]); err != nil {
			return fmt.Errorf("migrate to schema %d: %w", v+1, err)
		}
	}
	var bad int
	if err := tx.QueryRow("SELECT count(*) FROM pragma_foreign_key_check").Scan(&bad); err != nil || bad > 0 {
		return cmpErr(err, fmt.Errorf("migration left %d broken references", bad))
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", schemaVersion)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if fresh {
		return nil
	}
	// tk.jsonl still has the old columns, which tk restore would refuse.
	return s.export()
}

// write runs fn in one BEGIN IMMEDIATE transaction, so concurrent processes
// serialize on SQLite's lock, then rewrites tk.jsonl. fn reports whether it changed anything.
func (s *Store) write(fn func(tx *sql.Tx) (changed bool, err error)) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	changed, err := fn(tx)
	if err != nil || !changed {
		tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.export()
}

// export rewrites tk.jsonl while holding the write lock, so a slower process
// can never rename a stale copy over a newer one.
func (s *Store) export() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	b, err := dump(tx)
	if err != nil {
		return err
	}
	if err := writeAtomic(jsonlPath(s.Dir), b); err != nil {
		return err
	}
	return tx.Commit()
}

// Export returns the tk.jsonl bytes for the database as it is now.
func (s *Store) Export() ([]byte, error) {
	tx, err := s.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	return dump(tx)
}

type querier interface {
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

// dump writes one JSON object per row: {"table":...} then columns in schema
// order with nulls left out, rows sorted by primary key.
func dump(q querier) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	for _, t := range exported {
		rows, err := q.Query("SELECT * FROM " + t.table + " ORDER BY " + t.key)
		if err != nil {
			return nil, err
		}
		cols, err := rows.Columns()
		if err != nil {
			rows.Close()
			return nil, err
		}
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		for rows.Next() {
			if err := rows.Scan(ptrs...); err != nil {
				rows.Close()
				return nil, err
			}
			buf.WriteString(`{"table":"` + t.table + `"`)
			for i, c := range cols {
				if vals[i] == nil {
					continue
				}
				buf.WriteString(`,"` + c + `":`)
				if err := appendJSON(&buf, enc, vals[i]); err != nil {
					rows.Close()
					return nil, err
				}
			}
			buf.WriteString("}\n")
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

// appendJSON writes a column value. Integers and plain strings take a fast
// path; anything that needs escaping goes through encoding/json.
func appendJSON(buf *bytes.Buffer, enc *json.Encoder, v any) error {
	switch v := v.(type) {
	case int64:
		buf.WriteString(strconv.FormatInt(v, 10))
		return nil
	case string:
		if plainJSON(v) {
			buf.WriteByte('"')
			buf.WriteString(v)
			buf.WriteByte('"')
			return nil
		}
	}
	if err := enc.Encode(v); err != nil {
		return err
	}
	buf.Truncate(buf.Len() - 1) // Encode ends each value with a newline
	return nil
}

// plainJSON reports whether s is printable ASCII with nothing to escape.
func plainJSON(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 || c >= 0x7f || c == '"' || c == '\\' {
			return false
		}
	}
	return true
}

// ErrRestoreMismatch means tk.jsonl did not survive a rebuild unchanged.
var ErrRestoreMismatch = errors.New("rebuilt database exports different bytes than tk.jsonl")

// Restore moves tk.db to tk.db.bak and rebuilds it from tk.jsonl. If the new
// database does not export the same bytes, the backup goes back.
func Restore(dir string) error {
	src, err := os.ReadFile(jsonlPath(dir))
	if err != nil {
		return err
	}
	db, bak := dbPath(dir), dbPath(dir)+".bak"
	for _, ext := range []string{"", "-wal", "-shm"} {
		if err := os.Rename(db+ext, bak+ext); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	err = rebuild(dir, src)
	if err == nil {
		return nil
	}
	for _, ext := range []string{"", "-wal", "-shm"} {
		os.Remove(db + ext)
		os.Rename(bak+ext, db+ext)
	}
	return err
}

func rebuild(dir string, src []byte) error {
	s, err := Open(dir)
	if err != nil {
		return err
	}
	defer s.Close()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("PRAGMA defer_foreign_keys = ON"); err != nil {
		return err
	}
	for n, line := range bytes.Split(bytes.TrimSuffix(src, []byte("\n")), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		if err := insertRow(tx, line); err != nil {
			return fmt.Errorf("tk.jsonl line %d: %w", n+1, err)
		}
	}
	got, err := dump(tx)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, src) {
		return ErrRestoreMismatch
	}
	return tx.Commit()
}

func insertRow(tx *sql.Tx, line []byte) error {
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.UseNumber()
	var row map[string]any
	if err := dec.Decode(&row); err != nil {
		return err
	}
	table, _ := row["table"].(string)
	known := false
	for _, t := range exported {
		known = known || t.table == table
	}
	if !known {
		return fmt.Errorf("unknown table %q", table)
	}
	delete(row, "table")
	var cols, marks []string
	var args []any
	for c, v := range row {
		if strings.ContainsFunc(c, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r == '_') }) {
			return fmt.Errorf("bad column %q", c)
		}
		if n, ok := v.(json.Number); ok {
			i, err := n.Int64()
			if err != nil {
				return err
			}
			v = i
		}
		cols, marks, args = append(cols, c), append(marks, "?"), append(args, v)
	}
	_, err := tx.Exec("INSERT INTO "+table+" ("+strings.Join(cols, ",")+") VALUES ("+strings.Join(marks, ",")+")", args...)
	return err
}

func writeAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func newID(tx *sql.Tx) (ID, error) {
	const digits = "0123456789abcdefghijklmnopqrstuvwxyz"
	for {
		var b [4]byte
		for i := range b {
			b[i] = digits[rand.IntN(len(digits))]
		}
		var n int
		err := tx.QueryRow(`SELECT (SELECT count(*) FROM projects WHERE id = ?1) + (SELECT count(*) FROM tasks WHERE id = ?1) + (SELECT count(*) FROM notes WHERE id = ?1)`, string(b[:])).Scan(&n)
		if err != nil {
			return "", err
		}
		if n == 0 {
			return ID(b[:]), nil
		}
	}
}

func stamp(t time.Time) string { return t.Format(time.RFC3339) }

func addEvent(tx *sql.Tx, task ID, at time.Time, kind EventKind, detail string) error {
	_, err := tx.Exec(`INSERT INTO events (task, at, kind, detail) VALUES (?, ?, ?, ?)`, task, stamp(at), kind, detail)
	return err
}
