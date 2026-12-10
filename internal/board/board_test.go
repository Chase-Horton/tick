package board_test

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Chase-Horton/tick/internal/board"
	"github.com/Chase-Horton/tick/internal/store"
	"github.com/Chase-Horton/tick/internal/theme"
)

var update = flag.Bool("update", false, "rewrite golden files")

var now = time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)

func day(d int, hm string) time.Time {
	t, _ := time.Parse("15:04", hm)
	return time.Date(2026, 12, d, t.Hour(), t.Minute(), 0, 0, time.UTC)
}

func date(d int) *store.Date { x := store.Date{Year: 2026, Month: 12, Day: d}; return &x }

// Fixture builds the prototype's data set in a real store.
func Fixture(t *testing.T) (*store.Store, *board.Data) {
	t.Helper()
	s, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	ids := map[string]store.ID{}
	add := func(project, parent, title string, mod func(*store.NewTask)) {
		nt := store.NewTask{Project: project, Parent: ids[parent], Title: title}
		if mod != nil {
			mod(&nt)
		}
		task, err := s.Add(nt, day(1, "08:00"))
		if err != nil {
			t.Fatal(err)
		}
		ids[title] = task.ID
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	add("website-launch", "", "Backend", nil)
	add("", "Backend", "Rate limiter", nil)
	add("", "Backend", "API endpoints", func(n *store.NewTask) { n.Priority, n.Description = store.High, "Pricing call first." })
	add("", "Backend", "Auth", nil)
	add("", "Auth", "Login", nil)
	add("", "Auth", "Token refresh", func(n *store.NewTask) { n.Priority = store.Medium })
	add("website-launch", "", "Frontend", nil)
	add("", "Frontend", "Wireframes", func(n *store.NewTask) { n.Priority = store.Medium })
	add("", "Frontend", "Build pages", nil)
	add("website-launch", "", "Write launch email", func(n *store.NewTask) { n.Priority, n.Due, n.Tags = store.Low, date(8), []string{"comms"} })
	add("website-launch", "", "Review analytics plan", func(n *store.NewTask) { n.Due, n.Tags = date(9), []string{"data"} })
	add("acme-api", "", "Fix token refresh race", func(n *store.NewTask) {
		n.Priority, n.Due, n.Tags, n.Description = store.High, date(10), []string{"backend"}, "Repro in staging."
	})
	add("acme-api", "", "Upgrade Go to 1.25", func(n *store.NewTask) { n.Tags = []string{"chore"} })
	add("acme-api", "", "Load test checkout", nil)
	add("inbox", "", "Book dentist", nil)
	add("inbox", "", "Read Bubble Tea docs", func(n *store.NewTask) { n.Tags = []string{"learning"} })
	_, err = s.ToggleSequential(ids["Frontend"])
	must(err)
	_, err = s.Block(ids["Load test checkout"], "staging env down", day(3, "10:00"))
	must(err)
	_, err = s.Block(ids["API endpoints"], "waiting on business sign-off", day(6, "10:00"))
	must(err)
	must(s.Start(ids["Rate limiter"], day(9, "09:00")))
	_, _, err = s.Complete(ids["Rate limiter"], day(9, "10:05"))
	must(err)
	must(s.Start(ids["Wireframes"], day(9, "14:18")))
	sn, err := s.Load()
	must(err)
	return s, board.Build(sn, now, s.HasText)
}

var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		os.WriteFile(path, []byte(got), 0o644)
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("%s differs; got:\n%s", name, got)
	}
}

func TestGolden(t *testing.T) {
	_, d := Fixture(t)
	for _, th := range []string{"rich", "ansi"} {
		p := board.Painter{T: theme.New(th, "plain", true), D: d}
		golden(t, "tree-"+th+".ans", p.Tree(board.Scope{}, 100)+"\n")
		golden(t, "agenda-"+th+".ans", p.Agenda(board.Scope{}, 100)+"\n")
	}
}

// The layouts match the prototype's text for the same data.
func TestMatchesPrototype(t *testing.T) {
	_, d := Fixture(t)
	p := board.Painter{T: theme.New("rich", "plain", true), D: d}
	for name, got := range map[string]string{"B": p.Tree(board.Scope{}, 100), "D": p.Agenda(board.Scope{}, 100)} {
		want, err := os.ReadFile("testdata/prototype-" + name + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		got := strings.TrimRight(sgr.ReplaceAllString(got, ""), "\n") + "\n"
		gl, wl := strings.Split(got, "\n"), strings.Split(string(want), "\n")
		for i := range max(len(gl), len(wl)) {
			var g, w string
			if i < len(gl) {
				g = gl[i]
			}
			if i < len(wl) {
				w = wl[i]
			}
			if strings.TrimRight(g, " ") != strings.TrimRight(w, " ") {
				t.Errorf("%s line %d:\n got  %q\n want %q", name, i+1, g, w)
			}
		}
	}
}

func TestNoColorKeepsLayout(t *testing.T) {
	_, d := Fixture(t)
	color := board.Painter{T: theme.New("rich", "plain", true), D: d}
	plain := board.Painter{T: theme.New("rich", "plain", false), D: d}
	for _, w := range []int{60, 80, 120} {
		got := plain.Tree(board.Scope{}, w)
		if strings.Contains(got, "\x1b") {
			t.Fatal("NO_COLOR output has escapes")
		}
		if want := sgr.ReplaceAllString(color.Tree(board.Scope{}, w), ""); got != want {
			t.Errorf("width %d: plain layout differs from coloured layout", w)
		}
		for _, out := range []string{got, plain.Agenda(board.Scope{}, w)} {
			for _, line := range strings.Split(out, "\n") {
				if board.Width(line) > w {
					t.Errorf("width %d: line wraps: %q", w, line)
				}
			}
		}
	}
}

func TestNoIDs(t *testing.T) {
	s, d := Fixture(t)
	b, _ := s.Export()
	idRe := regexp.MustCompile(`"id":"([0-9a-z]{4})"`)
	for _, th := range []theme.Theme{theme.New("rich", "nerd", true), theme.New("ansi", "plain", false)} {
		p := board.Painter{T: th, D: d}
		out := p.Tree(board.Scope{}, 120) + p.Agenda(board.Scope{}, 120)
		for _, m := range idRe.FindAllStringSubmatch(string(b), -1) {
			if regexp.MustCompile(`\b` + m[1] + `\b`).MatchString(out) {
				t.Errorf("output shows id %s", m[1])
			}
		}
	}
}

func TestEstimates(t *testing.T) {
	s, d := Fixture(t)
	var login, token, auth store.ID
	for id, i := range d.Tasks {
		n := i.Node
		switch n.Title {
		case "Login":
			login = id
		case "Token refresh":
			token = id
		case "Auth":
			auth = id
		}
	}
	m45, m75 := 45, 75
	s.Update(login, store.Patch{Estimate: store.Some(&m45)}, now)
	s.Update(token, store.Patch{Estimate: store.Some(&m75)}, now)
	sn, _ := s.Load()
	d = board.Build(sn, now, nil)
	p := board.Painter{T: theme.New("rich", "plain", false), D: d}
	out := p.Tree(board.Scope{}, 100)
	for _, want := range []string{"Auth ○ 0/2  ◷ 0:00/2:00", "Login  ◷ 0:00/0:45", "Token refresh  ↑  ◷ 0:00/1:15"} {
		if !strings.Contains(out, want) {
			t.Errorf("tree lacks %q:\n%s", want, out)
		}
	}
	if d.Tasks[auth].Estimate != 120 {
		t.Errorf("parent estimate = %d, want the children's sum 120", d.Tasks[auth].Estimate)
	}
}

func TestAzureChip(t *testing.T) {
	s, d := Fixture(t)
	ids := map[string]store.ID{}
	for id, i := range d.Tasks {
		ids[i.Node.Title] = id
	}
	for title, card := range map[string]int{"Fix token refresh race": 4301, "Auth": 4310} {
		l := store.AzLink{Task: ids[title], Org: "https://dev.azure.com/acme", Project: "Shop", Card: card, URL: "u", BaseState: "Active", BaseTitle: title, SyncedAt: now}
		if err := s.LinkCard(l); err != nil {
			t.Fatal(err)
		}
	}
	sn, _ := s.Load()
	p := board.Painter{T: theme.New("rich", "plain", false), D: board.Build(sn, now, nil)}
	tree, agenda := p.Tree(board.Scope{}, 120), p.Agenda(board.Scope{}, 120)
	for _, want := range []string{"Fix token refresh race  ⇈  tomorrow  # backend  ◈ #4301", "Auth ○ 0/2  ◈ #4310"} {
		if !strings.Contains(tree, want) {
			t.Errorf("tree lacks %q:\n%s", want, tree)
		}
	}
	if !strings.Contains(agenda, "◈ #4301") {
		t.Errorf("agenda lacks the chip:\n%s", agenda)
	}
	if strings.Contains(tree+agenda, string(ids["Fix token refresh race"])) {
		t.Error("the chip shows a tk id")
	}
}
