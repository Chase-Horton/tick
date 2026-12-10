package az

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Chase-Horton/tick/internal/store"
)

// resource is Azure DevOps' application id, the audience of its tokens.
const resource = "499b84ac-1321-427f-aa17-267ca6975798"

// ErrStale means a write's revision test failed: the card changed since it was read.
var ErrStale = errors.New("the card changed in Azure since it was read")

// Client calls the Azure DevOps REST API 7.1 for one project.
type Client struct {
	Org     string // organization URL, no trailing slash
	Project string
	HTTP    *http.Client
	Token   func() (string, error)
}

// New reads the az devops defaults and signs in through the az CLI. The
// token is fetched on the first call and kept for the process.
func New() (*Client, error) {
	org, project, err := Defaults()
	if err != nil {
		return nil, err
	}
	return &Client{Org: org, Project: project, HTTP: &http.Client{Timeout: 30 * time.Second}, Token: sync.OnceValues(cliToken)}, nil
}

// Defaults reads [defaults] organization and project from
// $AZURE_CONFIG_DIR/azuredevops/config, by default ~/.azure/azuredevops/config.
func Defaults() (org, project string, err error) {
	dir := os.Getenv("AZURE_CONFIG_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", "", err
		}
		dir = filepath.Join(home, ".azure")
	}
	path := filepath.Join(dir, "azuredevops", "config")
	f, err := os.Open(path)
	if err != nil {
		return "", "", fmt.Errorf("no az devops defaults (%w); run: az devops configure --defaults organization=https://dev.azure.com/<org> project=<project>", err)
	}
	defer f.Close()
	section := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1 : len(line)-1])
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || section != "defaults" {
			continue
		}
		switch strings.TrimSpace(k) {
		case "organization":
			org = strings.TrimRight(strings.TrimSpace(v), "/")
		case "project":
			project = strings.TrimSpace(v)
		}
	}
	if err := sc.Err(); err != nil {
		return "", "", err
	}
	if org == "" || project == "" {
		return "", "", fmt.Errorf("%s needs organization and project under [defaults]; run: az devops configure --defaults organization=https://dev.azure.com/<org> project=<project>", path)
	}
	return org, project, nil
}

func cliToken() (string, error) {
	out, err := exec.Command("az", "account", "get-access-token", "--resource", resource, "--query", "accessToken", "--output", "tsv").Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return "", fmt.Errorf("az account get-access-token: %s (run az login)", strings.TrimSpace(string(ee.Stderr)))
		}
		return "", fmt.Errorf("az account get-access-token: %w (install the Azure CLI and run az login)", err)
	}
	tok := strings.TrimSpace(string(out))
	if tok == "" {
		return "", errors.New("az account get-access-token printed no token; run az login")
	}
	return tok, nil
}

// OrgName is the organization's last path segment, "acme" for https://dev.azure.com/acme.
func (c *Client) OrgName() string { return c.Org[strings.LastIndex(c.Org, "/")+1:] }

// CardURL is the card's page in the browser.
func (c *Client) CardURL(id int) string {
	return c.Org + "/" + url.PathEscape(c.Project) + "/_workitems/edit/" + strconv.Itoa(id)
}

func (c *Client) api(path string) string {
	return c.Org + "/" + url.PathEscape(c.Project) + "/_apis/wit/" + path
}

// call sends one request and decodes a JSON answer into out.
func (c *Client) call(ctx context.Context, method, u, contentType string, body any, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return err
	}
	tok, err := c.Token()
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	where := method + " " + strings.TrimPrefix(strings.SplitN(u, "?", 2)[0], c.Org)
	switch {
	case resp.StatusCode == http.StatusConflict || resp.StatusCode == http.StatusPreconditionFailed:
		return ErrStale
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusNonAuthoritativeInfo:
		// 203 is Azure DevOps' sign-in page served to a request it did not accept.
		return fmt.Errorf("azure: %s: not signed in (%d); run az login", where, resp.StatusCode)
	case resp.StatusCode >= 300:
		var e struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(b, &e) == nil && e.Message != "" {
			return fmt.Errorf("azure: %s: %d %s", where, resp.StatusCode, e.Message)
		}
		return fmt.Errorf("azure: %s: %s", where, resp.Status)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("azure: %s: %w", where, err)
	}
	return nil
}

const apiVersion = "?api-version=7.1"

// Types lists the project's work item type names.
func (c *Client) Types(ctx context.Context) ([]string, error) {
	var r struct {
		Value []struct {
			Name string `json:"name"`
		} `json:"value"`
	}
	if err := c.call(ctx, "GET", c.api("workitemtypes"+apiVersion), "", nil, &r); err != nil {
		return nil, err
	}
	out := make([]string, len(r.Value))
	for i, v := range r.Value {
		out[i] = v.Name
	}
	return out, nil
}

// States lists a work item type's states with their categories.
func (c *Client) States(ctx context.Context, typ string) ([]State, error) {
	var r struct {
		Value []State `json:"value"`
	}
	err := c.call(ctx, "GET", c.api("workitemtypes/"+url.PathEscape(typ)+"/states"+apiVersion), "", nil, &r)
	return r.Value, err
}

// Query runs a WIQL query and returns the work item ids in its order.
func (c *Client) Query(ctx context.Context, wiql string) ([]int, error) {
	var r struct {
		WorkItems []struct {
			ID int `json:"id"`
		} `json:"workItems"`
	}
	if err := c.call(ctx, "POST", c.api("wiql"+apiVersion), "application/json", map[string]string{"query": wiql}, &r); err != nil {
		return nil, err
	}
	out := make([]int, len(r.WorkItems))
	for i, w := range r.WorkItems {
		out[i] = w.ID
	}
	return out, nil
}

type wireItem struct {
	ID     int `json:"id"`
	Rev    int `json:"rev"`
	Fields struct {
		Type        string `json:"System.WorkItemType"`
		Title       string `json:"System.Title"`
		State       string `json:"System.State"`
		Description string `json:"System.Description"`
	} `json:"fields"`
}

func (w wireItem) card() Card {
	f := w.Fields
	return Card{ID: w.ID, Rev: w.Rev, Type: f.Type, Title: f.Title, State: f.State, Description: f.Description}
}

// Cards reads work items by id, 200 to a request. Deleted or unreadable ids
// are left out of the map.
func (c *Client) Cards(ctx context.Context, ids []int) (map[int]Card, error) {
	out := map[int]Card{}
	for start := 0; start < len(ids); start += 200 {
		chunk := ids[start:min(start+200, len(ids))]
		var r struct {
			Value []*wireItem `json:"value"`
		}
		body := map[string]any{
			"ids":         chunk,
			"fields":      []string{"System.Id", "System.WorkItemType", "System.Title", "System.State", "System.Description"},
			"errorPolicy": "omit",
		}
		if err := c.call(ctx, "POST", c.api("workitemsbatch"+apiVersion), "application/json", body, &r); err != nil {
			return nil, err
		}
		for _, w := range r.Value {
			if w != nil {
				out[w.ID] = w.card()
			}
		}
	}
	return out, nil
}

// Edit is the fields one PATCH sets on a card. Only the set ones are sent.
type Edit struct {
	Title, State, Description *string
}

// Update is one PATCH to a card, refused with ErrStale unless the card is
// still at the revision it was read at. It returns the card as Azure stored it.
func (c *Client) Update(ctx context.Context, read Card, e Edit) (Card, error) {
	ops := []map[string]any{{"op": "test", "path": "/rev", "value": read.Rev}}
	for _, f := range []struct {
		path string
		v    *string
	}{{"System.Title", e.Title}, {"System.State", e.State}, {"System.Description", e.Description}} {
		if f.v != nil {
			ops = append(ops, map[string]any{"op": "add", "path": "/fields/" + f.path, "value": *f.v})
		}
	}
	var w wireItem
	err := c.call(ctx, "PATCH", c.api("workitems/"+strconv.Itoa(read.ID)+apiVersion), "application/json-patch+json", ops, &w)
	return w.card(), err
}

// Comment adds a comment to a card. The comments API is a 7.1 preview.
func (c *Client) Comment(ctx context.Context, id int, text string) error {
	return c.call(ctx, "POST", c.api("workItems/"+strconv.Itoa(id)+"/comments?api-version=7.1-preview.4"), "application/json", map[string]string{"text": text}, nil)
}

// Fetch reads what Plan needs from Azure: every work item type's states,
// your open cards and the linked cards. The states calls run at once.
func (c *Client) Fetch(ctx context.Context, linked []int, cfg store.Az) (Remote, map[string]States, error) {
	types, err := c.Types(ctx)
	if err != nil {
		return Remote{}, nil, err
	}
	lists := make([][]State, len(types))
	if err := each(len(types), func(i int) (err error) {
		lists[i], err = c.States(ctx, types[i])
		return err
	}); err != nil {
		return Remote{}, nil, err
	}
	states := map[string]States{}
	var closed []string
	seen := map[string]bool{}
	for i, typ := range types {
		s := MapStates(typ, lists[i], cfg)
		states[typ] = s
		for _, st := range s.List {
			if (st.Category == Completed || st.Category == Removed) && !seen[st.Name] {
				seen[st.Name] = true
				closed = append(closed, st.Name)
			}
		}
	}
	mine, err := c.Query(ctx, MyCardsQuery(closed))
	if err != nil {
		return Remote{}, nil, err
	}
	ids := append(append([]int{}, mine...), linked...)
	cards, err := c.Cards(ctx, dedupe(ids))
	if err != nil {
		return Remote{}, nil, err
	}
	return Remote{Cards: cards, Mine: mine}, states, nil
}

// MyCardsQuery is the WIQL for open cards assigned to you in the project.
// WIQL cannot filter on state category, so it names the closed states.
func MyCardsQuery(closed []string) string {
	q := "SELECT [System.Id] FROM WorkItems WHERE [System.TeamProject] = @project AND [System.AssignedTo] = @Me"
	if len(closed) > 0 {
		quoted := make([]string, len(closed))
		for i, s := range closed {
			quoted[i] = "'" + strings.ReplaceAll(s, "'", "''") + "'"
		}
		q += " AND [System.State] NOT IN (" + strings.Join(quoted, ", ") + ")"
	}
	return q + " ORDER BY [System.Id]"
}

// each runs fn for 0..n-1 at once and returns the first error by index.
func each(n int, fn func(i int) error) error {
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { errs[i] = fn(i) })
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func dedupe(ids []int) []int {
	seen := map[int]bool{}
	out := ids[:0]
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
