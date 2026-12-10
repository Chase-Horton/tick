// Package form is the inline `tk add` form: name, project, description,
// priority and due date.
package form

import (
	"strings"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"tk/internal/store"
)

type Input struct {
	Project  string   // default project
	Projects []string // names Tab completes from
	Today    store.Date
}

type Result struct {
	Name        string
	Project     string
	Description string
	Priority    store.Priority
	Due         *store.Date
}

type field int

const (
	fName field = iota
	fProject
	fDescription
	fPriority
	fDue
	fieldCount
)

var labels = [fieldCount]string{"name", "project", "description", "priority", "due"}

var (
	accent = lipgloss.NewStyle().Foreground(lipgloss.Color("5"))
	dim    = lipgloss.NewStyle().Faint(true)
	red    = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
)

type model struct {
	in       Input
	focus    field
	text     [fieldCount]textinput.Model // fPriority's entry is unused
	priority store.Priority
	msg      string
	result   *Result
	quit     bool
}

func newModel(in Input) model {
	m := model{in: in}
	for f := range fieldCount {
		t := textinput.New()
		t.Prompt = ""
		t.Cursor.SetMode(cursor.CursorStatic) // no blink ticks
		m.text[f] = t
	}
	m.text[fProject].Placeholder = in.Project // typing replaces the default; empty keeps it
	m.text[fProject].PlaceholderStyle = dim
	m.text[fProject].ShowSuggestions = true
	m.text[fProject].SetSuggestions(in.Projects)
	m.text[fProject].CompletionStyle = dim
	m.text[fDue].Placeholder = "fri, tomorrow, +3d, 2026-12-12"
	m.text[fDue].PlaceholderStyle = dim
	m.text[fName].Focus()
	return m
}

// Run shows the form inline and returns what was entered, or ok false when cancelled.
func Run(in Input) (Result, bool, error) {
	final, err := tea.NewProgram(newModel(in)).Run()
	if err != nil {
		return Result{}, false, err
	}
	m := final.(model)
	if m.result == nil {
		return Result{}, false, nil
	}
	return *m.result, true, nil
}

func (m model) Init() tea.Cmd { return nil }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch k.String() {
	case "esc", "ctrl+c":
		m.quit = true
		return m, tea.Quit
	case "ctrl+s":
		return m.save()
	case "enter":
		if m.focus == fieldCount-1 {
			return m.save()
		}
		return m.move(1), nil
	case "shift+tab":
		return m.move(-1), nil
	case "tab":
		if m.focus != fProject {
			return m.move(1), nil
		}
	}
	if m.focus == fPriority {
		switch k.String() {
		case "h", "m", "l":
			m.priority = store.Priority(k.String())
		case "backspace", "delete":
			m.priority = store.NoPriority
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.text[m.focus], cmd = m.text[m.focus].Update(msg)
	m.msg = ""
	return m, cmd
}

func (m model) move(by int) model {
	next := field(min(max(int(m.focus)+by, 0), int(fieldCount)-1))
	m.text[m.focus].Blur()
	m.focus = next
	m.text[m.focus].Focus()
	return m
}

func (m model) due() (*store.Date, bool) {
	s := strings.TrimSpace(m.text[fDue].Value())
	if s == "" {
		return nil, true
	}
	d, ok := store.ParseDate(s, m.in.Today)
	return &d, ok
}

func (m model) save() (tea.Model, tea.Cmd) {
	r := Result{
		Name:        strings.TrimSpace(m.text[fName].Value()),
		Project:     strings.TrimSpace(m.text[fProject].Value()),
		Description: strings.TrimSpace(m.text[fDescription].Value()),
		Priority:    m.priority,
	}
	if r.Project == "" {
		r.Project = m.in.Project
	}
	due, dueOK := m.due()
	r.Due = due
	switch {
	case r.Name == "":
		m.msg = "a name is needed"
		return m.move(int(fName - m.focus)), nil
	case !store.ValidProjectName(r.Project):
		m.msg = "project needs a name without spaces"
		return m.move(int(fProject - m.focus)), nil
	case !dueOK:
		m.msg = "due date not understood"
		return m.move(int(fDue - m.focus)), nil
	}
	m.result = &r
	return m, tea.Quit
}

func (m model) View() string {
	if m.result != nil || m.quit {
		return ""
	}
	var sb strings.Builder
	for f := range fieldCount {
		label := labels[f]
		pad := strings.Repeat(" ", 12-len(label))
		if f == m.focus {
			label = accent.Render(label)
		} else {
			label = dim.Render(label)
		}
		sb.WriteString(label + pad + m.fieldView(f) + "\n")
	}
	sb.WriteString(dim.Render("enter next · shift+tab back · ctrl+s save · esc cancel"))
	if m.msg != "" {
		sb.WriteString("  " + red.Render(m.msg))
	}
	return sb.String() + "\n"
}

func (m model) fieldView(f field) string {
	switch f {
	case fPriority:
		v := string(m.priority)
		if f == m.focus {
			if v == "" {
				v = " "
			}
			return v + "  " + dim.Render("h m l, backspace clears")
		}
		return v
	case fDue:
		v := m.text[f].View()
		if strings.TrimSpace(m.text[f].Value()) == "" {
			return v
		}
		if d, ok := m.due(); ok {
			return v + "  " + dim.Render("→ "+d.Weekday()+" "+d.String())
		}
		return v + "  " + dim.Render("?")
	}
	return m.text[f].View()
}
