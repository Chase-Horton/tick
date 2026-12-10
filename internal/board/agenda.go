package board

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Chase-Horton/tick/internal/store"
	"github.com/Chase-Horton/tick/internal/theme"
)

// Leaf is a task without children, with its project and parent path.
type Leaf struct {
	N    *store.Node
	PT   *store.ProjectTree
	Path string // parent titles joined by " › "
}

// Leaves lists every leaf task in project and tree order.
func (d *Data) Leaves(keep func(*store.ProjectTree) bool) []Leaf {
	var out []Leaf
	for _, pt := range d.Trees {
		if keep != nil && !keep(pt) {
			continue
		}
		var walk func(ns []*store.Node, path string)
		walk = func(ns []*store.Node, path string) {
			for _, n := range ns {
				if len(n.Children) == 0 {
					out = append(out, Leaf{n, pt, path})
					continue
				}
				np := n.Title
				if path != "" {
					np = path + " › " + n.Title
				}
				walk(n.Children, np)
			}
		}
		walk(pt.Roots, "")
	}
	return out
}

type bucket struct {
	title string
	icon  theme.Glyph
	color func(theme.Theme) theme.Color
	match func(d *Data, n *store.Node, days int) bool // days until due, when due is set
}

var buckets = []bucket{
	{"Overdue", theme.Overdue, func(t theme.Theme) theme.Color { return t.Red },
		func(d *Data, n *store.Node, days int) bool { return n.Status.Active() && n.Due != nil && days < 0 }},
	{"Today", theme.Today, func(t theme.Theme) theme.Color { return t.Peach },
		func(d *Data, n *store.Node, days int) bool {
			return n.Status.Active() && n.Due != nil && days == 0 || n.Status == store.StatusDone
		}},
	{"This week", theme.Week, func(t theme.Theme) theme.Color { return t.Yellow },
		func(d *Data, n *store.Node, days int) bool {
			return n.Status.Active() && n.Due != nil && days > 0 && days <= 7
		}},
	{"Later", theme.Later, func(t theme.Theme) theme.Color { return t.Blue },
		func(d *Data, n *store.Node, days int) bool { return n.Status.Active() && (n.Due == nil || days > 7) }},
}

// rank orders agenda rows: by due date, then priority; blocked first, waiting
// and done last.
func (d *Data) rank(n *store.Node) int {
	r := 100
	if n.Due != nil {
		r = n.Due.DaysSince(d.Today) * 10
	}
	switch n.Priority {
	case store.High:
		r -= 5
	case store.Medium:
		r -= 3
	case store.Low:
		r -= 1
	}
	switch {
	case n.Status == store.StatusDone:
		r += 2000
	case n.State == store.StateWaiting:
		r += 1000
	case n.State.Stopped():
		r -= 500
	}
	return r
}

// Agenda renders the agenda layout (prototype variant D).
func (p Painter) Agenda(sc Scope, w int) string {
	var b strings.Builder
	keep := func(pt *store.ProjectTree) bool { return sc.full(pt) }
	var leaves []Leaf
	for _, l := range p.D.Leaves(keep) {
		if l.N.ID == p.D.Running {
			b.WriteString(p.nowBanner(l, w) + "\n\n")
			continue
		}
		if p.D.Visible(l.N, false) {
			leaves = append(leaves, l)
		}
	}
	tagW := TagWidth(leaves, w)
	for _, bk := range buckets {
		var rows []Leaf
		for _, l := range leaves {
			days := 0
			if l.N.Due != nil {
				days = l.N.Due.DaysSince(p.D.Today)
			}
			if bk.match(p.D, l.N, days) {
				rows = append(rows, l)
			}
		}
		if len(rows) == 0 {
			continue
		}
		sort.SliceStable(rows, func(i, j int) bool { return p.D.rank(rows[i].N) < p.D.rank(rows[j].N) })
		b.WriteString(p.Section(bk.icon, bk.title, len(rows), bk.color(p.T), w) + "\n")
		for _, l := range rows {
			b.WriteString(p.AgendaRow(l, tagW, w) + "\n")
		}
		b.WriteString("\n")
	}
	b.WriteString(p.Rule(w) + "\n" + p.Footer(p.D.Counts(keep), w))
	return b.String()
}

// AgendaRow is a flat task row: status, title, dim parent path, chips, and the
// project tag on the right. Reports use it too.
func (p Painter) AgendaRow(l Leaf, tagW, w int) string {
	n := l.N
	ptag := PadTo(p.fg(p.Hue(l.PT)).Render("▍"+p.T.ProjectIcon(l.PT.Name)+" "+l.PT.Name), tagW)
	after := ""
	if l.Path != "" {
		after = p.fg(p.T.Dim).Render("  " + l.Path)
	}
	var meta string
	switch {
	case n.Status == store.StatusDone:
		meta = Join(p.AzChip(n), p.TimeChip(n), p.fg(p.T.DoneGreen).Render("done"))
	case n.State == store.StateWaiting:
		meta = Join(p.AzChip(n), p.fg(p.T.Dim).Render("after "+p.waitingAfter(n, false)))
	case n.State.Stopped():
		meta = p.LeafMeta(n, "")
	default:
		meta = Join(p.PriChip(n), p.TagChips(n), p.NotesChip(n), p.AzChip(n), p.DueChip(n), p.TimeChip(n))
	}
	return Line("  "+p.StatusIcon(n)+" ", n.Title, p.TitleStyle(n), after+"  "+meta, ptag, w)
}

func (p Painter) nowBanner(l Leaf, w int) string {
	n := l.N
	bar := p.T.Fg(p.T.AccentFg).Bg(p.T.AccentBg)
	ctx := " " + p.T.ProjectIcon(l.PT.Name) + " " + l.PT.Name
	if l.Path != "" {
		ctx += " › " + l.Path
	}
	if step, of := p.D.StepOf(n); step > 0 {
		ctx += fmt.Sprintf("  ·  step %d of %d", step, of)
	}
	if pw := p.PriWord(n); pw != "" {
		ctx += "  ·  " + pw
	}
	right := p.T.I(theme.Time) + " " + store.HM(p.D.info(n).SpentToday) + " today "
	head := " " + p.T.I(theme.Now) + " NOW  " + p.T.I(theme.Running) + " "
	title := Fit(n.Title, max(8, w-Width(head)-Width(right)-2))
	left := bar.Bold().Render(head + title + " ")
	ctx = Fit(ctx, max(0, w-Width(left)-Width(right)-1))
	gap := w - Width(left) - Width(ctx) - Width(right)
	return left + bar.Render(ctx+strings.Repeat(" ", max(1, gap))+right)
}

// Section is a heading with an icon, a count and a rule in one colour.
func (p Painter) Section(icon theme.Glyph, title string, count int, color theme.Color, w int) string {
	head := p.T.I(icon) + " " + title
	if count >= 0 {
		head += fmt.Sprintf("  %d", count)
	}
	head = p.fg(color).Bold().Render(Fit(head, w))
	return head + " " + p.fg(color).Faint().Render(strings.Repeat("─", max(0, w-Width(head)-1)))
}

// Leaf wraps any task as a flat row, with its parent path.
func (d *Data) Leaf(n *store.Node) Leaf {
	var titles []string
	for _, q := range d.Path(n) {
		titles = append(titles, q.Title)
	}
	return Leaf{N: n, PT: d.info(n).Project, Path: strings.Join(titles, " › ")}
}

// TagWidth sizes the project tag column for a set of rows.
func TagWidth(leaves []Leaf, w int) int {
	tagW := 0
	for _, l := range leaves {
		tagW = max(tagW, Width(l.PT.Name)+4)
	}
	return min(tagW, max(12, w/4))
}
