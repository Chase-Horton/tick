package tui

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/Chase-Horton/tick/internal/board"
	"github.com/Chase-Horton/tick/internal/store"
	"github.com/Chase-Horton/tick/internal/theme"
)

// layout is the width of each pane; 0 hides it. Projects take 24 columns and
// the preview 40% of the rest. Below 100 columns the preview gives way to the
// projects pane; below 60 only the tree shows.
type layout struct{ projects, tree, preview int }

func (m *Model) layout() layout {
	var l layout
	if m.w >= 60 {
		if m.showProjects {
			l.projects = 24
		}
		if m.showPreview && (l.projects == 0 || m.w >= 100) {
			l.preview = (m.w - l.projects) * 40 / 100
		}
	}
	l.tree = m.w - l.projects - l.preview
	if l.projects > 0 {
		l.tree--
	}
	if l.preview > 0 {
		l.tree--
	}
	return l
}

func (m *Model) View() string {
	if m.help {
		return m.helpView()
	}
	l := m.layout()
	body := max(m.h-2, 1)
	cols := [][]string{}
	sep := m.th.Fg(m.th.Faint).Render("│")
	if l.projects > 0 {
		cols = append(cols, m.projectLines(l.projects, body))
	}
	if m.form != nil {
		cols = append(cols, fitLines(strings.Split(m.form.View(), "\n"), l.tree, body))
	} else {
		cols = append(cols, m.treeLines(l.tree, body))
	}
	if l.preview > 0 {
		cols = append(cols, m.previewLines(l.preview, body))
	}
	var b strings.Builder
	for i := range body {
		for c, col := range cols {
			if c > 0 {
				b.WriteString(sep)
			}
			b.WriteString(col[i])
		}
		b.WriteString("\n")
	}
	b.WriteString(board.PadTo(m.detailLine(), m.w) + "\n")
	b.WriteString(board.PadTo(m.statusLine(), m.w))
	return b.String()
}

// fitLines pads or cuts lines to exactly h rows of width w.
func fitLines(lines []string, w, h int) []string {
	out := make([]string, h)
	for i := range out {
		if i < len(lines) {
			out[i] = board.PadTo(lines[i], w)
		} else {
			out[i] = strings.Repeat(" ", w)
		}
	}
	return out
}

func (m *Model) accent(s string, w int) string {
	return m.th.Fg(m.th.AccentFg).Bg(m.th.AccentBg).Render(board.PadTo(ansi.Strip(s), w))
}

func (m *Model) projectLines(w, h int) []string {
	var lines []string
	head := m.th.Fg(m.th.Dim).Render(fmt.Sprintf("projects (%d)", len(m.d.Trees)))
	lines = append(lines, " "+head, "")
	for _, pt := range m.d.Trees {
		open, total := 0, 0
		store.Walk(pt.Roots, func(n *store.Node, _ int) bool {
			if len(n.Children) == 0 && n.Status != store.StatusCancelled {
				total++
				if n.Status.Active() {
					open++
				}
			}
			return true
		})
		hue := m.p.Hue(pt)
		name := m.th.Fg(hue).Render(m.th.ProjectIcon(pt.Name) + " " + pt.Name)
		if pt.Red {
			name = m.th.Fg(m.th.Red).Render(m.th.ProjectIcon(pt.Name) + " " + pt.Name)
		}
		count := m.th.Fg(m.th.Dim).Render(fmt.Sprintf("%d/%d", open, total))
		line := board.Line(" ", "", m.th.Plain(), name, count+" ", w)
		if pt.ID == m.proj {
			if m.focus == paneProjects {
				line = m.accent(line, w)
			} else {
				line = m.th.Plain().Bold().Render(ansi.Strip(line))
			}
		}
		lines = append(lines, line)
	}
	return fitLines(lines, w, h)
}

func (m *Model) treeLines(w, h int) []string {
	pt := m.tree()
	var lines []string
	title := "tasks"
	if m.notesMode {
		title = "notes"
	}
	if pt != nil {
		head := m.th.Fg(m.p.Hue(pt)).Bold().Render(m.th.ProjectIcon(pt.Name) + " " + pt.Name)
		lines = append(lines, " "+head+m.th.Fg(m.th.Dim).Render("  "+title+"  tab switches"), "")
	} else {
		lines = append(lines, m.th.Fg(m.th.Dim).Render(" no projects yet: h, then o, adds one"), "")
	}
	rowLines := make([]string, 0, len(m.rows)+1)
	curLine := 0
	for i, r := range m.rows {
		line := m.rowLine(r, w)
		if i == m.cur {
			curLine = len(rowLines)
			switch {
			case m.in != nil && m.in.kind == inReplace:
				line = m.inputRow(r.guide, w)
			case m.focus == paneTree:
				line = m.accent(line, w)
			}
		}
		rowLines = append(rowLines, line)
		if i == m.cur && m.in != nil && (m.in.kind == inBelow || m.in.kind == inChild) {
			guide := r.guide
			if m.in.kind == inChild {
				guide = strings.NewReplacer("├─ ", "│  ", "╰─ ", "   ").Replace(r.guide) + "╰─ "
			}
			rowLines = append(rowLines, m.inputRow(guide, w))
		}
	}
	if len(m.rows) == 0 && m.in != nil && m.in.kind == inBelow {
		rowLines = append(rowLines, m.inputRow(" ╰─ ", w))
	}
	if len(m.rows) == 0 && m.in == nil && pt != nil {
		empty := "no open tasks: o adds one"
		if m.notesMode {
			empty = "no notes: o writes one"
		}
		rowLines = append(rowLines, m.th.Fg(m.th.Dim).Render("   "+empty))
	}
	// Keep the cursor on screen.
	room := h - len(lines)
	if curLine < m.top {
		m.top = curLine
	}
	if curLine >= m.top+room {
		m.top = curLine - room + 1
	}
	m.top = min(m.top, max(0, len(rowLines)-room))
	lines = append(lines, rowLines[min(m.top, len(rowLines)):]...)
	return fitLines(lines, w, h)
}

func (m *Model) inputRow(guide string, w int) string {
	return board.Fit(m.th.Fg(m.p.Hue(m.tree())).Render(guide)+m.th.Fg(m.th.Peach).Render("› ")+m.in.ti.View(), w)
}

func (m *Model) rowLine(r row, w int) string {
	if r.note != nil {
		date := m.th.Fg(m.th.Dim).Render(r.note.Created.In(m.opt.Now().Location()).Format("Jan 2"))
		return board.Line(" "+m.th.Fg(m.th.Sub).Render(m.th.I(theme.Note))+" ", r.note.Title, m.th.Fg(m.th.Text), "", date+" ", w)
	}
	lead := m.th.Fg(m.p.Hue(m.tree())).Render(r.guide)
	if m.folded[r.n.ID] && len(r.n.Children) > 0 {
		lead = m.th.Fg(m.p.Hue(m.tree())).Render(strings.TrimSuffix(r.guide, " ") + "▸")
	}
	return m.p.TreeRow(r.n, lead, w)
}

var (
	boldRe = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	codeRe = regexp.MustCompile("`([^`]+)`")
	listRe = regexp.MustCompile(`^(\s*)([-*+]|\d+\.)( \[[ xX]\])?\s`)
)

// previewLines shows the selected file with light styling: bold headings,
// **bold** and `code`, dim list markers, wrapped lines. A task's preview ends
// with the notes that mention it.
func (m *Model) previewLines(w, h int) []string {
	r := m.selected()
	if r == nil {
		return fitLines(nil, w, h)
	}
	path := ""
	if r.note != nil {
		path = m.st.NoteFile(r.note.ID)
	} else {
		path = m.st.TaskFile(r.n.ID)
	}
	b, _ := os.ReadFile(path)
	text := store.ReplaceMentions(string(b), func(id store.ID) (string, bool) {
		if i := m.d.Tasks[id]; i != nil {
			return i.Node.Title, true
		}
		return "", false
	})
	inner := w - 2
	var lines []string
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		for _, wrapped := range strings.Split(ansi.WrapWc(m.styleMarkdown(line), inner, ""), "\n") {
			lines = append(lines, " "+wrapped)
		}
	}
	if r.n != nil {
		if ns := m.mention[r.n.ID]; len(ns) > 0 {
			lines = append(lines, "", " "+m.th.Fg(m.th.Dim).Render("notes that mention it"))
			for _, n := range ns {
				lines = append(lines, " "+m.th.Fg(m.th.Sub).Render(m.th.I(theme.Note)+" "+n.Title))
			}
		}
	}
	m.scroll = min(m.scroll, max(0, len(lines)-1))
	return fitLines(lines[m.scroll:], w, h)
}

func (m *Model) styleMarkdown(line string) string {
	if strings.HasPrefix(line, "#") {
		return m.th.Fg(m.th.Text).Bold().Render(line)
	}
	if loc := listRe.FindStringIndex(line); loc != nil {
		line = m.th.Fg(m.th.Dim).Render(line[:loc[1]]) + line[loc[1]:]
	}
	line = boldRe.ReplaceAllStringFunc(line, func(s string) string { return m.th.Plain().Bold().Render(s[2 : len(s)-2]) })
	return codeRe.ReplaceAllStringFunc(line, func(s string) string { return m.th.Fg(m.th.Sky).Render(s[1 : len(s)-1]) })
}

// detailLine: due, priority, time, block state and linked notes of the selection.
func (m *Model) detailLine() string {
	if m.confirm != nil {
		return " " + m.th.Fg(m.th.Red).Render(m.confirm.question)
	}
	n := m.node()
	if n == nil {
		return ""
	}
	var parts []string
	if n.Due != nil {
		days := n.Due.DaysSince(m.d.Today)
		text := "due " + board.DueText(days)
		if days > 1 && days < 7 {
			text = "due " + strings.ToLower(n.Due.Weekday())
		}
		style := m.th.Fg(m.th.Sub)
		if days < 0 && n.Status.Active() {
			style = m.th.Fg(m.th.Red)
		}
		parts = append(parts, style.Render(text))
	}
	if n.Planned != nil {
		parts = append(parts, m.th.Fg(m.th.Sub).Render("planned "+n.Planned.Weekday()+" "+n.Planned.String()))
	}
	if n.Priority != store.NoPriority {
		parts = append(parts, m.p.PriChip(n)+m.th.Fg(m.th.Sub).Render(" !"+string(n.Priority)))
	}
	if t := m.p.TimeText(n); t != "" {
		parts = append(parts, m.th.Fg(m.th.Sky).Render(t))
	}
	for _, tag := range n.Tags {
		parts = append(parts, m.th.Fg(m.th.TagColor(tag)).Render("#"+tag))
	}
	if n.State.Stopped() {
		parts = append(parts, m.p.StoppedLabel(n))
	}
	if ns := m.mention[n.ID]; len(ns) > 0 {
		parts = append(parts, m.th.Fg(m.th.Dim).Render(fmt.Sprintf("%s %d notes", m.th.I(theme.Note), len(ns))))
	}
	if chip := m.p.AzChip(n); chip != "" {
		parts = append(parts, chip)
	}
	return " " + strings.Join(parts, m.th.Fg(m.th.Faint).Render(" · "))
}

// statusLine: the project, the running timer in the accent, and a message or prompt.
func (m *Model) statusLine() string {
	left := ""
	if pt := m.tree(); pt != nil {
		left = " " + m.th.Fg(m.p.Hue(pt)).Render(pt.Name)
	}
	if id := m.d.Running; id != "" {
		if i := m.d.Tasks[id]; i != nil {
			left += "  " + m.th.Fg(m.th.Peach).Bold().Render(m.th.I(theme.Running)+" "+i.Node.Title+" "+store.HM(i.SpentToday))
		}
	}
	if m.in != nil && m.in.kind == inStatus {
		return left + "  " + m.th.Fg(m.th.Peach).Render(m.in.prompt) + m.in.ti.View()
	}
	right := m.th.Fg(m.th.Dim).Render("? help ")
	if m.msg != "" {
		style := m.th.Fg(m.th.Sub)
		if m.msgErr {
			style = m.th.Fg(m.th.Red)
		}
		right = style.Render(m.msg + " ")
	} else if m.search != "" {
		right = m.th.Fg(m.th.Dim).Render("/" + m.search + "  n N next, esc clears ")
	}
	return board.Line(left, "", m.th.Plain(), "", right, m.w)
}

var helpText = []struct{ keys, what string }{
	{"j k  gg G", "move, top, bottom"},
	{"h l", "focus projects or tasks"},
	{"\\  p", "swap projects for preview, show or hide preview"},
	{"ctrl-d ctrl-u", "scroll the preview"},
	{"tab", "tasks or notes"},
	{"f", "fold or unfold"},
	{"o a n", "new task below, new subtask, new task with the form"},
	{"c i", "rename, edit fields"},
	{"dd u", "delete, undo"},
	{"x s b =", "done, start or stop, block or unblock, sequence"},
	{"J K > <", "move down or up, indent, outdent"},
	{"m", "move to another project"},
	{"e E", "open the file, open the running task's file"},
	{"gx", "open the task's Azure Boards card"},
	{"/ n N", "search, next, previous"},
	{"q", "quit"},
	{"projects pane", "o new, c rename, dd delete, J K reorder"},
}

func (m *Model) helpView() string {
	var b strings.Builder
	b.WriteString("\n " + m.th.Plain().Bold().Render("tk ui keys") + "\n\n")
	for _, h := range helpText {
		b.WriteString("  " + m.th.Fg(m.th.Peach).Render(fmt.Sprintf("%-15s", h.keys)) + m.th.Fg(m.th.Sub).Render(h.what) + "\n")
	}
	b.WriteString("\n " + m.th.Fg(m.th.Dim).Render("any key closes") + "\n")
	return b.String()
}
