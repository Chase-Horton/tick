package store

import (
	"bufio"
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func (s *Store) TaskFile(id ID) string { return filepath.Join(s.Dir, "tasks", string(id)+".md") }

func (s *Store) trashFile(id ID) string { return filepath.Join(s.Dir, "trash", string(id)+".md") }

func taskFileBody(title, description string) []byte {
	b := "# " + title + "\n"
	if description = strings.TrimSpace(description); description != "" {
		b += "\n" + description + "\n"
	}
	return []byte(b)
}

// EnsureTaskFile recreates a missing task file with its heading.
func (s *Store) EnsureTaskFile(t Task) error {
	_, err := os.Stat(s.TaskFile(t.ID))
	if errors.Is(err, fs.ErrNotExist) {
		return os.WriteFile(s.TaskFile(t.ID), taskFileBody(t.Title, ""), 0o644)
	}
	return err
}

// FileTitle returns the text of the first "# " line, and false when there is none.
func (s *Store) FileTitle(id ID) (string, bool, error) {
	b, err := os.ReadFile(s.TaskFile(id))
	if err != nil {
		return "", false, err
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		if title, ok := strings.CutPrefix(strings.TrimRight(sc.Text(), "\r"), "# "); ok {
			return strings.TrimSpace(title), true, nil
		}
	}
	return "", false, sc.Err()
}

// rewriteHeading replaces only the first "# " line, keeping every other byte.
func (s *Store) rewriteHeading(id ID, title string) error {
	path := s.TaskFile(id)
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return os.WriteFile(path, taskFileBody(title, ""), 0o644)
	}
	if err != nil {
		return err
	}
	start := 0
	for start < len(b) {
		end := bytes.IndexByte(b[start:], '\n')
		if end < 0 {
			end = len(b)
		} else {
			end += start
		}
		if bytes.HasPrefix(b[start:end], []byte("# ")) {
			line := b[start:end]
			cr := bytes.HasSuffix(line, []byte("\r"))
			repl := "# " + title
			if cr {
				repl += "\r"
			}
			out := append(append(append([]byte{}, b[:start]...), repl...), b[end:]...)
			return writeAtomic(path, out)
		}
		start = end + 1
	}
	return writeAtomic(path, append([]byte("# "+title+"\n"), b...))
}

// HasText reports whether the task's file has non-blank text below its first
// heading. A file no longer than its heading line is skipped without a read.
func (s *Store) HasText(t Task) bool {
	path := s.TaskFile(t.ID)
	st, err := os.Stat(path)
	if err != nil || st.Size() <= int64(len("# "+t.Title)+2) {
		return false
	}
	b, err := os.ReadFile(path)
	return err == nil && textBelowHeading(b)
}

func textBelowHeading(b []byte) bool {
	seen := false
	for line := range bytes.Lines(b) {
		line = bytes.TrimSpace(line)
		if !seen && bytes.HasPrefix(line, []byte("# ")) {
			seen = true
			continue
		}
		if len(line) > 0 {
			return true
		}
	}
	return false
}

// splitHeading cuts a task file after its first "# " line: head holds that
// line and everything above it, body the rest. A file with no heading is all
// body.
func splitHeading(b []byte) (head, body []byte) {
	for start := 0; start < len(b); {
		end := bytes.IndexByte(b[start:], '\n')
		if end < 0 {
			end = len(b)
		} else {
			end += start + 1
		}
		if bytes.HasPrefix(b[start:end], []byte("# ")) {
			return b[:end], b[end:]
		}
		start = end
	}
	return nil, b
}

// Body is the task file's text below its first "# " line, "" when the file
// is missing.
func (s *Store) Body(id ID) (string, error) {
	b, err := os.ReadFile(s.TaskFile(id))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	_, body := splitHeading(b)
	return string(body), err
}

// SetBody replaces the text below the task file's first "# " line, keeping
// that line and everything above it.
func (s *Store) SetBody(id ID, body string) error {
	path := s.TaskFile(id)
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	head, _ := splitHeading(b)
	if head == nil {
		t, _, err := s.Task(id)
		if err != nil {
			return err
		}
		head = []byte("# " + t.Title + "\n")
	}
	if !bytes.HasSuffix(head, []byte("\n")) {
		head = append(head, '\n')
	}
	out := append([]byte{}, head...)
	if body = strings.TrimSpace(body); body != "" {
		out = append(append(append(out, '\n'), body...), '\n')
	}
	return writeAtomic(path, out)
}
