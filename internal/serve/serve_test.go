package serve_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Chase-Horton/tick/internal/serve"
	"github.com/Chase-Horton/tick/internal/store"
)

const token = "0123456789abcdef0123456789abcdef"

type client struct {
	t    *testing.T
	base string
}

// start runs a server on a random loopback port over a fresh store.
func start(t *testing.T) (*client, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	srv, err := serve.New(serve.Options{Store: st, Token: token, Poll: 20 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	l, err := serve.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(l)
	t.Cleanup(func() { l.Close() })
	return &client{t, "http://" + l.Addr().String()}, dir
}

// do sends a request with the token and decodes the JSON answer into out.
func (c *client) do(method, path string, body any, out any) int {
	c.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, r)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if out != nil && len(b) > 0 {
		if err := json.Unmarshal(b, out); err != nil {
			c.t.Fatalf("%s %s: %v in %s", method, path, err, b)
		}
	}
	return res.StatusCode
}

type task struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	ProjectName string   `json:"project_name"`
	Status      string   `json:"status"`
	State       string   `json:"state"`
	Priority    *string  `json:"priority"`
	Due         *string  `json:"due"`
	Estimate    *int     `json:"estimate"`
	Tags        []string `json:"tags"`
	Children    []string `json:"children"`
	BlockReason *string  `json:"block_reason"`
	Step        *struct{ N, Of int }
}

// TestCreateEditStartStop is the brief's first check, over HTTP only.
func TestCreateEditStartStop(t *testing.T) {
	c, dir := start(t)
	var tk task
	if code := c.do("POST", "/tasks", map[string]any{"text": "Write the spec !h #docs est:1h30"}, &tk); code != 200 {
		t.Fatalf("create = %d", code)
	}
	if tk.Title != "Write the spec" || tk.ProjectName != "inbox" || *tk.Priority != "h" || *tk.Estimate != 90 || tk.Tags[0] != "docs" {
		t.Errorf("created %+v", tk)
	}
	var edited task
	if code := c.do("PATCH", "/tasks/"+tk.ID, map[string]any{"title": "Write the API spec", "due": "2026-12-24", "estimate": nil}, &edited); code != 200 {
		t.Fatalf("patch = %d", code)
	}
	if edited.Title != "Write the API spec" || *edited.Due != "2026-12-24" || edited.Estimate != nil {
		t.Errorf("edited %+v", edited)
	}
	if b, _ := os.ReadFile(dir + "/tasks/" + tk.ID + ".md"); !strings.HasPrefix(string(b), "# Write the API spec\n") {
		t.Errorf("file heading not renamed: %q", b)
	}
	var timer struct {
		Task    task
		Started string
	}
	if code := c.do("POST", "/timer/start", map[string]any{"task": tk.ID}, &timer); code != 200 || timer.Task.State != "running" {
		t.Fatalf("start = %d %+v", code, timer)
	}
	var got json.RawMessage
	c.do("GET", "/timer", nil, &got)
	if !strings.Contains(string(got), `"title":"Write the API spec"`) {
		t.Errorf("timer = %s", got)
	}
	if code := c.do("POST", "/timer/stop", nil, nil); code != 204 {
		t.Errorf("stop = %d", code)
	}
	c.do("GET", "/timer", nil, &got)
	if string(got) != "null" {
		t.Errorf("timer after stop = %s", got)
	}
	jsonl, _ := os.ReadFile(dir + "/tk.jsonl")
	for _, kind := range []string{`"kind":"created"`, `"kind":"renamed"`, `"kind":"start"`, `"kind":"stop"`} {
		if !strings.Contains(string(jsonl), kind) {
			t.Errorf("tk.jsonl lacks %s", kind)
		}
	}
}

func TestRejectsMissingToken(t *testing.T) {
	c, _ := start(t)
	for _, auth := range []string{"", "Bearer wrong", token} {
		req, _ := http.NewRequest("GET", c.base+"/projects", nil)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 401 {
			t.Errorf("Authorization %q = %d, want 401", auth, res.StatusCode)
		}
	}
}

// TestStreamSeesCLIWrite: a write on another connection, as the CLI makes,
// reaches the stream.
func TestStreamSeesCLIWrite(t *testing.T) {
	c, dir := start(t)
	var tk task
	c.do("POST", "/tasks", map[string]any{"text": "Deploy"}, &tk)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", c.base+"/stream", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := bufio.NewScanner(res.Body)
	lines.Scan() // ": hello"

	cli, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()
	if err := cli.Start(store.ID(tk.ID), time.Now()); err != nil {
		t.Fatal(err)
	}
	for lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data: ")
		if !ok {
			continue
		}
		var e struct {
			Seq  int
			Kind string
			Task string
		}
		json.Unmarshal([]byte(data), &e)
		if e.Kind == "timer" && e.Task == tk.ID {
			return
		}
		t.Logf("other event %s", data)
	}
	t.Fatalf("no timer event before the stream ended: %v", lines.Err())
}

func TestRefusesNonLoopback(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:0", "[::]:0", ":0", "192.168.1.10:0", "example.com:0"} {
		if l, err := serve.Listen(addr); err == nil {
			l.Close()
			t.Errorf("Listen(%q) bound", addr)
		}
	}
	for _, addr := range []string{"127.0.0.1:0", "[::1]:0", "localhost:0"} {
		l, err := serve.Listen(addr)
		if err != nil {
			if strings.Contains(addr, "::1") {
				continue // no IPv6 loopback here
			}
			t.Errorf("Listen(%q): %v", addr, err)
			continue
		}
		if ip := l.Addr().(*net.TCPAddr).IP; !ip.IsLoopback() {
			t.Errorf("Listen(%q) bound %v", addr, ip)
		}
		l.Close()
	}
}

func TestConflictsAndUndo(t *testing.T) {
	c, _ := start(t)
	var group, a, b task
	c.do("POST", "/tasks", map[string]any{"text": "Release"}, &group)
	c.do("POST", "/tasks", map[string]any{"text": "Notes", "parent": group.ID}, &a)
	c.do("POST", "/tasks", map[string]any{"text": "Tag", "parent": group.ID}, &b)

	var pick struct {
		Error    string
		Children []task
	}
	if code := c.do("POST", "/timer/start", map[string]any{"task": group.ID}, &pick); code != 409 || len(pick.Children) != 2 {
		t.Errorf("start on an unordered group = %d %+v", code, pick)
	}
	if code := c.do("POST", "/tasks/"+group.ID+"/done", nil, &pick); code != 409 || len(pick.Children) != 2 {
		t.Errorf("done with open subtasks = %d %+v", code, pick)
	}
	var seq task
	c.do("PATCH", "/tasks/"+group.ID, map[string]any{"sequential": true}, &seq)
	var timer struct{ Task task }
	if code := c.do("POST", "/timer/start", map[string]any{"task": group.ID}, &timer); code != 200 || timer.Task.Title != "Notes" || timer.Task.Step.N != 1 {
		t.Errorf("start on a sequence = %d %+v", code, timer)
	}
	var done task
	if code := c.do("POST", "/tasks/"+group.ID+"/done", map[string]any{"cascade": true}, &done); code != 200 || done.Status != "done" {
		t.Errorf("cascade done = %d %+v", code, done)
	}
	c.do("POST", "/undo", nil, nil)
	var detail struct {
		Task     task
		Children []task
	}
	c.do("GET", "/tasks/"+group.ID, nil, &detail)
	if detail.Task.Status != "open" || detail.Children[0].State != "running" {
		t.Errorf("after undo: %+v", detail)
	}

	var solo, blocked task
	c.do("POST", "/tasks", map[string]any{"text": "Contract"}, &solo)
	c.do("POST", "/tasks/"+solo.ID+"/block", map[string]any{"reason": "waiting on legal"}, &blocked)
	if blocked.State != "blocked" || *blocked.BlockReason != "waiting on legal" {
		t.Errorf("blocked %+v", blocked)
	}
	if code := c.do("DELETE", "/tasks/"+a.ID, nil, nil); code != 204 {
		t.Errorf("delete = %d", code)
	}
	c.do("POST", "/undo", nil, nil)
	c.do("GET", "/tasks/"+group.ID, nil, &detail)
	if len(detail.Children) != 2 || detail.Children[0].Title != "Notes" {
		t.Errorf("delete not undone: %+v", detail.Children)
	}
	if code := c.do("GET", "/tasks/zzzz", nil, nil); code != 404 {
		t.Errorf("missing task = %d", code)
	}
}

func TestFileVersions(t *testing.T) {
	c, dir := start(t)
	var tk task
	c.do("POST", "/tasks", map[string]any{"text": "Draft"}, &tk)
	var f struct{ Text, Version string }
	c.do("GET", "/tasks/"+tk.ID+"/file", nil, &f)
	if f.Text != "# Draft\n" {
		t.Errorf("file = %q", f.Text)
	}
	var saved struct{ Version string }
	if code := c.do("PUT", "/tasks/"+tk.ID+"/file", map[string]any{"text": "# Final draft\n\nbody\n", "version": f.Version}, &saved); code != 200 {
		t.Fatalf("put = %d", code)
	}
	var renamed task
	c.do("PATCH", "/tasks/"+tk.ID, map[string]any{}, &renamed)
	if renamed.Title != "Final draft" {
		t.Errorf("heading did not rename the task: %q", renamed.Title)
	}
	// An edit on disk makes the old version stale.
	time.Sleep(10 * time.Millisecond)
	os.WriteFile(dir+"/tasks/"+tk.ID+".md", []byte("# Final draft\n\nfrom nvim\n"), 0o644)
	var stale struct{ Error, Text string }
	if code := c.do("PUT", "/tasks/"+tk.ID+"/file", map[string]any{"text": "lost", "version": saved.Version}, &stale); code != 409 || !strings.Contains(stale.Text, "from nvim") {
		t.Errorf("stale put = %d %+v", code, stale)
	}
}

func TestDaysAndOrder(t *testing.T) {
	c, dir := start(t)
	var a, b task
	c.do("POST", "/tasks", map[string]any{"text": "First est:30m @today"}, &a)
	c.do("POST", "/tasks", map[string]any{"text": "Second est:1h @today"}, &b)
	today := time.Now().Format("2006-01-02")
	if code := c.do("PUT", "/days/"+today+"/order", []string{b.ID, a.ID}, nil); code != 204 {
		t.Fatalf("order = %d", code)
	}
	var days struct {
		Today string
		Days  []struct {
			Tasks    []task
			Workload map[string]int
		}
	}
	c.do("GET", "/days?from="+today, nil, &days)
	if len(days.Days) != 1 || len(days.Days[0].Tasks) != 2 || days.Days[0].Tasks[0].Title != "Second" || days.Days[0].Workload["estimate"] != 5400 {
		t.Errorf("days = %+v", days)
	}
	if b, _ := os.ReadFile(dir + "/tk.jsonl"); !strings.Contains(string(b), `"table":"day_order"`) {
		t.Errorf("day order not in tk.jsonl")
	}
}

func TestTaskCarriesItsCard(t *testing.T) {
	c, dir := start(t)
	var linked, plain task
	c.do("POST", "/tasks", map[string]any{"text": "Fix token race"}, &linked)
	c.do("POST", "/tasks", map[string]any{"text": "Book dentist"}, &plain)
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	l := store.AzLink{Task: store.ID(linked.ID), Org: "https://dev.azure.com/acme", Project: "Shop", Card: 4301,
		URL: "https://dev.azure.com/acme/Shop/_workitems/edit/4301", BaseState: "Active", BaseTitle: "Fix token race", SyncedAt: time.Now()}
	if err := st.LinkCard(l); err != nil {
		t.Fatal(err)
	}
	var got, none struct{ Task map[string]json.RawMessage }
	c.do("GET", "/tasks/"+linked.ID, nil, &got)
	if string(got.Task["az"]) != `{"card":4301,"url":"https://dev.azure.com/acme/Shop/_workitems/edit/4301"}` {
		t.Errorf("linked task az = %s", got.Task["az"])
	}
	c.do("GET", "/tasks/"+plain.ID, nil, &none)
	if string(none.Task["az"]) != "null" {
		t.Errorf("unlinked task az = %s", none.Task["az"])
	}
}
