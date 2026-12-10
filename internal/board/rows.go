package board

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/Chase-Horton/tick/internal/store"
	"github.com/Chase-Horton/tick/internal/theme"
)

// Painter renders chips and rows for one theme over one Data.
type Painter struct {
	T theme.Theme
	D *Data
}

func (p Painter) fg(c theme.Color) theme.Style { return p.T.Fg(c) }

// Hue is a project's colour.
func (p Painter) Hue(pt *store.ProjectTree) theme.Color { return p.T.ProjectHue(pt.Name, pt.Position) }

func DueText(n int) string {
	switch {
	case n < 0:
		return fmt.Sprintf("%dd late", -n)
	case n == 0:
		return "today"
	case n == 1:
		return "tomorrow"
	}
	return fmt.Sprintf("in %dd", n)
}

func (p Painter) DueChip(n *store.Node) string {
	if n.Due == nil {
		return ""
	}
	days := n.Due.DaysSince(p.D.Today)
	s := p.fg(p.T.Sub)
	switch {
	case days < 0 && n.Status.Active():
		s = p.fg(p.T.Red).Bold()
	case days == 0:
		s = p.fg(p.T.Peach).Bold()
	case days == 1:
		s = p.fg(p.T.Yellow)
	}
	return s.Render(DueText(days))
}

func (p Painter) PriChip(n *store.Node) string {
	switch n.Priority {
	case store.High:
		return p.fg(p.T.Red).Bold().Render(p.T.I(theme.PriH))
	case store.Medium:
		return p.fg(p.T.Peach).Render(p.T.I(theme.PriM))
	case store.Low:
		return p.fg(p.T.Blue).Render(p.T.I(theme.PriL))
	}
	return ""
}

// PriWord is the icon and a word, for the NOW banner and detail lines.
func (p Painter) PriWord(n *store.Node) string {
	switch n.Priority {
	case store.High:
		return p.T.I(theme.PriH) + " high"
	case store.Medium:
		return p.T.I(theme.PriM) + " med"
	case store.Low:
		return p.T.I(theme.PriL) + " low"
	}
	return ""
}

func (p Painter) TagChips(n *store.Node) string {
	out := make([]string, len(n.Tags))
	for i, tg := range n.Tags {
		out[i] = p.fg(p.T.TagColor(tg)).Render(p.T.I(theme.Tag) + " " + tg)
	}
	return strings.Join(out, " ")
}

// TimeText is logged time, with the estimate as logged/estimate when there is one.
func (p Painter) TimeText(n *store.Node) string {
	spent, est := p.D.info(n).Spent, p.D.info(n).Estimate
	if est > 0 {
		return store.HM(spent) + "/" + store.HM(timeMinutes(est))
	}
	if spent < 60e9 {
		return ""
	}
	return store.HM(spent)
}

func (p Painter) TimeChip(n *store.Node) string {
	t := p.TimeText(n)
	if t == "" {
		return ""
	}
	s := p.fg(p.T.Sky)
	if n.Status == store.StatusDone {
		s = p.fg(p.T.DoneGreen)
	}
	return s.Render(p.T.I(theme.Time) + " " + t)
}

func (p Painter) NotesChip(n *store.Node) string {
	if !p.D.HasText(n.Task) {
		return ""
	}
	return p.fg(p.T.Dim).Render(p.T.I(theme.Notes))
}

// AzChip is a linked task's Azure Boards card, dim: the icon and #1234.
func (p Painter) AzChip(n *store.Node) string {
	l, ok := p.D.Az[n.ID]
	if !ok {
		return ""
	}
	return p.fg(p.T.Dim).Render(p.T.I(theme.Azure) + " #" + strconv.Itoa(l.Card))
}

// StoppedLabel is "blocked 3d", with " · reason" dimmed when there is one.
func (p Painter) StoppedLabel(n *store.Node) string {
	label := "blocked"
	if days := p.D.DaysStopped(n.Since); days >= 0 {
		label += fmt.Sprintf(" %dd", days)
	}
	out := p.fg(p.T.Red).Render(label)
	if r := p.D.Reason[n.ID]; r != "" && n.State == store.StateBlocked {
		out += p.fg(p.T.Dim).Render(" · " + r)
	}
	return out
}

func (p Painter) StatusIcon(n *store.Node) string {
	switch {
	case n.ID == p.D.Running:
		return p.T.I(theme.Running)
	case n.Status == store.StatusDone:
		return p.fg(p.T.DoneGreen).Render(p.T.I(theme.Done))
	case n.Status == store.StatusCancelled:
		return p.fg(p.T.Dim).Render(p.T.I(theme.Cancelled))
	case n.State == store.StateBlocked:
		return p.fg(p.T.Red).Bold().Render(p.T.I(theme.Blocked))
	case n.State == store.StateWaiting:
		return p.fg(p.T.Dim).Render(p.T.I(theme.Waiting))
	}
	return p.fg(p.T.Sub).Render(p.T.I(theme.Open))
}

func (p Painter) TitleStyle(n *store.Node) theme.Style {
	switch {
	case n.Status == store.StatusDone:
		return p.fg(p.T.DoneGreen).Strike()
	case n.Status == store.StatusCancelled:
		return p.fg(p.T.Dim).Strike()
	case n.State == store.StateWaiting:
		return p.fg(p.T.Dim)
	}
	return p.fg(p.T.Text)
}

// DoneWhen is "today" or "3d ago" for a done task.
func (p Painter) DoneWhen(n *store.Node) string {
	at, ok := p.D.DoneAt[n.ID]
	if !ok {
		return "done"
	}
	days := p.D.Today.DaysSince(store.DateOf(at.In(p.D.Now.Location())))
	if days == 0 {
		return "today"
	}
	return fmt.Sprintf("%dd ago", days)
}

// LeafMeta is the chips after a leaf's title. after names the step a waiting
// task follows.
func (p Painter) LeafMeta(n *store.Node, after string) string {
	switch {
	case n.Status == store.StatusDone:
		return Join(p.AzChip(n), p.TimeChip(n), p.fg(p.T.DoneGreen).Render(p.DoneWhen(n)))
	case n.Status == store.StatusCancelled:
		return Join(p.AzChip(n), p.fg(p.T.Dim).Render("cancelled"))
	case n.State.Stopped():
		return Join(p.PriChip(n), p.NotesChip(n), p.AzChip(n), p.TimeChip(n), p.StoppedLabel(n))
	case n.State == store.StateWaiting:
		return Join(p.AzChip(n), p.fg(p.T.Dim).Render("after "+after))
	}
	return Join(p.PriChip(n), p.DueChip(n), p.TagChips(n), p.NotesChip(n), p.AzChip(n), p.TimeChip(n))
}

func Join(parts ...string) string { return strings.Join(nonEmpty(parts...), "  ") }

// Line puts lead, the title and after on one line of width w, with right
// pushed to the right edge. Past a third of the width the title gives way,
// down to 8 cells; past that the whole line is cut.
func Line(lead, title string, style theme.Style, after, right string, w int) string {
	used := Width(lead) + Width(after)
	if right != "" {
		used += Width(right) + 1
	}
	// The title keeps up to a third of the line; chips after it give way first.
	if keep := min(Width(title), max(8, w/3)); w-used < keep && Width(after) > 0 {
		cut := min(Width(after), keep-(w-used))
		after = ansi.TruncateWc(after, Width(after)-cut-1, "…")
		used -= cut
	}
	if avail := w - used; Width(title) > avail {
		title = ansi.TruncateWc(title, max(avail, 8), "…")
	}
	left := lead + style.Render(title) + after
	lw := used + Width(title)
	if right == "" {
		if lw <= w {
			return left
		}
		return Fit(left, w)
	}
	lw -= Width(right) + 1
	rw := Width(right)
	if lw+rw+1 > w {
		left = ansi.TruncateWc(left, w-rw-2, "…")
		lw = Width(left)
	}
	return left + strings.Repeat(" ", max(1, w-lw-rw)) + right
}

// Width is the display width of s, skipping escapes, by wcwidth as terminals
// count it: ☰ is one cell there, two in the grapheme tables. Plain ASCII,
// most titles, takes a fast path.
func Width(s string) int {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 0x80 || c == 0x1b {
			return ansi.StringWidthWc(s)
		}
	}
	return len(s)
}

// Fit cuts s to w cells, ending in "…" when cut.
func Fit(s string, w int) string {
	if Width(s) > w {
		return ansi.TruncateWc(s, w-1, "…")
	}
	return s
}

func PadTo(s string, w int) string {
	s = Fit(s, w)
	return s + strings.Repeat(" ", max(0, w-Width(s)))
}

func (p Painter) Footer(c Counts, w int) string {
	parts := []string{
		p.fg(p.T.DoneGreen).Render(fmt.Sprintf("%s %d done", p.T.I(theme.Done), c.Done)),
		p.fg(p.T.Peach).Bold().Render(fmt.Sprintf("%s %d running", p.T.I(theme.Running), c.Running)),
		p.fg(p.T.Sub).Render(fmt.Sprintf("%s %d open", p.T.I(theme.Open), c.Open)),
		p.fg(p.T.Red).Render(fmt.Sprintf("%s %d blocked", p.T.I(theme.Blocked), c.Blocked)),
		p.fg(p.T.Red).Bold().Render(fmt.Sprintf("%s %d overdue", p.T.I(theme.DueLate), c.Overdue)),
	}
	right := p.fg(p.T.Sky).Render(p.T.I(theme.Time) + " " + store.HM(p.D.TodayTotal) + " today")
	sep := p.fg(p.T.Faint).Render(" · ")
	// Narrow terminals drop counts from the right before anything wraps.
	for k := len(parts); k > 0; k-- {
		left := strings.Join(parts[:k], sep)
		if Width(left)+Width(right)+1 <= w {
			return left + strings.Repeat(" ", w-Width(left)-Width(right)) + right
		}
	}
	return Fit(right, w)
}

func (p Painter) Rule(w int) string { return p.fg(p.T.Faint).Render(strings.Repeat("─", w)) }
