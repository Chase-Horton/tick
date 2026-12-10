package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Chase-Horton/tick/internal/form"
	"github.com/Chase-Horton/tick/internal/store"
)

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		// One column spare: Bubble Tea cuts lines by grapheme width, which
		// counts ☰ as two cells, so a full-width line would lose its last cell.
		m.w, m.h = msg.Width-1, msg.Height
		return m, nil
	case tick:
		// Another shell's write bumps data_version; the clock moves the running timer.
		if v, err := m.st.DataVersion(); err == nil && v != m.version {
			if err := m.reload(); err != nil {
				m.fail(err)
			}
		} else if m.d.Running != "" {
			m.rebuild()
		}
		return m, every()
	case editorDone:
		m.afterEdit(msg)
		return m, nil
	case noteWritten:
		m.afterNote(msg)
		return m, nil
	case tea.KeyMsg:
		return m, m.key(msg)
	}
	return m, nil
}

func (m *Model) key(k tea.KeyMsg) tea.Cmd {
	key := k.String()
	switch {
	case key == "ctrl+c":
		return tea.Quit
	case m.help:
		m.help = false
		return nil
	case m.form != nil:
		f, cmd := m.form.Update(k)
		m.form = &f
		if r, cancelled := f.Done(); r != nil || cancelled {
			m.form = nil
			if r != nil {
				m.formOK(m, *r)
			}
		}
		return cmd
	case m.confirm != nil:
		c := m.confirm
		m.confirm = nil
		if key == "y" {
			c.yes(m)
		} else {
			m.say("nothing changed")
		}
		return nil
	case m.in != nil:
		return m.inputKey(k)
	}
	m.msg = ""
	if p := m.pending; p != "" {
		m.pending = ""
		switch p + key {
		case "dd":
			if m.focus == paneProjects {
				m.deleteProject()
			} else {
				m.deleteRow()
			}
			return nil
		case "gg":
			m.moveCursor(0)
			return nil
		case "gx":
			m.openCard()
			return nil
		}
	}
	switch key {
	case "q":
		return tea.Quit
	case "?":
		m.help = true
	case "d", "g":
		m.pending = key
	case "\\":
		m.showProjects, m.showPreview = !m.showProjects, m.showProjects
		if !m.showProjects {
			m.focus = paneTree
		}
	case "p":
		m.showPreview = !m.showPreview
	case "ctrl+d":
		m.scroll += m.h / 2
	case "ctrl+u":
		m.scroll = max(0, m.scroll-m.h/2)
	case "u":
		m.undo()
	case "E":
		if m.d.Running == "" {
			m.say("no timer is running")
			return nil
		}
		return m.edit(m.d.Running, false)
	}
	if m.focus == paneProjects {
		return m.projectKey(key)
	}
	return m.treeKey(key)
}

func (m *Model) projectKey(key string) tea.Cmd {
	i := m.projIndex()
	switch key {
	case "j", "down":
		m.selectProject(i + 1)
	case "k", "up":
		m.selectProject(i - 1)
	case "G":
		m.selectProject(len(m.d.Trees) - 1)
	case "l", "enter", "right":
		m.focus = paneTree
	case "o":
		m.prompt(inStatus, "new project: ", "", func(m *Model, name string) {
			m.do("added project "+name, func() (func() error, error) {
				p, err := m.st.AddProject(name)
				m.proj = p.ID
				return func() error { _, err := m.st.RemoveProject(name); return err }, err
			})
		})
	case "c":
		pt := m.tree()
		if pt == nil {
			return nil
		}
		old := pt.Name
		m.prompt(inStatus, "rename project: ", old, func(m *Model, name string) {
			m.do("renamed project "+old+" to "+name, func() (func() error, error) {
				return func() error { return m.st.RenameProject(name, old) }, m.st.RenameProject(old, name)
			})
		})
	case "J", "K":
		pt := m.tree()
		if pt == nil {
			return nil
		}
		to := pt.Position + map[string]int{"J": 1, "K": -1}[key]
		if to < 0 || to >= len(m.d.Trees) {
			return nil
		}
		old := pt.Position
		m.do("moved project "+pt.Name, func() (func() error, error) {
			return func() error { return m.st.MoveProject(pt.ID, old) }, m.st.MoveProject(pt.ID, to)
		})
	}
	return nil
}

func (m *Model) treeKey(key string) tea.Cmd {
	n := m.node()
	switch key {
	case "j", "down":
		m.moveCursor(m.cur + 1)
	case "k", "up":
		m.moveCursor(m.cur - 1)
	case "G":
		m.moveCursor(len(m.rows) - 1)
	case "h", "left":
		m.showProjects, m.focus = true, paneProjects
	case "tab":
		m.notesMode = !m.notesMode
		m.cur = 0
		m.flatten()
	case "/":
		m.prompt(inStatus, "/", m.search, func(m *Model, q string) {
			m.search = q
			m.findNext(1)
		})
	case "N":
		m.findNext(-1)
	case "esc":
		m.search = ""
	case "e":
		if r := m.selected(); r != nil {
			return m.edit(r.id(), r.note != nil)
		}
	}
	if m.notesMode {
		return m.notesKey(key)
	}
	switch key {
	case "n":
		if m.search != "" {
			m.findNext(1)
			return nil
		}
		m.openAddForm()
	case "o":
		if m.tree() == nil {
			m.say("no project yet: h then o adds one")
			return nil
		}
		m.prompt(inBelow, "", "", func(m *Model, title string) { m.addTask(title, false) })
	}
	if n == nil {
		return nil
	}
	switch key {
	case "a":
		m.folded[n.ID] = false
		m.prompt(inChild, "", "", func(m *Model, title string) { m.addTask(title, true) })
	case "c":
		old := n.Title
		m.prompt(inReplace, "", old, func(m *Model, title string) {
			id := n.ID
			m.do("renamed "+old+" to "+title, func() (func() error, error) {
				return func() error { return m.st.Rename(id, old, m.opt.Now()) }, m.st.Rename(id, title, m.opt.Now())
			})
		})
	case "i":
		m.openEditForm(n)
	case "x":
		m.toggleDone(n)
	case "s":
		m.startStop(n)
	case "b":
		m.blockToggle(n)
	case "=":
		id := n.ID
		what := map[bool]string{true: "sequence on: ", false: "sequence off: "}[!n.Sequential] + n.Title
		m.do(what, func() (func() error, error) {
			_, err := m.st.ToggleSequential(id)
			return func() error { _, err := m.st.ToggleSequential(id); return err }, err
		})
	case "f":
		if len(n.Children) == 0 {
			if p := m.d.Parent(n); p != nil {
				m.folded[p.ID] = true
				m.cursor[m.proj] = p.ID
			}
		} else {
			m.folded[n.ID] = !m.folded[n.ID]
		}
		m.flatten()
	case "J", "K", ">", "<":
		m.moveTask(n, key)
	case "m":
		m.prompt(inStatus, "move to project: ", "", func(m *Model, name string) { m.moveToProject(n, name) })
		m.in.ti.ShowSuggestions = true
		m.in.ti.SetSuggestions(m.projectNames())
	}
	return nil
}

func (m *Model) notesKey(key string) tea.Cmd {
	switch key {
	case "o", "n":
		if m.tree() == nil {
			return nil
		}
		return m.newNote()
	}
	return nil
}

func (m *Model) prompt(kind inputKind, label, value string, done func(m *Model, text string)) {
	ti := textinput.New()
	ti.Prompt = ""
	ti.Cursor.SetMode(cursor.CursorStatic)
	ti.CompletionStyle = lipgloss.NewStyle().Foreground(m.th.Lip(m.th.Dim))
	ti.SetValue(value)
	ti.Focus()
	m.in = &input{kind: kind, prompt: label, ti: ti, done: done}
}

func (m *Model) inputKey(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "esc":
		m.in = nil
		return nil
	case "enter":
		in := m.in
		m.in = nil
		if text := strings.TrimSpace(in.ti.Value()); text != "" || in.kind == inStatus && in.prompt == "/" {
			in.done(m, text)
		}
		return nil
	}
	var cmd tea.Cmd
	m.in.ti, cmd = m.in.ti.Update(k)
	return cmd
}

func (m *Model) findNext(dir int) {
	if m.search == "" {
		return
	}
	q := strings.ToLower(m.search)
	for step := 1; step <= len(m.rows); step++ {
		i := ((m.cur+dir*step)%len(m.rows) + len(m.rows)) % len(m.rows)
		r := m.rows[i]
		title := ""
		if r.n != nil {
			title = r.n.Title
		} else {
			title = r.note.Title
		}
		if strings.Contains(strings.ToLower(title), q) {
			m.moveCursor(i)
			return
		}
	}
	m.say("no match for " + m.search)
}

// addTask creates a task under the cursor (o) or as its last child (a).
func (m *Model) addTask(title string, child bool) {
	nt := store.NewTask{Title: title, Project: m.tree().Name}
	if n := m.node(); n != nil {
		if child {
			nt.Parent = n.ID
		} else {
			nt.Parent = n.Parent
			at := n.Position + 1
			nt.At = &at
		}
	}
	var id store.ID
	m.do("added "+title, func() (func() error, error) {
		t, err := m.st.Add(nt, m.opt.Now())
		id = t.ID
		return func() error { _, err := m.st.Delete(id, m.opt.Now()); return err }, err
	})
	m.cursor[m.proj] = id
	m.flatten()
}

func (m *Model) deleteRow() {
	r := m.selected()
	switch {
	case r == nil:
	case r.note != nil:
		note := *r.note
		m.do("deleted note "+note.Title, func() (func() error, error) {
			return func() error { return m.st.Reinsert(store.Removed{Notes: []store.Note{note}}) }, m.st.RemoveNote(note.ID)
		})
	default:
		id, title := r.n.ID, r.n.Title
		m.do("deleted "+title, func() (func() error, error) {
			removed, err := m.st.Delete(id, m.opt.Now())
			return func() error { return m.st.Reinsert(removed) }, err
		})
	}
}

func (m *Model) deleteProject() {
	pt := m.tree()
	if pt == nil {
		return
	}
	open := 0
	store.Walk(pt.Roots, func(n *store.Node, _ int) bool {
		if n.Status.Active() {
			open++
		}
		return true
	})
	del := func(m *Model) {
		i := m.projIndex()
		m.do("deleted project "+pt.Name, func() (func() error, error) {
			removed, err := m.st.RemoveProject(pt.Name)
			return func() error { return m.st.Reinsert(removed) }, err
		})
		m.selectProject(min(i, len(m.d.Trees)-1))
	}
	if open == 0 {
		del(m)
		return
	}
	m.confirm = &confirm{fmt.Sprintf("delete project %s with %d open tasks? y/n", pt.Name, open), del}
}

func (m *Model) toggleDone(n *store.Node) {
	id, title := n.ID, n.Title
	if n.Status.Active() {
		m.do("done "+title, func() (func() error, error) {
			_, ids, err := m.st.Complete(id, m.opt.Now())
			return func() error { return m.st.Reopen(ids, m.opt.Now()) }, err
		})
		return
	}
	m.do("reopened "+title, func() (func() error, error) {
		return func() error { _, _, err := m.st.Complete(id, m.opt.Now()); return err }, m.st.Reopen([]store.ID{id}, m.opt.Now())
	})
}

// startStop stops the timer on the running task, or starts it: a sequence
// starts its current step, an unordered group asks for a subtask.
func (m *Model) startStop(n *store.Node) {
	restore := m.timerRestore()
	if n.ID == m.d.Running {
		m.do("stopped "+n.Title, func() (func() error, error) {
			_, err := m.st.Stop(m.opt.Now())
			return restore, err
		})
		return
	}
	target := n
	for len(target.ActiveChildren()) > 0 {
		if step := store.CurrentStep(target); step != nil {
			target = step
			continue
		}
		var ready []*store.Node
		for _, c := range target.ActiveChildren() {
			if !c.State.Stopped() {
				ready = append(ready, c)
			}
		}
		if len(ready) == 1 {
			target = ready[0]
			continue
		}
		if len(ready) == 0 {
			m.say("every open subtask of " + target.Title + " is blocked")
			return
		}
		m.folded[target.ID] = false
		m.cursor[m.proj] = ready[0].ID
		m.flatten()
		m.say(target.Title + " has subtasks: pick one and press s")
		return
	}
	id, title := target.ID, target.Title
	m.do("started "+title, func() (func() error, error) {
		return restore, m.st.Start(id, m.opt.Now())
	})
	if target.State == store.StateWaiting {
		m.say("started " + title + "; it waits on an earlier step")
	}
}

// timerRestore is the inverse of any timer change: run what ran before, or stop.
func (m *Model) timerRestore() func() error {
	was := m.d.Running
	return func() error {
		if was == "" {
			_, err := m.st.Stop(m.opt.Now())
			return err
		}
		return m.st.Start(was, m.opt.Now())
	}
}

func (m *Model) blockToggle(n *store.Node) {
	id, title := n.ID, n.Title
	if n.Status == store.StatusBlocked {
		reason := m.d.Reason[id]
		m.do("unblocked "+title, func() (func() error, error) {
			_, err := m.st.Unblock(id, m.opt.Now())
			return func() error { _, err := m.st.Block(id, reason, m.opt.Now()); return err }, err
		})
		return
	}
	m.prompt(inStatus, "blocked because: ", "", func(m *Model, reason string) { m.blockWith(id, title, reason) })
}

func (m *Model) blockWith(id store.ID, title, reason string) {
	restore := m.timerRestore()
	m.do("blocked "+title, func() (func() error, error) {
		_, err := m.st.Block(id, reason, m.opt.Now())
		return func() error {
			if _, err := m.st.Unblock(id, m.opt.Now()); err != nil {
				return err
			}
			return restore()
		}, err
	})
}

// moveTask handles J K (reorder) and > < (indent, outdent).
func (m *Model) moveTask(n *store.Node, key string) {
	from := store.Place{Project: n.Project, Parent: n.Parent, Position: n.Position}
	siblings := m.tree().Roots
	parent := m.d.Parent(n)
	if parent != nil {
		siblings = parent.Children
	}
	to := from
	switch key {
	case "J":
		if n.Position+1 >= len(siblings) {
			return
		}
		to.Position++
	case "K":
		if n.Position == 0 {
			return
		}
		to.Position--
	case ">":
		if n.Position == 0 {
			m.say("indent needs a task above at the same level")
			return
		}
		prev := siblings[n.Position-1]
		to = store.Place{Project: n.Project, Parent: prev.ID, Position: len(prev.Children)}
		m.folded[prev.ID] = false
	case "<":
		if parent == nil {
			return
		}
		to = store.Place{Project: n.Project, Parent: parent.Parent, Position: parent.Position + 1}
	}
	id := n.ID
	m.do("moved "+n.Title, func() (func() error, error) {
		return func() error { return m.st.Move(id, from, m.opt.Now()) }, m.st.Move(id, to, m.opt.Now())
	})
}

func (m *Model) moveToProject(n *store.Node, name string) {
	from := store.Place{Project: n.Project, Parent: n.Parent, Position: n.Position}
	id := n.ID
	m.do("moved "+n.Title+" to "+name, func() (func() error, error) {
		p, ok := m.sn.ProjectNamed(name)
		if !ok {
			var err error
			if p, err = m.st.AddProject(name); err != nil {
				return nil, err
			}
		}
		return func() error { return m.st.Move(id, from, m.opt.Now()) }, m.st.Move(id, store.Place{Project: p.ID, Position: 1 << 30}, m.opt.Now())
	})
}

func (m *Model) projectNames() []string {
	var names []string
	for _, pt := range m.d.Trees {
		names = append(names, pt.Name)
	}
	return names
}

func (m *Model) openAddForm() {
	def := "inbox"
	if pt := m.tree(); pt != nil {
		def = pt.Name
	}
	f := form.New(form.Input{Fields: form.AddFields, Project: def, Projects: m.projectNames(), Today: store.DateOf(m.opt.Now()), Theme: m.th})
	m.form = &f
	m.formOK = func(m *Model, r form.Result) {
		nt := store.NewTask{Project: r.Project, Title: r.Name, Priority: r.Priority, Due: r.Due, Estimate: r.Estimate, Description: r.Description}
		var id store.ID
		m.do("added "+r.Name, func() (func() error, error) {
			t, err := m.st.Add(nt, m.opt.Now())
			id = t.ID
			return func() error { _, err := m.st.Delete(id, m.opt.Now()); return err }, err
		})
		if p, ok := m.sn.ProjectNamed(r.Project); ok {
			m.proj = p.ID
		}
		m.cursor[m.proj] = id
		m.flatten()
	}
}

// openEditForm edits name, project, priority, due, planned and estimate.
func (m *Model) openEditForm(n *store.Node) {
	pt := m.tree()
	f := form.New(form.Input{Fields: form.EditFields, Project: pt.Name, Projects: m.projectNames(), Today: store.DateOf(m.opt.Now()), Theme: m.th,
		Values: form.Result{Name: n.Title, Project: pt.Name, Priority: n.Priority, Due: n.Due, Planned: n.Planned, Estimate: n.Estimate}})
	m.form = &f
	old := n.Task
	m.formOK = func(m *Model, r form.Result) {
		patch := store.Patch{Title: store.Some(r.Name), Priority: store.Some(r.Priority), Due: store.Some(r.Due),
			Planned: store.Some(r.Planned), Estimate: store.Some(r.Estimate)}
		back := store.Patch{Title: store.Some(old.Title), Priority: store.Some(old.Priority), Due: store.Some(old.Due),
			Planned: store.Some(old.Planned), Estimate: store.Some(old.Estimate)}
		now := m.opt.Now()
		m.do("edited "+r.Name, func() (func() error, error) {
			if err := m.st.Update(old.ID, patch, now); err != nil {
				return nil, err
			}
			return func() error { return m.st.Update(old.ID, back, time.Now()) }, nil
		})
		if r.Project != pt.Name {
			node := m.d.Tasks[old.ID]
			if node != nil {
				m.moveToProject(node.Node, r.Project)
			}
		}
	}
}

// openCard opens the selected task's Azure Boards card in the browser.
func (m *Model) openCard() {
	n := m.node()
	if n == nil {
		return
	}
	l, ok := m.d.Az[n.ID]
	if !ok {
		m.say(n.Title + " is not linked to a card")
		return
	}
	if err := m.opt.Open(l.URL); err != nil {
		m.fail(err)
		return
	}
	m.say(fmt.Sprintf("opened #%d", l.Card))
}
