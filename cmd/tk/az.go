package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Chase-Horton/tick/internal/az"
	"github.com/Chase-Horton/tick/internal/board"
	"github.com/Chase-Horton/tick/internal/store"
	"github.com/Chase-Horton/tick/internal/theme"
)

const azUsage = `usage: tk az <command>
  ls                           your open cards
  new <card#>... [-p project]  create tasks from cards
  link <card#> <task>          link an existing task
  unlink <task>
  status                       what tk az sync would push and pull
  sync [--dry-run] [--ours[=field]] [--theirs[=field]]
                               fields: title, state, desc
  open [task]                  open the card; no task opens the running task's`

func (a *app) az(args []string) error {
	if len(args) == 0 {
		return errors.New(azUsage)
	}
	cmds := map[string]func([]string) error{
		"ls": a.azLs, "new": a.azNew, "link": a.azLink, "unlink": a.azUnlink,
		"status": a.azStatus, "sync": a.azSync, "open": a.azOpen,
	}
	fn, ok := cmds[args[0]]
	if !ok {
		return fmt.Errorf("unknown az command %q\n%s", args[0], azUsage)
	}
	return fn(args[1:])
}

func parseCard(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimPrefix(s, "#"))
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%q is not a card number", s)
	}
	return n, nil
}

// azLinks is the client and the links in its organization and project.
func (a *app) azLinks() (*az.Client, []store.AzLink, error) {
	c, err := az.New()
	if err != nil {
		return nil, nil, err
	}
	all, err := a.st.AzLinks()
	if err != nil {
		return nil, nil, err
	}
	var ls []store.AzLink
	for _, l := range all {
		if l.Org == c.Org && l.Project == c.Project {
			ls = append(ls, l)
		}
	}
	return c, ls, nil
}

func (a *app) card(n int) string { return a.dim("#" + strconv.Itoa(n)) }

func (a *app) azLs(args []string) error {
	if len(args) > 0 {
		return errors.New("usage: tk az ls")
	}
	c, links, err := a.azLinks()
	if err != nil {
		return err
	}
	remote, _, err := c.Fetch(context.Background(), nil, a.cfg.Az)
	if err != nil {
		return err
	}
	if len(remote.Mine) == 0 {
		fmt.Fprintf(a.out, "no open cards assigned to you in %s/%s\n", c.OrgName(), c.Project)
		return nil
	}
	task := map[int]store.ID{}
	for _, l := range links {
		task[l.Card] = l.Task
	}
	w := 0
	for _, id := range remote.Mine {
		w = max(w, board.Width(remote.Cards[id].Title))
	}
	w = min(w, 40)
	for _, id := range remote.Mine {
		cd := remote.Cards[id]
		line := a.th.Fg(a.th.Sky).Render(a.th.I(theme.Azure)) + " " + a.card(id) + " " + board.PadTo(cd.Title, w) + "  " + cd.State + a.dim(" · "+cd.Type)
		if t, ok := task[id]; ok {
			line += "  " + a.dim("linked: "+a.title(t))
		}
		fmt.Fprintln(a.out, line)
	}
	return nil
}

func (a *app) azNew(args []string) error {
	fs := flag.NewFlagSet("az new", flag.ContinueOnError)
	project := fs.String("p", "", "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return errors.New("usage: tk az new <card#>... [-p project]")
	}
	var ids []int
	for _, s := range pos {
		n, err := parseCard(s)
		if err != nil {
			return err
		}
		ids = append(ids, n)
	}
	c, err := az.New()
	if err != nil {
		return err
	}
	cards, err := c.Cards(context.Background(), ids)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, ok := cards[id]; !ok {
			return fmt.Errorf("no card #%d in %s/%s", id, c.OrgName(), c.Project)
		}
	}
	name := *project
	if name == "" {
		name, _ = a.linked()
	}
	if name == "" {
		if name, err = a.askProject(); err != nil {
			return err
		}
	}
	if !store.ValidProjectName(name) {
		return fmt.Errorf("bad project name %q", name)
	}
	for _, id := range ids {
		cd := cards[id]
		body := az.Markdown(cd.Description)
		l := store.AzLink{Org: c.Org, Project: c.Project, Card: id, URL: c.CardURL(id),
			BaseRev: cd.Rev, BaseState: cd.State, BaseTitle: cd.Title, SyncedAt: a.now,
			BaseDesc: az.Hash(cd.Description), BaseBody: az.Hash(body)}
		nt := store.NewTask{Project: name, Title: cd.Title, Description: body, Card: &l}
		if _, err := a.st.Add(nt, a.now); err != nil {
			return fmt.Errorf("#%d: %w", id, err)
		}
		fmt.Fprintf(a.out, "added %s (%s) from %s\n", cd.Title, name, a.card(id))
	}
	return nil
}

// askProject reads a project name from stdin; an empty answer is inbox.
func (a *app) askProject() (string, error) {
	sn, err := a.st.Load()
	if err != nil {
		return "", err
	}
	names := make([]string, len(sn.Projects))
	for i, p := range sn.Projects {
		names[i] = p.Name
	}
	if len(names) > 0 {
		fmt.Fprintln(a.errw, a.dim("projects: "+strings.Join(names, " ")))
	}
	fmt.Fprint(a.errw, "project [inbox]: ")
	line, _ := a.in.ReadString('\n')
	if line = strings.TrimSpace(line); line != "" {
		return line, nil
	}
	return "inbox", nil
}

func (a *app) azLink(args []string) error {
	if len(args) < 2 {
		return errors.New("usage: tk az link <card#> <task>")
	}
	id, err := parseCard(args[0])
	if err != nil {
		return err
	}
	_, n, err := a.pick(args[1:])
	if err != nil {
		return err
	}
	c, err := az.New()
	if err != nil {
		return err
	}
	cards, err := c.Cards(context.Background(), []int{id})
	if err != nil {
		return err
	}
	cd, ok := cards[id]
	if !ok {
		return fmt.Errorf("no card #%d in %s/%s", id, c.OrgName(), c.Project)
	}
	// The base is the card's state with the task's title and no text on
	// either side: the first sync takes the card's title, fills whichever
	// side is empty, and calls two different texts a conflict.
	l := store.AzLink{Task: n.ID, Org: c.Org, Project: c.Project, Card: id, URL: c.CardURL(id),
		BaseRev: cd.Rev, BaseState: cd.State, BaseTitle: n.Title, SyncedAt: a.now}
	if err := a.st.LinkCard(l); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "linked %s to %s %s\n", n.Title, a.card(id), cd.Title)
	return nil
}

func (a *app) azUnlink(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: tk az unlink <task>")
	}
	_, n, err := a.pick(args)
	if err != nil {
		return err
	}
	l, err := a.st.UnlinkCard(n.ID)
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("%s is not linked to a card", n.Title)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "unlinked %s from %s\n", n.Title, a.card(l.Card))
	return nil
}

func (a *app) azOpen(args []string) error {
	var id store.ID
	if len(args) == 0 {
		c, err := a.st.Timer()
		if err != nil {
			return err
		}
		if c.Running == nil {
			return errors.New("no timer is running; name a task: tk az open <task>")
		}
		id = c.Running.Task
	} else {
		_, n, err := a.pick(args)
		if err != nil {
			return err
		}
		id = n.ID
	}
	l, ok, err := a.st.AzLinkOf(id)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%s is not linked to a card", a.title(id))
	}
	if err := az.OpenURL(l.URL); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "opened %s %s\n", a.card(l.Card), a.title(id))
	return nil
}

// azState reads both sides and plans with res.
type azState struct {
	c       *az.Client
	links   []store.AzLink
	local   map[store.ID]az.Local
	remote  az.Remote
	changes []az.Change
}

func (a *app) azRead(res az.Resolution) (*azState, error) {
	c, links, err := a.azLinks()
	if err != nil {
		return nil, err
	}
	v, err := a.load()
	if err != nil {
		return nil, err
	}
	local, err := a.azLocal(v, links)
	if err != nil {
		return nil, err
	}
	cards := make([]int, len(links))
	for i, l := range links {
		cards[i] = l.Card
	}
	remote, states, err := c.Fetch(context.Background(), cards, a.cfg.Az)
	if err != nil {
		return nil, err
	}
	return &azState{c: c, links: links, local: local, remote: remote, changes: az.Plan(links, local, remote, states, res)}, nil
}

// azLocal is each linked task as Plan sees it: its title, status, file body,
// latest start and open subtasks, the last two counting every descendant.
func (a *app) azLocal(v *view, links []store.AzLink) (map[store.ID]az.Local, error) {
	starts := map[store.ID]time.Time{}
	for _, s := range v.Clock.Sessions {
		if s.Start.After(starts[s.Task]) {
			starts[s.Task] = s.Start
		}
	}
	out := map[store.ID]az.Local{}
	for _, l := range links {
		n := v.nodes[l.Task]
		if n == nil {
			continue
		}
		body, err := a.st.Body(n.ID)
		if err != nil {
			return nil, err
		}
		loc := az.Local{Title: n.Title, Status: n.Status, Reason: v.Reason[n.ID], Body: body}
		store.Walk([]*store.Node{n}, func(x *store.Node, _ int) bool {
			if t := starts[x.ID]; t.After(loc.LastStart) {
				loc.LastStart = t
			}
			if x != n && x.Status.Active() {
				loc.OpenSubtasks++
			}
			return true
		})
		out[l.Task] = loc
	}
	return out, nil
}

func ago(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case t.IsZero():
		return "never"
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
	return fmt.Sprintf("%dd ago", int(d.Hours()/24))
}

const conflictHead = "Conflicts (tk az sync --ours[=field] | --theirs[=field]):"

func (a *app) azStatus(args []string) error {
	if len(args) > 0 {
		return errors.New("usage: tk az status")
	}
	s, err := a.azRead(az.Resolution{})
	if err != nil {
		return err
	}
	var last time.Time
	for _, l := range s.links {
		if l.SyncedAt.After(last) {
			last = l.SyncedAt
		}
	}
	fmt.Fprintf(a.out, "Azure: %s/%s · %d linked · last sync %s\n", s.c.OrgName(), s.c.Project, len(s.links), ago(last, a.now))
	sections := []struct {
		head  string
		kinds []az.Kind
	}{
		{"Changes to push (tk az sync):", []az.Kind{az.Push}},
		{"Changes to pull:", []az.Kind{az.Pull, az.Deleted, az.Reassigned}},
		{conflictHead, []az.Kind{az.Conflict}},
		{"Untracked cards assigned to you (tk az new <card#>):", []az.Kind{az.Untracked}},
	}
	w := a.titleWidth(s.changes)
	printed := false
	for _, sec := range sections {
		var lines []string
		for _, g := range groups(s.changes) {
			if slices.Contains(sec.kinds, g[0].Kind) {
				lines = append(lines, a.changeLine(g, w))
			}
		}
		if len(lines) == 0 {
			continue
		}
		if !printed {
			fmt.Fprintln(a.out)
		}
		printed = true
		fmt.Fprintln(a.out, a.th.Plain().Bold().Render(sec.head))
		for _, l := range lines {
			fmt.Fprintln(a.out, "  "+l)
		}
	}
	if !printed {
		fmt.Fprintln(a.out, "nothing to sync")
	}
	return nil
}

// groups splits changes into one group per card and kind, each a line of
// status: cards in plan order, and a card's pushes before its pulls and
// conflicts.
func groups(cs []az.Change) [][]az.Change {
	type key struct {
		card int
		kind az.Kind
	}
	at := map[key]int{}
	var out [][]az.Change
	for _, c := range cs {
		k := key{c.Card, c.Kind}
		if i, ok := at[k]; ok {
			out[i] = append(out[i], c)
			continue
		}
		at[k] = len(out)
		out = append(out, []az.Change{c})
	}
	first := map[int]int{}
	for i, g := range out {
		if _, ok := first[g[0].Card]; !ok {
			first[g[0].Card] = i
		}
	}
	slices.SortStableFunc(out, func(a, b []az.Change) int {
		if c := first[a[0].Card] - first[b[0].Card]; c != 0 {
			return c
		}
		return int(a[0].Kind) - int(b[0].Kind)
	})
	return out
}

func (a *app) titleWidth(cs []az.Change) int {
	w := 0
	for _, c := range cs {
		w = max(w, board.Width(c.Title))
	}
	return min(w, 36)
}

// changeLine is one line of status or sync for one card and one kind: an
// arrow, the card, its title and the fields that changed.
func (a *app) changeLine(g []az.Change, w int) string {
	c := g[0]
	mark := map[az.Kind]string{
		az.Push: a.th.Fg(a.th.Peach).Render("↑"), az.Pull: a.th.Fg(a.th.Sky).Render("↓"),
		az.Conflict: a.th.Fg(a.th.Red).Bold().Render("!"), az.Deleted: a.th.Fg(a.th.Sky).Render("↓"), az.Reassigned: a.th.Fg(a.th.Sky).Render("↓"),
	}[c.Kind]
	head := mark + " " + a.card(c.Card) + " " + board.PadTo(c.Title, w) + "  "
	switch c.Kind {
	case az.Deleted:
		return head + a.th.Fg(a.th.Red).Render("deleted in Azure") + "   " + a.dim("tk az unlink to drop the link")
	case az.Reassigned:
		return head + "assigned to someone else in Azure, tk task left alone"
	case az.Untracked:
		return "  " + a.card(c.Card) + " " + board.PadTo(c.Title, w) + "  " + c.To + a.dim(" · "+c.Note)
	}
	var fields, notes []string
	for _, c := range g {
		fields = append(fields, fieldText(c))
		if c.Note != "" {
			notes = append(notes, c.Note)
		}
	}
	line := head + strings.Join(fields, ", ")
	if len(notes) > 0 {
		line += "   " + a.dim(strings.Join(notes, " · "))
	}
	return line
}

// fieldText is one field of a change line.
func fieldText(c az.Change) string {
	switch {
	case c.Kind == az.Conflict && c.Field == az.FieldTitle:
		return fmt.Sprintf("title (tk: %q · Azure: %q)", c.To, c.From)
	case c.Kind == az.Conflict && c.Field == az.FieldState:
		return "state (tk: " + c.Tk.String() + " · Azure: " + c.From + ")"
	case c.Kind == az.Conflict:
		return "description (edited on both sides)"
	case c.Field == az.FieldState:
		return "state " + c.From + " → " + c.To
	case c.Field == az.FieldDesc:
		return fmt.Sprintf("description (+%d −%d)", c.Added, c.Removed)
	}
	return "title"
}

// sideFlag is --ours or --theirs: bare, it settles every field; with
// =<field>, that field.
type sideFlag struct {
	all    bool
	fields []az.Field
	bad    string // a value that names no field
}

func (f *sideFlag) IsBoolFlag() bool { return true }
func (f *sideFlag) String() string   { return "" }
func (f *sideFlag) Set(v string) error {
	switch v {
	case "true":
		f.all = true
		return nil
	case "false":
		return nil
	}
	if fd, ok := az.ParseField(v); ok {
		f.fields = append(f.fields, fd)
	} else {
		f.bad = v
	}
	return nil
}

const syncUsage = "usage: tk az sync [--dry-run] [--ours[=field]] [--theirs[=field]]; fields: title, state, desc"

// resolution combines --ours and --theirs. A named field wins over a bare
// flag; a field named on both sides is an error.
func resolution(ours, theirs sideFlag) (az.Resolution, error) {
	var res az.Resolution
	for _, f := range []sideFlag{ours, theirs} {
		if f.bad != "" {
			return res, fmt.Errorf("unknown field %q: use title, state or desc", f.bad)
		}
	}
	if ours.all && theirs.all {
		return res, errors.New(syncUsage)
	}
	for f := range res {
		switch {
		case ours.all:
			res[f] = az.Ours
		case theirs.all:
			res[f] = az.Theirs
		}
	}
	named := map[az.Field]bool{}
	for _, side := range []struct {
		flag sideFlag
		s    az.Side
	}{{ours, az.Ours}, {theirs, az.Theirs}} {
		for _, f := range side.flag.fields {
			if named[f] && res[f] != side.s {
				return res, fmt.Errorf("--ours=%s and --theirs=%s disagree", f, f)
			}
			named[f], res[f] = true, side.s
		}
	}
	return res, nil
}

func (a *app) azSync(args []string) error {
	fs := flag.NewFlagSet("az sync", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "")
	var ours, theirs sideFlag
	fs.Var(&ours, "ours", "")
	fs.Var(&theirs, "theirs", "")
	if pos, err := parseArgs(fs, args); err != nil || len(pos) > 0 {
		return errors.New(syncUsage)
	}
	res, err := resolution(ours, theirs)
	if err != nil {
		return err
	}
	s, err := a.azRead(res)
	if err != nil {
		return err
	}
	byCard := map[int][]az.Change{}
	for _, c := range s.changes {
		byCard[c.Card] = append(byCard[c.Card], c)
	}
	w := a.titleWidth(s.changes)
	var conflicts []string
	for _, g := range groups(s.changes) {
		if g[0].Kind == az.Conflict {
			conflicts = append(conflicts, a.changeLine(g, w))
		}
	}
	synced := 0
	for _, l := range s.links {
		cs := byCard[l.Card]
		if len(cs) > 0 && (cs[0].Kind == az.Deleted || cs[0].Kind == az.Reassigned) {
			continue
		}
		var lines []string
		for _, g := range groups(cs) {
			if g[0].Writes() {
				lines = append(lines, a.changeLine(g, w))
			}
		}
		if *dry {
			if len(lines) > 0 {
				fmt.Fprintln(a.out, strings.Join(lines, "\n"))
				synced++
			}
			continue
		}
		ok, err := a.syncCard(s, l, cs)
		if err != nil {
			return err
		}
		if !ok {
			title := s.remote.Cards[l.Card].Title
			conflicts = append(conflicts, a.th.Fg(a.th.Red).Bold().Render("!")+" "+a.card(l.Card)+" "+board.PadTo(title, w)+"  changed in Azure during the sync; run tk az sync again")
			continue
		}
		if len(lines) > 0 {
			fmt.Fprintln(a.out, strings.Join(lines, "\n"))
			synced++
		}
	}
	switch {
	case *dry:
		fmt.Fprintf(a.out, "dry run: %d %s to sync, nothing written\n", synced, plural(synced, "card"))
	case synced == 0:
		fmt.Fprintln(a.out, "nothing to sync")
	default:
		fmt.Fprintf(a.out, "synced %d %s\n", synced, plural(synced, "card"))
	}
	if len(conflicts) > 0 {
		fmt.Fprintln(a.out, a.th.Plain().Bold().Render(conflictHead))
		for _, l := range conflicts {
			fmt.Fprintln(a.out, "  "+l)
		}
	}
	return nil
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// syncCard brings one linked card and its task in step: one PATCH to Azure
// for the pushed fields, then the pulled fields on the tk side, then the new
// base. A card with nothing to write still gets its base moved when both
// sides changed a field to the same value. It reports false, writing
// nothing, when the card changed in Azure since it was read.
func (a *app) syncCard(s *azState, l store.AzLink, cs []az.Change) (bool, error) {
	read := s.remote.Cards[l.Card]
	loc := s.local[l.Task]
	var e az.Edit
	comment := ""
	writes := false
	for _, c := range cs {
		if c.Kind != az.Push {
			writes = writes || c.Kind == az.Pull
			continue
		}
		writes = true
		switch c.Field {
		case az.FieldTitle:
			e.Title = &loc.Title
		case az.FieldState:
			e.State = &c.To
			if c.Tk == az.Blocked && loc.Reason != "" {
				comment = "Blocked in tk: " + loc.Reason
			}
		case az.FieldDesc:
			h := az.HTML(loc.Body)
			e.Description = &h
		}
	}
	ctx := context.Background()
	after := read
	if e != (az.Edit{}) {
		var err error
		if after, err = s.c.Update(ctx, read, e); errors.Is(err, az.ErrStale) {
			return false, nil
		} else if err != nil {
			return false, fmt.Errorf("#%d: %w", l.Card, err)
		}
		if comment != "" {
			if err := s.c.Comment(ctx, l.Card, comment); err != nil {
				fmt.Fprintf(a.errw, "tk: warning: #%d: the block reason did not post: %v\n", l.Card, err)
			}
		}
	}
	body := loc.Body
	for _, c := range cs {
		if c.Kind != az.Pull {
			continue
		}
		switch c.Field {
		case az.FieldTitle:
			if err := a.st.Rename(l.Task, c.To, a.now); err != nil {
				return false, err
			}
		case az.FieldState:
			if err := a.adopt(l.Task, loc, c.Theirs); err != nil {
				return false, err
			}
		case az.FieldDesc:
			if err := a.st.SetBody(l.Task, az.Markdown(read.Description)); err != nil {
				return false, err
			}
			var err error
			if body, err = a.st.Body(l.Task); err != nil {
				return false, err
			}
		}
	}
	next, moved := az.Next(l, after, body, cs, a.now)
	if !writes && !moved {
		return true, nil
	}
	return true, a.st.SetAzBase(next)
}

// adopt sets a task's status to a card's level: open or in progress unblocks
// or reopens it, blocked blocks it, done and cancelled close the task alone,
// leaving its subtasks as they are.
func (a *app) adopt(id store.ID, loc az.Local, lv az.Level) error {
	switch {
	case lv == az.Done || lv == az.Cancelled:
		st := map[az.Level]store.Status{az.Done: store.StatusDone, az.Cancelled: store.StatusCancelled}[lv]
		_, err := a.st.Finish(id, st, a.now)
		return err
	case lv == az.Blocked && loc.Status != store.StatusBlocked:
		if !loc.Status.Active() {
			if err := a.st.Reopen([]store.ID{id}, a.now); err != nil {
				return err
			}
		}
		_, err := a.st.Block(id, "blocked in Azure", a.now)
		return err
	case (lv == az.Open || lv == az.Started) && loc.Status == store.StatusBlocked:
		_, err := a.st.Unblock(id, a.now)
		return err
	case lv == az.Open || lv == az.Started:
		return a.st.Reopen([]store.ID{id}, a.now)
	}
	return nil
}
