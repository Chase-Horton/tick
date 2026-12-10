package main

import (
	"errors"
	"flag"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Chase-Horton/tick/internal/board"
	"github.com/Chase-Horton/tick/internal/store"
	"github.com/Chase-Horton/tick/internal/theme"
)

// reportArgs is what every report shares: the filter, -A, and the loaded board data.
type reportArgs struct {
	f    store.Filter
	all  bool
	sn   *store.Snapshot
	d    *board.Data
	p    board.Painter
	w    int
	rest []string
}

func (a *app) reportArgs(name string, args []string, extra func(*flag.FlagSet)) (*reportArgs, error) {
	f, rest, err := store.ParseFilter(args, a.today())
	if err != nil {
		return nil, err
	}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	all := fs.Bool("A", false, "")
	if extra != nil {
		extra(fs)
	}
	pos, err := parseArgs(fs, rest)
	if err != nil {
		return nil, err
	}
	if len(pos) > 0 {
		return nil, fmt.Errorf("tk %s: unknown argument %q; filters are project:<name> +tag -tag pri:h due:<date> due.before:<date>", name, pos[0])
	}
	sn, err := a.st.Load()
	if err != nil {
		return nil, err
	}
	d := board.Build(sn, a.now, a.st.HasText)
	return &reportArgs{f: f, all: *all, sn: sn, d: d, p: board.Painter{T: a.th, D: d}, w: a.width()}, nil
}

func (r *reportArgs) match(n *store.Node) bool {
	return r.f.Match(n.Task, r.d.Tasks[n.ID].Project.Name)
}

func (r *reportArgs) rows(b *strings.Builder, ns []*store.Node) {
	leaves := make([]board.Leaf, len(ns))
	for i, n := range ns {
		leaves[i] = r.d.Leaf(n)
	}
	tagW := board.TagWidth(leaves, r.w)
	for _, l := range leaves {
		b.WriteString(r.p.AgendaRow(l, tagW, r.w) + "\n")
	}
}

// limit cuts a list to 20 rows unless -A, saying how many were left out.
func (r *reportArgs) limit(b *strings.Builder, ns []*store.Node) {
	shown := ns
	if !r.all && len(ns) > 20 {
		shown = ns[:20]
	}
	r.rows(b, shown)
	if len(shown) < len(ns) {
		b.WriteString(r.p.T.Fg(r.p.T.Dim).Render(fmt.Sprintf("  … %d more (-A shows all)", len(ns)-len(shown))) + "\n")
	}
}

func (a *app) print(s string) error {
	_, err := fmt.Fprint(a.out, s)
	return err
}

// walkAll visits every task in project and tree order.
func (r *reportArgs) walkAll(fn func(n *store.Node)) {
	for _, pt := range r.d.Trees {
		store.Walk(pt.Roots, func(n *store.Node, _ int) bool { fn(n); return true })
	}
}

func (a *app) next(args []string) error {
	r, err := a.reportArgs("next", args, nil)
	if err != nil {
		return err
	}
	ranked := store.Next(r.d.Trees, r.d.Running, r.f, a.now)
	ns := make([]*store.Node, len(ranked))
	for i, k := range ranked {
		ns[i] = k.Node
	}
	var b strings.Builder
	b.WriteString(r.p.Section(theme.Now, "Next", len(ns), a.th.Peach, r.w) + "\n")
	r.limit(&b, ns)
	return a.print(b.String())
}

func (a *app) active(args []string) error {
	r, err := a.reportArgs("active", args, nil)
	if err != nil {
		return err
	}
	last := map[store.ID]time.Time{}
	for _, s := range r.sn.Clock.Sessions {
		end := a.now
		if s.End != nil {
			end = *s.End
		}
		last[s.Task] = end
	}
	var ns []*store.Node
	r.walkAll(func(n *store.Node) {
		if _, worked := last[n.ID]; worked && n.Status.Active() && len(n.Children) == 0 && r.match(n) {
			ns = append(ns, n)
		}
	})
	sort.SliceStable(ns, func(i, j int) bool { return last[ns[i].ID].After(last[ns[j].ID]) })
	var b strings.Builder
	b.WriteString(r.p.Section(theme.Running, "Active", len(ns), a.th.Sky, r.w) + "\n")
	r.limit(&b, ns)
	return a.print(b.String())
}

func (a *app) overdue(args []string) error {
	r, err := a.reportArgs("overdue", args, nil)
	if err != nil {
		return err
	}
	var ns []*store.Node
	r.walkAll(func(n *store.Node) {
		if n.Status.Active() && n.Due != nil && n.Due.Before(a.today()) && r.match(n) {
			ns = append(ns, n)
		}
	})
	sort.SliceStable(ns, func(i, j int) bool { return ns[i].Due.Before(*ns[j].Due) })
	var b strings.Builder
	b.WriteString(r.p.Section(theme.Overdue, "Overdue", len(ns), a.th.Red, r.w) + "\n")
	r.limit(&b, ns)
	return a.print(b.String())
}

// completed groups done tasks by the day they were finished, newest first:
// the last 14 days, or everything with -A.
func (a *app) completed(args []string) error {
	r, err := a.reportArgs("completed", args, nil)
	if err != nil {
		return err
	}
	since := a.today().AddDays(-13)
	byDay := map[store.Date][]*store.Node{}
	r.walkAll(func(n *store.Node) {
		at, ok := r.d.DoneAt[n.ID]
		if n.Status != store.StatusDone || !ok || !r.match(n) {
			return
		}
		if day := store.DateOf(at.In(a.now.Location())); r.all || !day.Before(since) {
			byDay[day] = append(byDay[day], n)
		}
	})
	days := make([]store.Date, 0, len(byDay))
	for d := range byDay {
		days = append(days, d)
	}
	sort.Slice(days, func(i, j int) bool { return days[j].Before(days[i]) })
	var b strings.Builder
	if len(days) == 0 {
		b.WriteString(r.p.Section(theme.Done, "Completed", 0, a.th.DoneGreen, r.w) + "\n")
	}
	for i, d := range days {
		if i > 0 {
			b.WriteString("\n")
		}
		title := d.Weekday() + " " + d.String()
		switch a.today().DaysSince(d) {
		case 0:
			title = "Today"
		case 1:
			title = "Yesterday"
		}
		b.WriteString(r.p.Section(theme.Done, title, len(byDay[d]), a.th.DoneGreen, r.w) + "\n")
		r.rows(&b, byDay[d])
	}
	return a.print(b.String())
}

func (a *app) projects(args []string) error {
	r, err := a.reportArgs("projects", args, nil)
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, pt := range r.d.Trees {
		var open, blocked int
		var logged time.Duration
		var est int
		matched := false
		store.Walk(pt.Roots, func(n *store.Node, _ int) bool {
			if !r.match(n) {
				return true
			}
			matched = true
			if len(n.Children) == 0 && n.Status.Active() {
				open++
				if n.State.Stopped() {
					blocked++
				}
			}
			return true
		})
		for _, n := range pt.Roots {
			if r.match(n) {
				logged += r.d.Tasks[n.ID].Spent
				est += r.d.Tasks[n.ID].Estimate
			}
		}
		if !matched && !r.f.Empty() {
			continue
		}
		b.WriteString(r.p.ProjectHeader(pt, r.w) + "\n")
		parts := []string{a.th.Fg(a.th.Sub).Render(fmt.Sprintf("%d open", open))}
		if blocked > 0 {
			parts = append(parts, a.th.Fg(a.th.Red).Render(fmt.Sprintf("%d blocked", blocked)))
		}
		t := store.HM(logged)
		if est > 0 {
			t += "/" + store.HM(time.Duration(est)*time.Minute)
		}
		parts = append(parts, a.th.Fg(a.th.Sky).Render(a.th.I(theme.Time)+" "+t))
		b.WriteString("   " + strings.Join(parts, a.th.Fg(a.th.Faint).Render(" · ")) + "\n")
	}
	return a.print(b.String())
}

// bar draws n cells of a block in one colour.
func (a *app) bar(n int, c theme.Color) string { return a.th.Fg(c).Render(strings.Repeat("■", n)) }

func scale(v, most, cells int) int {
	if most == 0 || v == 0 {
		return 0
	}
	return max(1, v*cells/most)
}

func (a *app) history(args []string) error {
	r, err := a.reportArgs("history", args, nil)
	if err != nil {
		return err
	}
	weeks := store.History(r.sn.Tasks, r.d.DoneAt, a.names(r.sn), r.f, a.now, 8)
	most := 0
	for _, wk := range weeks {
		most = max(most, wk.Created, wk.Done)
	}
	cells := max(4, (r.w-40)/2)
	var b strings.Builder
	b.WriteString(r.p.Section(theme.Week, "History, by week", -1, a.th.Yellow, r.w) + "\n")
	for _, wk := range weeks {
		created := fmt.Sprintf("%3d added ", wk.Created) + a.bar(scale(wk.Created, most, cells), a.th.Blue)
		done := fmt.Sprintf("%3d done ", wk.Done) + a.bar(scale(wk.Done, most, cells), a.th.DoneGreen)
		b.WriteString("  " + a.dim(wk.Start.Weekday()+" "+wk.Start.String()) + "  " + board.PadTo(created, cells+11) + "  " + done + "\n")
	}
	return a.print(b.String())
}

func (a *app) burndown(args []string) error {
	r, err := a.reportArgs("burndown", args, nil)
	if err != nil {
		return err
	}
	days := store.Burndown(r.sn.Tasks, r.d.DoneAt, a.names(r.sn), r.f, a.now, 14)
	most := 0
	for _, d := range days {
		most = max(most, d.Open)
	}
	var b strings.Builder
	b.WriteString(r.p.Section(theme.Later, "Open tasks, last 14 days", -1, a.th.Blue, r.w) + "\n")
	for _, d := range days {
		b.WriteString("  " + a.dim(d.Day.Weekday()+" "+d.Day.String()) + fmt.Sprintf("  %4d ", d.Open) + a.bar(scale(d.Open, most, r.w-24), a.th.Blue) + "\n")
	}
	return a.print(b.String())
}

// blocked lists each blocked task and the red groups and project it holds up.
func (a *app) blocked(args []string) error {
	r, err := a.reportArgs("blocked", args, nil)
	if err != nil {
		return err
	}
	holds := store.Holds(r.d.Trees, r.f)
	var b strings.Builder
	b.WriteString(r.p.Section(theme.Blocked, "Blocked", len(holds), a.th.Red, r.w) + "\n")
	leaves := make([]board.Leaf, len(holds))
	for i, h := range holds {
		leaves[i] = r.d.Leaf(h.Node)
	}
	tagW := board.TagWidth(leaves, r.w)
	for i, h := range holds {
		b.WriteString(r.p.AgendaRow(leaves[i], tagW, r.w) + "\n")
		var up []string
		for _, g := range h.Groups {
			up = append(up, g.Title)
		}
		if h.HoldsUp {
			up = append(up, "project "+h.Project.Name)
		}
		if len(up) > 0 {
			b.WriteString(board.Fit("      "+a.th.Fg(a.th.RedDim).Render("╰ holds up ")+a.dim(strings.Join(up, ", ")), r.w) + "\n")
		}
	}
	return a.print(b.String())
}

func (a *app) names(sn *store.Snapshot) map[store.ID]string {
	names := map[store.ID]string{}
	for _, p := range sn.Projects {
		names[p.ID] = p.Name
	}
	return names
}

func (a *app) timeReport(args []string) error {
	var week, month *bool
	var byName *string
	r, err := a.reportArgs("time", args, func(fs *flag.FlagSet) {
		week = fs.Bool("week", false, "")
		month = fs.Bool("month", false, "")
		byName = fs.String("by", "project", "")
	})
	if err != nil {
		return err
	}
	if *week && *month {
		return errors.New("usage: tk time [--week|--month] [--by task|project|day] [filters]")
	}
	by, ok := map[string]store.By{"task": store.ByTask, "project": store.ByProject, "day": store.ByDay}[*byName]
	if !ok {
		return fmt.Errorf("--by takes task, project or day, not %q", *byName)
	}
	from, to, label := a.period(*week, *month)
	sessions := r.sn.Clock.Sessions
	if !r.f.Empty() {
		sessions = nil
		for _, s := range r.sn.Clock.Sessions {
			if i := r.d.Tasks[s.Task]; i != nil && r.match(i.Node) {
				sessions = append(sessions, s)
			}
		}
	}
	rows := store.TimeReport(sessions, r.sn.Owners(), from, to, by, a.now)
	var b strings.Builder
	b.WriteString(r.p.Section(theme.Time, label, -1, a.th.Sky, r.w) + "\n")
	var total time.Duration
	for _, row := range rows {
		key := row.Key
		switch by {
		case store.ByTask:
			key = "(deleted)"
			if i := r.d.Tasks[store.ID(row.Key)]; i != nil {
				key = i.Node.Title
				if i.Estimate > 0 {
					key += a.dim(fmt.Sprintf("  %s logged of %s", store.HM(i.Spent), store.HM(time.Duration(i.Estimate)*time.Minute)))
				}
			}
		case store.ByProject:
			if p, ok := r.sn.ProjectNamed(row.Key); ok {
				key = a.th.Fg(a.th.ProjectHue(p.Name, p.Position)).Render(p.Name)
			}
		}
		fmt.Fprintf(&b, "%7s  %s\n", a.th.Fg(a.th.Sky).Render(store.HM(row.Dur)), key)
		total += row.Dur
	}
	fmt.Fprintf(&b, "%7s  %s\n", a.th.Plain().Bold().Render(store.HM(total)), a.th.Plain().Bold().Render("total"))
	return a.print(b.String())
}

// period is today, this week from Monday, or this month, in local time.
func (a *app) period(week, month bool) (from, to time.Time, label string) {
	y, m, d := a.now.Date()
	loc := a.now.Location()
	from = time.Date(y, m, d, 0, 0, 0, 0, loc)
	to = from.AddDate(0, 0, 1)
	label = from.Format("Mon 2006-01-02")
	switch {
	case week:
		from = from.AddDate(0, 0, -(int(from.Weekday())+6)%7)
		to = from.AddDate(0, 0, 7)
		label = "week of " + from.Format("2006-01-02")
	case month:
		from = time.Date(y, m, 1, 0, 0, 0, 0, loc)
		to = from.AddDate(0, 1, 0)
		label = from.Format("January 2006")
	}
	return from, to, label
}
