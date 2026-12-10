// Package form is the inline task form. `tk add` runs it alone; `tk ui`
// embeds it for new tasks and field edits.
package form

import (
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Chase-Horton/tick/internal/store"
	"github.com/Chase-Horton/tick/internal/theme"
)

type Field int

const (
	Name Field = iota
	Project
	Description
	Priority
	Due
	Planned
	Estimate
	fieldCount
)

var labels = [fieldCount]string{"name", "project", "description", "priority", "due", "planned", "estimate"}

// AddFields is the `tk add` form; EditFields is `tk ui`'s `i`.
var (
	AddFields  = []Field{Name, Project, Description, Priority, Due, Estimate}
	EditFields = []Field{Name, Project, Priority, Due, Planned, Estimate}
)

type Input struct {
	Fields   []Field
	Values   Result   // starting values; Project empty means the default
	Project  string   // default project
	Projects []string // names Tab completes from
	Today    store.Date
	Theme    theme.Theme
}

type Result struct {
	Name        string
	Project     string
	Description string
	Priority    store.Priority
	Due         *store.Date
	Planned     *store.Date
	Estimate    *int // minutes
}

type Model struct {
	in       Input
	focus    int // index into in.Fields
	text     [fieldCount]textinput.Model
	priority store.Priority
	msg      string
	result   *Result
	quit     bool
}

func New(in Input) Model {
	m := Model{in: in, priority: in.Values.Priority}
	dim := lipgloss.NewStyle().Foreground(in.Theme.Lip(in.Theme.Dim))
	for f := range fieldCount {
		t := textinput.New()
		t.Prompt = ""
		t.Cursor.SetMode(cursor.CursorStatic) // no blink ticks
		t.PlaceholderStyle, t.CompletionStyle = dim, dim
		m.text[f] = t
	}
	v := in.Values
	m.text[Name].SetValue(v.Name)
	m.text[Project].SetValue(v.Project)
	m.text[Description].SetValue(v.Description)
	m.text[Due].SetValue(dateText(v.Due))
	m.text[Planned].SetValue(dateText(v.Planned))
	if v.Estimate != nil {
		m.text[Estimate].SetValue(store.HM(timeMinutes(*v.Estimate)))
	}
	m.text[Project].Placeholder = in.Project // typing replaces the default; empty keeps it
	m.text[Project].ShowSuggestions = true
	m.text[Project].SetSuggestions(in.Projects)
	m.text[Due].Placeholder = "fri, tomorrow, +3d, 2026-12-12"
	m.text[Planned].Placeholder = m.text[Due].Placeholder
	m.text[Estimate].Placeholder = "90m, 1h30, 2h"
	m.text[m.field()].Focus()
	return m
}

func dateText(d *store.Date) string {
	if d == nil {
		return ""
	}
	return d.String()
}

func (m Model) field() Field { return m.in.Fields[m.focus] }

// Done reports the saved result, or cancelled true when Esc was pressed.
func (m Model) Done() (r *Result, cancelled bool) { return m.result, m.quit }

// Run shows the form inline and returns what was entered, or ok false when cancelled.
func Run(in Input) (Result, bool, error) {
	final, err := tea.NewProgram(alone{New(in)}).Run()
	if err != nil {
		return Result{}, false, err
	}
	m := final.(alone).Model
	if m.result == nil {
		return Result{}, false, nil
	}
	return *m.result, true, nil
}

// alone runs the form as its own program, quitting when it is done.
type alone struct{ Model }

func (a alone) Init() tea.Cmd { return nil }

func (a alone) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	a.Model, cmd = a.Model.Update(msg)
	if a.result != nil || a.quit {
		return a, tea.Quit
	}
	return a, cmd
}

func (a alone) View() string {
	if a.result != nil || a.quit {
		return ""
	}
	return a.Model.View()
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch k.String() {
	case "esc", "ctrl+c":
		m.quit = true
		return m, nil
	case "ctrl+s":
		return m.save(), nil
	case "enter":
		if m.focus == len(m.in.Fields)-1 {
			return m.save(), nil
		}
		return m.move(1), nil
	case "shift+tab":
		return m.move(-1), nil
	case "tab":
		if m.field() != Project {
			return m.move(1), nil
		}
	}
	if m.field() == Priority {
		switch k.String() {
		case "h", "m", "l":
			m.priority = store.Priority(k.String())
		case "backspace", "delete":
			m.priority = store.NoPriority
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.text[m.field()], cmd = m.text[m.field()].Update(msg)
	m.msg = ""
	return m, cmd
}

func (m Model) move(by int) Model {
	m.text[m.field()].Blur()
	m.focus = min(max(m.focus+by, 0), len(m.in.Fields)-1)
	m.text[m.field()].Focus()
	return m
}

func (m Model) moveTo(f Field) Model {
	for i, g := range m.in.Fields {
		if g == f {
			return m.move(i - m.focus)
		}
	}
	return m
}

func (m Model) date(f Field) (*store.Date, bool) {
	s := strings.TrimSpace(m.text[f].Value())
	if s == "" {
		return nil, true
	}
	d, ok := store.ParseDate(s, m.in.Today)
	return &d, ok
}

func (m Model) estimate() (*int, bool) {
	s := strings.TrimSpace(m.text[Estimate].Value())
	if s == "" {
		return nil, true
	}
	n, ok := store.ParseEstimate(s)
	return &n, ok
}

func (m Model) save() Model {
	r := Result{
		Name:        strings.TrimSpace(m.text[Name].Value()),
		Project:     strings.TrimSpace(m.text[Project].Value()),
		Description: strings.TrimSpace(m.text[Description].Value()),
		Priority:    m.priority,
	}
	if r.Project == "" {
		r.Project = m.in.Project
	}
	var dueOK, plannedOK, estOK bool
	r.Due, dueOK = m.date(Due)
	r.Planned, plannedOK = m.date(Planned)
	r.Estimate, estOK = m.estimate()
	switch {
	case r.Name == "":
		m.msg = "a name is needed"
		return m.moveTo(Name)
	case !store.ValidProjectName(r.Project):
		m.msg = "project needs a name without spaces"
		return m.moveTo(Project)
	case !dueOK:
		m.msg = "due date not understood"
		return m.moveTo(Due)
	case !plannedOK:
		m.msg = "planned date not understood"
		return m.moveTo(Planned)
	case !estOK:
		m.msg = "estimate not understood"
		return m.moveTo(Estimate)
	}
	m.result = &r
	return m
}

func (m Model) View() string {
	th := m.in.Theme
	var sb strings.Builder
	for i, f := range m.in.Fields {
		label := labels[f]
		pad := strings.Repeat(" ", 12-len(label))
		if i == m.focus {
			label = th.Fg(th.Peach).Render(label)
		} else {
			label = th.Fg(th.Dim).Render(label)
		}
		sb.WriteString(label + pad + m.fieldView(f, i == m.focus) + "\n")
	}
	sb.WriteString(th.Fg(th.Dim).Render("enter next · shift+tab back · ctrl+s save · esc cancel"))
	if m.msg != "" {
		sb.WriteString("  " + th.Fg(th.Red).Render(m.msg))
	}
	return sb.String() + "\n"
}

func (m Model) fieldView(f Field, focused bool) string {
	dim := m.in.Theme.Fg(m.in.Theme.Dim)
	switch f {
	case Priority:
		v := string(m.priority)
		if focused {
			if v == "" {
				v = " "
			}
			return v + "  " + dim.Render("h m l, backspace clears")
		}
		return v
	case Due, Planned:
		v := m.text[f].View()
		if strings.TrimSpace(m.text[f].Value()) == "" {
			return v
		}
		if d, ok := m.date(f); ok {
			return v + "  " + dim.Render("→ "+d.Weekday()+" "+d.String())
		}
		return v + "  " + dim.Render("?")
	case Estimate:
		v := m.text[f].View()
		if strings.TrimSpace(m.text[f].Value()) == "" {
			return v
		}
		if n, ok := m.estimate(); ok {
			return v + "  " + dim.Render("→ "+store.HM(timeMinutes(*n)))
		}
		return v + "  " + dim.Render("?")
	}
	return m.text[f].View()
}

func timeMinutes(m int) time.Duration { return time.Duration(m) * time.Minute }
