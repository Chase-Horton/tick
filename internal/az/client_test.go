package az_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Chase-Horton/tick/internal/az"
	"github.com/Chase-Horton/tick/internal/az/aztest"
)

func fake(t *testing.T) (*aztest.Server, *az.Client) {
	t.Helper()
	fs := aztest.New()
	hs := httptest.NewServer(fs)
	t.Cleanup(hs.Close)
	c := &az.Client{Org: hs.URL + "/acme", Project: "Shop", HTTP: hs.Client(), Token: func() (string, error) { return "fake-token", nil }}
	return fs, c
}

func seed(fs *aztest.Server) {
	fs.Put(aztest.Item{ID: 4301, Type: "Task", Title: "Fix token race", State: "Active", AssignedTo: fs.Me})
	fs.Put(aztest.Item{ID: 4302, Type: "User Story", Title: "Load test checkout", State: "New", AssignedTo: fs.Me, Description: "<div>Run <b>k6</b> &amp; report</div><ul><li>p95</li><li>errors</li></ul>"})
	fs.Put(aztest.Item{ID: 4303, Type: "Bug", Title: "Closed already", State: "Closed", AssignedTo: fs.Me})
	fs.Put(aztest.Item{ID: 4304, Type: "Task", Title: "Someone else's", State: "Active", AssignedTo: "bob@example.com"})
}

func TestFetch(t *testing.T) {
	fs, c := fake(t)
	seed(fs)
	remote, states, err := c.Fetch(context.Background(), []int{4301, 4304, 9999}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(remote.Mine, []int{4301, 4302}) {
		t.Errorf("my open cards = %v, want [4301 4302]", remote.Mine)
	}
	var got []int
	for id := range remote.Cards {
		got = append(got, id)
	}
	if len(got) != 3 || remote.Cards[4304].Title != "Someone else's" || remote.Cards[4302].Description == "" {
		t.Errorf("cards = %+v, want 4301, 4302 and the linked 4304; deleted 9999 left out", remote.Cards)
	}
	if s := states["Bug"]; s.Target[az.Blocked] != "Blocked" || s.BlockedFallback {
		t.Errorf("Bug states = %+v", s.Target)
	}
	var wiql string
	for _, r := range fs.Requests() {
		if strings.HasSuffix(r.Path, "/wiql") {
			wiql = r.Body
		}
	}
	if !strings.Contains(wiql, `NOT IN ('Closed', 'Removed')`) {
		t.Errorf("the WIQL does not leave out the closed states: %s", wiql)
	}
}

func TestUpdateTestsTheRevision(t *testing.T) {
	fs, c := fake(t)
	seed(fs)
	ctx := context.Background()
	cards, err := c.Cards(ctx, []int{4301})
	if err != nil {
		t.Fatal(err)
	}
	read := cards[4301]
	title, state, desc := "Fix the token race", "Closed", "<p>Use a <strong>mutex</strong>.</p>"
	after, err := c.Update(ctx, read, az.Edit{Title: &title, State: &state, Description: &desc})
	if err != nil {
		t.Fatal(err)
	}
	// Azure keeps the description in its own form; Update returns that form.
	if after.Title != title || after.State != "Closed" || after.Description != "<div>"+desc+"</div>" || after.Rev != read.Rev+1 {
		t.Errorf("after the write: %+v", after)
	}
	it, _ := fs.Item(4301)
	if it.Title != title || it.State != "Closed" || it.Description != after.Description {
		t.Errorf("server holds %+v", it)
	}
	last := fs.Requests()[len(fs.Requests())-1]
	want := `[{"op":"test","path":"/rev","value":1},{"op":"add","path":"/fields/System.Title","value":"Fix the token race"},{"op":"add","path":"/fields/System.State","value":"Closed"},{"op":"add","path":"/fields/System.Description","value":"\u003cp\u003eUse a \u003cstrong\u003emutex\u003c/strong\u003e.\u003c/p\u003e"}]`
	if last.Method != "PATCH" || last.Body != want {
		t.Errorf("the write was %s %s", last.Method, last.Body)
	}
	empty := ""
	if after, err = c.Update(ctx, after, az.Edit{Description: &empty}); err != nil || after.Description != "" {
		t.Errorf("clearing the description: %+v %v", after, err)
	}

	// Someone edits the card in Azure; a write from the old read is refused.
	fs.Edit(4301, func(it *aztest.Item) { it.Title = "Renamed in Azure" })
	active := "Active"
	if _, err := c.Update(ctx, after, az.Edit{State: &active}); !errors.Is(err, az.ErrStale) {
		t.Errorf("stale write: %v, want ErrStale", err)
	}
	if it, _ := fs.Item(4301); it.State != "Closed" || it.Title != "Renamed in Azure" {
		t.Errorf("a refused write changed the card: %+v", it)
	}
}

func TestCommentAndErrors(t *testing.T) {
	fs, c := fake(t)
	seed(fs)
	ctx := context.Background()
	if err := c.Comment(ctx, 4302, "Blocked in tk: waiting on infra"); err != nil {
		t.Fatal(err)
	}
	if it, _ := fs.Item(4302); !reflect.DeepEqual(it.Comments, []string{"Blocked in tk: waiting on infra"}) {
		t.Errorf("comments = %q", it.Comments)
	}
	cards, _ := c.Cards(ctx, []int{4302})
	if got := cards[4302]; az.Markdown(got.Description) != "Run **k6** & report\n\n- p95\n- errors" {
		t.Errorf("description as markdown = %q", az.Markdown(got.Description))
	}
	shipped := "Shipped"
	if _, err := c.Update(ctx, cards[4302], az.Edit{State: &shipped}); err == nil || !strings.Contains(err.Error(), "not in the list of supported values") {
		t.Errorf("unknown state: %v", err)
	}
	c.Token = func() (string, error) { return "expired", nil }
	if _, err := c.Types(ctx); err == nil || !strings.Contains(err.Error(), "az login") {
		t.Errorf("bad token: %v, want a hint to run az login", err)
	}
}

// TestNoRequestCarriesCompletedWork runs every call tk az makes, each kind of
// write included, and checks that none of them names Completed Work. The fake
// server also refuses any request that does, so tk az sync in az-smoke.sh
// would fail on one.
func TestNoRequestCarriesCompletedWork(t *testing.T) {
	fs, c := fake(t)
	seed(fs)
	ctx := context.Background()
	remote, _, err := c.Fetch(ctx, []int{4301, 4302, 4304}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	title, state, desc := "t", "Closed", "<p>d</p>"
	if _, err := c.Update(ctx, remote.Cards[4301], az.Edit{Title: &title, State: &state, Description: &desc}); err != nil {
		t.Fatal(err)
	}
	if err := c.Comment(ctx, 4302, "Blocked in tk: x"); err != nil {
		t.Fatal(err)
	}
	reqs := fs.Requests()
	paths := map[string]bool{}
	for _, r := range reqs {
		paths[r.Method+" "+r.Path[strings.LastIndex(r.Path, "/")+1:]] = true
		if strings.Contains(r.Path+r.Query+r.Body, "CompletedWork") {
			t.Errorf("%s %s carries Completed Work: %s", r.Method, r.Path, r.Body)
		}
	}
	for _, p := range []string{"GET workitemtypes", "GET states", "POST wiql", "POST workitemsbatch", "PATCH 4301", "POST comments"} {
		if !paths[p] {
			t.Errorf("no %s request was made; got %v", p, paths)
		}
	}
	for _, r := range reqs {
		if strings.HasSuffix(r.Path, "/fields") {
			t.Errorf("%s %s reads a type's fields", r.Method, r.Path)
		}
	}
}

func TestDefaults(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AZURE_CONFIG_DIR", dir)
	if _, _, err := az.Defaults(); err == nil || !strings.Contains(err.Error(), "az devops configure") {
		t.Errorf("missing config: %v", err)
	}
	os.MkdirAll(filepath.Join(dir, "azuredevops"), 0o755)
	os.WriteFile(filepath.Join(dir, "azuredevops", "config"), []byte("[core]\nproject = nope\n\n[defaults]\norganization = https://dev.azure.com/acme/\nproject = Web Shop\n"), 0o644)
	org, project, err := az.Defaults()
	if err != nil || org != "https://dev.azure.com/acme" || project != "Web Shop" {
		t.Errorf("Defaults = %q %q %v", org, project, err)
	}
	c := &az.Client{Org: org, Project: project}
	if u := c.CardURL(4301); u != "https://dev.azure.com/acme/Web%20Shop/_workitems/edit/4301" {
		t.Errorf("CardURL = %s", u)
	}
}
