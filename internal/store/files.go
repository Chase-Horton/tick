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
