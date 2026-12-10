package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/Chase-Horton/tick/internal/store"
)

// note writes a new project note in the editor. A file left as it was
// written, or blank, is deleted and leaves no row.
func (a *app) note(args []string) error {
	fs := flag.NewFlagSet("note", flag.ContinueOnError)
	project := fs.String("p", "", "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if *project == "" {
		*project = "inbox"
		if p, ok := a.linked(); ok {
			*project = p
		}
	}
	if !store.ValidProjectName(*project) {
		return fmt.Errorf("bad project name %q", *project)
	}
	title := strings.TrimSpace(strings.Join(pos, " "))
	id, err := a.st.NewNoteID()
	if err != nil {
		return err
	}
	path := a.st.NoteFile(id)
	start := []byte("# " + title + "\n\n")
	if err := os.WriteFile(path, start, 0o644); err != nil {
		return err
	}
	if err := a.openEditor(path); err != nil {
		os.Remove(path)
		return err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if bytes.Equal(b, start) || len(bytes.TrimSpace(bytes.TrimPrefix(bytes.TrimSpace(b), []byte("#")))) == 0 {
		os.Remove(path)
		fmt.Fprintln(a.out, "nothing written; no note kept")
		return nil
	}
	if title, err = a.st.NoteTitle(id); err != nil {
		return err
	}
	if title == "" {
		title = "untitled"
	}
	if _, err := a.st.AddNote(id, *project, title, a.now); err != nil {
		os.Remove(path)
		return err
	}
	fmt.Fprintf(a.out, "added note %s (%s)\n", title, *project)
	return nil
}

// notes lists notes, numbered, and opens the one whose number is typed.
func (a *app) notes(args []string) error {
	if len(args) > 1 {
		return errors.New("usage: tk notes [project]")
	}
	sn, err := a.st.Load()
	if err != nil {
		return err
	}
	var pid store.ID
	name := ""
	if len(args) == 1 {
		name = args[0]
	} else if p, ok := a.linked(); ok {
		name = p
	}
	if name != "" {
		p, ok := sn.ProjectNamed(name)
		if !ok {
			return fmt.Errorf("no project %q", name)
		}
		pid = p.ID
	}
	ns, err := a.st.Notes(pid)
	if err != nil {
		return err
	}
	if len(ns) == 0 {
		fmt.Fprintln(a.out, "no notes")
		return nil
	}
	names := map[store.ID]store.Project{}
	for _, p := range sn.Projects {
		names[p.ID] = p
	}
	for i, n := range ns {
		p := names[n.Project]
		fmt.Fprintf(a.out, "%3d  %s  %s  %s\n", i+1, n.Title,
			a.th.Fg(a.th.ProjectHue(p.Name, p.Position)).Render(p.Name), a.dim(n.Created.In(a.now.Location()).Format("Jan 2")))
	}
	if a.tty {
		fmt.Fprint(a.errw, "number: ")
	}
	line, _ := a.in.ReadString('\n')
	if strings.TrimSpace(line) == "" {
		return nil
	}
	k, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || k < 1 || k > len(ns) {
		return fmt.Errorf("pick a number from 1 to %d", len(ns))
	}
	n := ns[k-1]
	if err := a.openEditor(a.st.NoteFile(n.ID)); err != nil {
		return err
	}
	title, err := a.st.NoteTitle(n.ID)
	if err != nil || title == "" || title == n.Title {
		return err
	}
	if err := a.st.RenameNote(n.ID, title); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "renamed note %s to %s\n", n.Title, title)
	return nil
}

func (a *app) openEditor(path string) error {
	editor, err := editorCommand()
	if err != nil {
		return err
	}
	cmd := exec.Command(editor[0], append(editor[1:], path)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("editor: %w", err)
	}
	return nil
}
