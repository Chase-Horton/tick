package board

import (
	"fmt"
	"strings"
	"time"

	"github.com/Chase-Horton/tick/internal/store"
	"github.com/Chase-Horton/tick/internal/theme"
)

func timeMinutes(m int) time.Duration { return time.Duration(m) * time.Minute }

// Scope picks which projects a layout shows.
type Scope struct {
	Focus   string // project shown in full; "" shows every project in full
	Summary bool   // with Focus, the other projects show as one line each
	Done    bool   // show every done and cancelled task, not only today's
}

func (s Scope) full(pt *store.ProjectTree) bool { return s.Focus == "" || pt.Name == s.Focus }

// Tree renders the tree layout (prototype variant B).
func (p Painter) Tree(sc Scope, w int) string {
	var b strings.Builder
	first, prevFull := true, false
	for _, pt := range p.D.Trees {
		full := sc.full(pt)
		if !full && !sc.Summary {
			continue
		}
		if !first && (full || prevFull) {
			b.WriteString("\n")
		}
		first, prevFull = false, full
		b.WriteString(p.ProjectHeader(pt, w) + "\n")
		if full {
			p.treeRows(&b, pt, pt.Roots, " ", sc.Done, w)
		}
	}
	if !first {
		b.WriteString("\n")
	}
	b.WriteString(p.Footer(p.D.Counts(nil), w))
	return b.String()
}

// ProjectHeader is the icon and name, a rule in the project's colour, done/total and a bar.
func (p Painter) ProjectHeader(pt *store.ProjectTree, w int) string {
	hue := p.Hue(pt)
	done, total := Progress(pt.Roots)
	nameStyle := p.fg(hue).Bold()
	if pt.Red {
		nameStyle = p.fg(p.T.Red).Bold()
	}
	right := p.fg(hue).Render(fmt.Sprintf("%d/%d ", done, total)) + p.T.Bar(done, total, 10, hue)
	name := Fit(p.T.ProjectIcon(pt.Name)+" "+pt.Name, max(8, w-Width(right)-3))
	head := nameStyle.Render(name)
	fill := w - Width(head) - 1 - Width(right) - 1
	return head + " " + p.fg(hue).Faint().Render(strings.Repeat("─", max(0, fill))) + " " + right
}

func (p Painter) treeRows(b *strings.Builder, pt *store.ProjectTree, ns []*store.Node, prefix string, done bool, w int) {
	var shown []*store.Node
	for _, n := range ns {
		if p.D.Visible(n, done) {
			shown = append(shown, n)
		}
	}
	guide := p.fg(p.Hue(pt))
	for i, n := range shown {
		branch, cont := "├─ ", "│  "
		if i == len(shown)-1 {
			branch, cont = "╰─ ", "   "
		}
		b.WriteString(p.TreeRow(n, guide.Render(prefix+branch), w) + "\n")
		if len(n.Children) > 0 {
			p.treeRows(b, pt, n.Children, prefix+cont, done, w)
		}
	}
}

// TreeRow renders one task after lead, the tree guides. `tk ui` uses it too.
func (p Painter) TreeRow(n *store.Node, lead string, w int) string {
	pt := p.D.info(n).Project
	hue := p.Hue(pt)
	if step, _ := p.D.StepOf(n); step > 0 {
		lead += p.fg(hue).Render(p.T.Step(step)) + " "
	}
	if len(n.Children) > 0 {
		dn, tot := Progress(n.Children)
		icon := theme.Group
		if n.Sequential {
			icon = theme.Seq
		}
		style := p.fg(hue).Bold()
		switch {
		case n.State.Stopped():
			style = p.fg(p.T.Red).Bold()
		case n.State == store.StateWaiting || !n.Status.Active():
			style = p.fg(p.T.Dim)
		}
		lead += p.fg(hue).Render(p.T.I(icon)) + " "
		// Parents show time only with an estimate, as logged/estimate.
		var timeChip string
		if p.D.info(n).Estimate > 0 {
			timeChip = p.TimeChip(n)
		}
		after := " " + Join(p.fg(hue).Render(p.T.Slice(dn, tot)+fmt.Sprintf(" %d/%d", dn, tot)), p.NotesChip(n), p.AzChip(n), timeChip)
		if n.State.Stopped() {
			after += "  " + p.StoppedLabel(n)
		}
		return Line(lead, n.Title, style, after, "", w)
	}
	if n.ID == p.D.Running {
		bar := p.T.Fg(p.T.AccentFg).Bg(p.T.AccentBg).Bold()
		lead += bar.Render(" " + p.T.I(theme.Running) + " ")
		tail := bar.Render(" ")
		logged := p.TimeText(n)
		if logged == "" {
			logged = "0:00"
		}
		now := p.fg(p.T.Peach).Bold().Render(p.T.I(theme.Time) + " " + logged + " ◀ now")
		return Line(lead, n.Title, bar, tail+" "+strings.Join(nonEmpty(p.PriChip(n), p.NotesChip(n), p.AzChip(n), now), " "), "", w)
	}
	meta := p.LeafMeta(n, p.waitingAfter(n, true))
	if meta != "" {
		meta = "  " + meta
	}
	return Line(lead+p.StatusIcon(n)+" ", n.Title, p.TitleStyle(n), meta, "", w)
}

// waitingAfter names what a waiting task waits on: "step N", or the current
// step's title when asStep is false.
func (p Painter) waitingAfter(n *store.Node, asStep bool) string {
	for q := n; q != nil; q = p.D.Parent(q) {
		parent := p.D.Parent(q)
		if parent == nil || !parent.Sequential {
			continue
		}
		cur := store.CurrentStep(parent)
		if cur == nil || cur == q {
			continue
		}
		if asStep {
			step, _ := p.D.StepOf(cur)
			return fmt.Sprintf("step %d", step)
		}
		return cur.Title
	}
	return "an earlier step"
}

func nonEmpty(parts ...string) []string {
	var out []string
	for _, s := range parts {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
