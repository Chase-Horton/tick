// Package tui is `tk ui`: projects, the task tree and a preview of the task's
// file, driven with nvim keys. Every write goes through the store functions
// the CLI uses.
package tui

import (
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Chase-Horton/tick/internal/board"
	"github.com/Chase-Horton/tick/internal/form"
	"github.com/Chase-Horton/tick/internal/store"
	"github.com/Chase-Horton/tick/internal/theme"
)

type pane uint8

const (
	paneProjects pane = iota
	paneTree
)

// row is one line of the tree pane: a task with its tree guides, or a note.
type row struct {
	n     *store.Node
	note  *store.Note
	guide string // plain guide text before the row
}

func (r row) id() store.ID {
	if r.note != nil {
		return r.note.ID
	}
	return r.n.ID
}

// inputKind says where an inline prompt draws and what it creates.
type inputKind uint8

const (
	inBelow   inputKind = iota // o: a new sibling under the cursor
	inChild                    // a: a new last child of the cursor
	inReplace                  // c: the cursor's title
	inStatus                   // a prompt on the status line
)

type input struct {
	kind   inputKind
	prompt string
	ti     textinput.Model
	done   func(m *Model, text string)
}

type undo struct {
	what string
	do   func() error
}

type Options struct {
	Store  *store.Store
	Theme  theme.Theme
	Linked string // the linked project's name, or ""
	Editor func() ([]string, error)
	Open   func(url string) error // opens a link in the browser, for gx
	Now    func() time.Time
}

type Model struct {
	opt     Options
	st      *store.Store
	th      theme.Theme
	sn      *store.Snapshot
	d       *board.Data
	p       board.Painter
	version int64
	notes   []store.Note
	mention map[store.ID][]store.Note

	w, h                      int
	showProjects, showPreview bool
	focus                     pane
	proj                      store.ID // selected project
	notesMode                 bool
	rows                      []row
	cur                       int
	cursor                    map[store.ID]store.ID // project to the task or note under the cursor
	folded                    map[store.ID]bool
	scroll                    int // preview scroll
	top                       int // first tree row shown

	pending string // first key of dd or gg
	in      *input
	form    *form.Model
	formOK  func(m *Model, r form.Result)
	confirm *confirm
	help    bool
	search  string
	msg     string
	msgErr  bool
	undos   []undo
}

type confirm struct {
	question string
	yes      func(m *Model)
}

// New loads the data and sets the startup state. In a linked folder the
// projects pane is hidden and the preview open; elsewhere the reverse, with
// the last project selected.
func New(opt Options) (*Model, error) {
	if opt.Now == nil {
		opt.Now = time.Now
	}
	m := &Model{opt: opt, st: opt.Store, th: opt.Theme, cursor: map[store.ID]store.ID{}, folded: map[store.ID]bool{},
		w: 120, h: 30, focus: paneTree}
	if err := m.reload(); err != nil {
		return nil, err
	}
	if opt.Linked != "" {
		if p, ok := m.sn.ProjectNamed(opt.Linked); ok {
			m.proj = p.ID
		}
		m.showPreview = true
	} else {
		m.showProjects = true
		if v, ok := m.st.UIGet("last_project"); ok {
			m.proj = store.ID(v)
		}
	}
	if m.tree() == nil && len(m.d.Trees) > 0 {
		m.proj = m.d.Trees[0].ID
	}
	for _, pt := range m.d.Trees {
		if v, ok := m.st.UIGet("cursor:" + string(pt.ID)); ok {
			m.cursor[pt.ID] = store.ID(v)
		}
	}
	m.flatten()
	return m, nil
}

// Run shows the panel full screen until q.
func Run(opt Options) error {
	m, err := New(opt)
	if err != nil {
		return err
	}
	_, err = tea.NewProgram(m, tea.WithAltScreen()).Run()
	m.saveState()
	return err
}

type tick time.Time

func every() tea.Cmd { return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tick(t) }) }

func (m *Model) Init() tea.Cmd { return every() }

// reload reads the database again, keeping the selected project and cursor.
func (m *Model) reload() error {
	sn, err := m.st.Load()
	if err != nil {
		return err
	}
	m.sn = sn
	m.d = board.Build(sn, m.opt.Now(), m.st.HasText)
	m.p = board.Painter{T: m.th, D: m.d}
	if m.version, err = m.st.DataVersion(); err != nil {
		return err
	}
	if m.mention, err = m.st.Mentions(); err != nil {
		return err
	}
	if m.notes, err = m.st.Notes(m.proj); err != nil {
		return err
	}
	if m.rows != nil || m.proj != "" {
		m.flatten()
	}
	return nil
}

// rebuild derives display data at the current time, so the running timer moves.
func (m *Model) rebuild() {
	m.d = board.Build(m.sn, m.opt.Now(), m.st.HasText)
	m.p.D = m.d
	m.flatten()
}

func (m *Model) tree() *store.ProjectTree {
	for _, pt := range m.d.Trees {
		if pt.ID == m.proj {
			return pt
		}
	}
	return nil
}

func (m *Model) projIndex() int {
	for i, pt := range m.d.Trees {
		if pt.ID == m.proj {
			return i
		}
	}
	return 0
}

// flatten lists the tree pane's rows and puts the cursor back on its task.
func (m *Model) flatten() {
	m.rows = m.rows[:0]
	pt := m.tree()
	if pt == nil {
		m.cur = 0
		return
	}
	if m.notesMode {
		ns, _ := m.st.Notes(m.proj)
		m.notes = ns
		for i := range m.notes {
			m.rows = append(m.rows, row{note: &m.notes[i]})
		}
	} else {
		var walk func(ns []*store.Node, prefix string)
		walk = func(ns []*store.Node, prefix string) {
			var shown []*store.Node
			for _, n := range ns {
				if m.d.Visible(n, false) {
					shown = append(shown, n)
				}
			}
			for i, n := range shown {
				branch, cont := "├─ ", "│  "
				if i == len(shown)-1 {
					branch, cont = "╰─ ", "   "
				}
				m.rows = append(m.rows, row{n: n, guide: prefix + branch})
				if !m.folded[n.ID] {
					walk(n.Children, prefix+cont)
				}
			}
		}
		walk(pt.Roots, " ")
	}
	want := m.cursor[m.proj]
	m.cur = min(m.cur, max(len(m.rows)-1, 0))
	for i, r := range m.rows {
		if r.id() == want {
			m.cur = i
		}
	}
}

func (m *Model) selected() *row {
	if m.cur < 0 || m.cur >= len(m.rows) {
		return nil
	}
	return &m.rows[m.cur]
}

func (m *Model) node() *store.Node {
	if r := m.selected(); r != nil && r.n != nil {
		return r.n
	}
	return nil
}

func (m *Model) moveCursor(to int) {
	if len(m.rows) == 0 {
		return
	}
	m.cur = min(max(to, 0), len(m.rows)-1)
	m.cursor[m.proj] = m.rows[m.cur].id()
	m.scroll = 0
}

func (m *Model) selectProject(i int) {
	if len(m.d.Trees) == 0 {
		return
	}
	i = min(max(i, 0), len(m.d.Trees)-1)
	m.proj = m.d.Trees[i].ID
	m.cur, m.scroll = 0, 0
	m.notes, _ = m.st.Notes(m.proj)
	m.flatten()
}

func (m *Model) saveState() {
	if m.proj != "" {
		m.st.UISet("last_project", string(m.proj))
	}
	for p, id := range m.cursor {
		m.st.UISet("cursor:"+string(p), string(id))
	}
}

func (m *Model) say(s string)   { m.msg, m.msgErr = s, false }
func (m *Model) fail(err error) { m.msg, m.msgErr = err.Error(), true }

// do runs a store write, records its inverse and reloads.
func (m *Model) do(what string, write func() (inverse func() error, err error)) {
	inverse, err := write()
	if err != nil {
		m.fail(err)
		return
	}
	if inverse != nil {
		m.undos = append(m.undos, undo{what, inverse})
	}
	m.say(what)
	if err := m.reload(); err != nil {
		m.fail(err)
	}
}

func (m *Model) undo() {
	if len(m.undos) == 0 {
		m.say("nothing to undo")
		return
	}
	u := m.undos[len(m.undos)-1]
	m.undos = m.undos[:len(m.undos)-1]
	if err := u.do(); err != nil {
		m.fail(err)
		return
	}
	m.say("undid " + u.what)
	if err := m.reload(); err != nil {
		m.fail(err)
	}
}

type editorDone struct {
	id   store.ID
	note bool
	err  error
}

// edit suspends the panel, opens the file and syncs its title on return.
func (m *Model) edit(id store.ID, note bool) tea.Cmd {
	path := m.st.TaskFile(id)
	if note {
		path = m.st.NoteFile(id)
	} else if t, ok := m.sn.Find(id); ok {
		if err := m.st.EnsureTaskFile(t); err != nil {
			m.fail(err)
			return nil
		}
	}
	editor, err := m.opt.Editor()
	if err != nil {
		m.fail(err)
		return nil
	}
	cmd := exec.Command(editor[0], append(editor[1:], path)...)
	return tea.ExecProcess(cmd, func(err error) tea.Msg { return editorDone{id, note, err} })
}

func (m *Model) afterEdit(e editorDone) {
	if e.err != nil {
		m.fail(e.err)
	}
	if e.note {
		if title, err := m.st.NoteTitle(e.id); err == nil && title != "" {
			m.st.RenameNote(e.id, title)
		}
	} else if t, ok := m.sn.Find(e.id); ok {
		if title, ok, err := m.st.FileTitle(e.id); err == nil && ok && title != "" && title != t.Title {
			old := t.Title
			m.do("renamed "+old+" to "+title, func() (func() error, error) {
				return func() error { return m.st.Rename(e.id, old, m.opt.Now()) }, m.st.Rename(e.id, title, m.opt.Now())
			})
		}
	}
	if err := m.reload(); err != nil {
		m.fail(err)
	}
}

// newNote writes a note template, opens it, and keeps it only if text was written.
func (m *Model) newNote() tea.Cmd {
	id, err := m.st.NewNoteID()
	if err != nil {
		m.fail(err)
		return nil
	}
	path := m.st.NoteFile(id)
	if err := os.WriteFile(path, []byte("# \n\n"), 0o644); err != nil {
		m.fail(err)
		return nil
	}
	editor, err := m.opt.Editor()
	if err != nil {
		m.fail(err)
		return nil
	}
	cmd := exec.Command(editor[0], append(editor[1:], path)...)
	return tea.ExecProcess(cmd, func(err error) tea.Msg { return noteWritten{id, err} })
}

type noteWritten struct {
	id  store.ID
	err error
}

func (m *Model) afterNote(e noteWritten) {
	path := m.st.NoteFile(e.id)
	b, err := os.ReadFile(path)
	if e.err != nil || err != nil || strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(b)), "#")) == "" {
		os.Remove(path)
		m.say("nothing written; no note kept")
		return
	}
	title, _ := m.st.NoteTitle(e.id)
	if title == "" {
		title = "untitled"
	}
	pt := m.tree()
	m.do("added note "+title, func() (func() error, error) {
		_, err := m.st.AddNote(e.id, pt.Name, title, m.opt.Now())
		return func() error { return m.st.RemoveNote(e.id) }, err
	})
	m.cursor[m.proj] = e.id
	m.flatten()
}
