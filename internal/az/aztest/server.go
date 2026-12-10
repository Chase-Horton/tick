// Package aztest is a fake Azure DevOps work item API for tests and for
// scripts/fakeaz. It keeps work items in memory, records every request, checks
// the bearer token and api-version, and enforces the json-patch test of /rev
// so a write from a stale read gets a 409. It refuses any request that names
// Completed Work, which tk never writes, and it stores a description the way
// Azure's editor does, wrapped in a <div>, so the HTML it returns differs
// from the HTML it was sent.
package aztest

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Chase-Horton/tick/internal/az"
)

// Item is one work item.
type Item struct {
	ID          int      `json:"id"`
	Rev         int      `json:"rev"`
	Type        string   `json:"type"`
	Title       string   `json:"title"`
	State       string   `json:"state"`
	AssignedTo  string   `json:"assignedTo"` // a uniqueName; Me is you
	Description string   `json:"description"`
	Comments    []string `json:"comments,omitempty"`
}

// Type is a work item type with its states.
type Type struct {
	Name   string
	States []az.State
}

// Request is one recorded API call.
type Request struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Query  string `json:"query"`
	Body   string `json:"body"`
}

// Agile is the Agile process: User Story and Task as shipped, and Bug with a
// custom Blocked state.
var Agile = []Type{
	{"User Story", []az.State{{Name: "New", Category: "Proposed"}, {Name: "Active", Category: "InProgress"}, {Name: "Resolved", Category: "Resolved"}, {Name: "Closed", Category: "Completed"}, {Name: "Removed", Category: "Removed"}}},
	{"Task", []az.State{{Name: "New", Category: "Proposed"}, {Name: "Active", Category: "InProgress"}, {Name: "Closed", Category: "Completed"}, {Name: "Removed", Category: "Removed"}}},
	{"Bug", []az.State{{Name: "New", Category: "Proposed"}, {Name: "Active", Category: "InProgress"}, {Name: "Blocked", Category: "InProgress"}, {Name: "Resolved", Category: "Resolved"}, {Name: "Closed", Category: "Completed"}}},
}

type Server struct {
	Org, Project string // the path prefix: /<Org>/<Project>
	Token        string
	Me           string
	Types        []Type

	mu    sync.Mutex
	items map[int]*Item
	log   []Request
}

func New() *Server {
	return &Server{Org: "acme", Project: "Shop", Token: "fake-token", Me: "me@example.com", Types: Agile, items: map[int]*Item{}}
}

// Put adds or replaces an item. A zero Rev becomes 1.
func (s *Server) Put(it Item) {
	s.mu.Lock()
	defer s.mu.Unlock()
	it.Rev = max(it.Rev, 1)
	s.items[it.ID] = &it
}

// Edit changes an item as someone in Azure would, bumping its revision.
func (s *Server) Edit(id int, f func(*Item)) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	it := s.items[id]
	if it == nil {
		return false
	}
	f(it)
	it.Rev++
	return true
}

// Remove deletes an item.
func (s *Server) Remove(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.items, id)
}

// Item reads an item.
func (s *Server) Item(id int) (Item, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if it := s.items[id]; it != nil {
		return *it, true
	}
	return Item{}, false
}

// Requests returns the API calls received so far, admin calls left out.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.log)
}

func (s *Server) typ(name string) *Type {
	for i := range s.Types {
		if s.Types[i].Name == name {
			return &s.Types[i]
		}
	}
	return nil
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	reply(w, code, map[string]any{"message": msg, "typeKey": "FakeAzureException"})
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	if strings.HasPrefix(r.URL.Path, "/__") {
		s.admin(w, r, body)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.log = append(s.log, Request{r.Method, r.URL.Path, r.URL.RawQuery, string(body)})
	if r.Header.Get("Authorization") != "Bearer "+s.Token {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if strings.Contains(string(body)+r.URL.RawQuery, "CompletedWork") {
		fail(w, http.StatusBadRequest, "tk must never send Completed Work")
		return
	}
	prefix := "/" + s.Org + "/" + s.Project + "/_apis/wit/"
	rest, ok := strings.CutPrefix(r.URL.Path, prefix)
	if !ok {
		fail(w, http.StatusNotFound, "no such project: "+r.URL.Path)
		return
	}
	want := "7.1"
	if strings.HasSuffix(rest, "/comments") {
		want = "7.1-preview.4"
	}
	if v := r.URL.Query().Get("api-version"); v != want {
		fail(w, http.StatusBadRequest, fmt.Sprintf("api-version %q, want %q", v, want))
		return
	}
	parts := strings.Split(rest, "/")
	switch {
	case r.Method == "GET" && rest == "workitemtypes":
		var v []map[string]any
		for _, t := range s.Types {
			v = append(v, map[string]any{"name": t.Name, "referenceName": "Microsoft.VSTS.WorkItemTypes." + strings.ReplaceAll(t.Name, " ", "")})
		}
		reply(w, 200, map[string]any{"count": len(v), "value": v})
	case r.Method == "GET" && len(parts) == 3 && parts[0] == "workitemtypes" && parts[2] == "states":
		t := s.typ(parts[1])
		if t == nil {
			fail(w, 404, "no type "+parts[1])
			return
		}
		var v []map[string]string
		for _, st := range t.States {
			v = append(v, map[string]string{"name": st.Name, "color": "b2b2b2", "category": st.Category})
		}
		reply(w, 200, map[string]any{"count": len(v), "value": v})
	case r.Method == "POST" && rest == "wiql":
		s.wiql(w, body)
	case r.Method == "POST" && rest == "workitemsbatch":
		s.batch(w, body)
	case r.Method == "PATCH" && len(parts) == 2 && parts[0] == "workitems":
		s.patch(w, r, parts[1], body)
	case r.Method == "POST" && len(parts) == 3 && parts[0] == "workItems" && parts[2] == "comments":
		id, _ := strconv.Atoi(parts[1])
		it := s.items[id]
		var c struct {
			Text string `json:"text"`
		}
		if it == nil || json.Unmarshal(body, &c) != nil || c.Text == "" {
			fail(w, 400, "bad comment")
			return
		}
		it.Comments = append(it.Comments, c.Text)
		reply(w, 200, map[string]any{"workItemId": id, "id": len(it.Comments), "text": c.Text})
	default:
		fail(w, 404, "no route "+r.Method+" "+rest)
	}
}

var notIn = regexp.MustCompile(`(?i)\[System\.State\] NOT IN \(([^)]*)\)`)
var quoted = regexp.MustCompile(`'((?:[^']|'')*)'`)

// wiql answers the my-cards query: items assigned to Me in states the
// query's NOT IN list leaves in.
func (s *Server) wiql(w http.ResponseWriter, body []byte) {
	var q struct {
		Query string `json:"query"`
	}
	if json.Unmarshal(body, &q) != nil || !strings.Contains(q.Query, "[System.AssignedTo] = @Me") || !strings.Contains(q.Query, "[System.TeamProject] = @project") {
		fail(w, 400, "unsupported query: "+q.Query)
		return
	}
	closed := map[string]bool{}
	if m := notIn.FindStringSubmatch(q.Query); m != nil {
		for _, v := range quoted.FindAllStringSubmatch(m[1], -1) {
			closed[strings.ReplaceAll(v[1], "''", "'")] = true
		}
	}
	var ids []int
	for id, it := range s.items {
		if it.AssignedTo == s.Me && !closed[it.State] {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	refs := []map[string]any{}
	for _, id := range ids {
		refs = append(refs, map[string]any{"id": id, "url": fmt.Sprintf("http://fake/_apis/wit/workItems/%d", id)})
	}
	reply(w, 200, map[string]any{"queryType": "flat", "workItems": refs})
}

func (s *Server) wire(it *Item, fields []string) map[string]any {
	all := map[string]any{
		"System.Id":           it.ID,
		"System.WorkItemType": it.Type,
		"System.Title":        it.Title,
		"System.State":        it.State,
		"System.TeamProject":  s.Project,
	}
	if it.AssignedTo != "" {
		all["System.AssignedTo"] = map[string]string{"displayName": strings.Split(it.AssignedTo, "@")[0], "uniqueName": it.AssignedTo}
	}
	if it.Description != "" {
		all["System.Description"] = it.Description
	}
	f := all
	if fields != nil {
		f = map[string]any{}
		for _, k := range fields {
			if v, ok := all[k]; ok {
				f[k] = v
			}
		}
	}
	return map[string]any{"id": it.ID, "rev": it.Rev, "fields": f, "url": fmt.Sprintf("http://fake/_apis/wit/workItems/%d", it.ID)}
}

func (s *Server) batch(w http.ResponseWriter, body []byte) {
	var q struct {
		IDs         []int    `json:"ids"`
		Fields      []string `json:"fields"`
		ErrorPolicy string   `json:"errorPolicy"`
	}
	if json.Unmarshal(body, &q) != nil || len(q.IDs) == 0 || len(q.IDs) > 200 {
		fail(w, 400, "batch needs 1 to 200 ids")
		return
	}
	v := []any{}
	for _, id := range q.IDs {
		it := s.items[id]
		switch {
		case it != nil:
			v = append(v, s.wire(it, q.Fields))
		case q.ErrorPolicy == "omit":
			v = append(v, nil)
		default:
			fail(w, 404, fmt.Sprintf("TF401232: Work item %d does not exist", id))
			return
		}
	}
	reply(w, 200, map[string]any{"count": len(v), "value": v})
}

func (s *Server) patch(w http.ResponseWriter, r *http.Request, idText string, body []byte) {
	id, _ := strconv.Atoi(idText)
	it := s.items[id]
	if it == nil {
		fail(w, 404, fmt.Sprintf("TF401232: Work item %d does not exist", id))
		return
	}
	if r.Header.Get("Content-Type") != "application/json-patch+json" {
		fail(w, 415, "want application/json-patch+json")
		return
	}
	var ops []struct {
		Op    string          `json:"op"`
		Path  string          `json:"path"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(body, &ops); err != nil {
		fail(w, 400, err.Error())
		return
	}
	next := *it
	for _, op := range ops {
		switch {
		case op.Op == "test" && op.Path == "/rev":
			var rev int
			if json.Unmarshal(op.Value, &rev) != nil || rev != it.Rev {
				fail(w, http.StatusConflict, fmt.Sprintf("TF26071: This work item has been changed by someone else since you opened it. You will need to refresh it and discard your changes. rev %s, now %d", op.Value, it.Rev))
				return
			}
		case (op.Op == "add" || op.Op == "replace") && op.Path == "/fields/System.State":
			var v string
			json.Unmarshal(op.Value, &v)
			t := s.typ(it.Type)
			if t == nil || !slices.ContainsFunc(t.States, func(st az.State) bool { return st.Name == v }) {
				fail(w, 400, fmt.Sprintf("TF401320: Rule Error for field State. Value %q is not in the list of supported values.", v))
				return
			}
			next.State = v
		case (op.Op == "add" || op.Op == "replace") && op.Path == "/fields/System.Title":
			var v string
			if json.Unmarshal(op.Value, &v) != nil || strings.TrimSpace(v) == "" {
				fail(w, 400, "TF401320: Rule Error for field Title. Value is required.")
				return
			}
			next.Title = v
		case (op.Op == "add" || op.Op == "replace") && op.Path == "/fields/System.Description":
			var v string
			json.Unmarshal(op.Value, &v)
			if v != "" && !strings.HasPrefix(v, "<div>") {
				v = "<div>" + v + "</div>"
			}
			next.Description = v
		default:
			fail(w, 400, "unsupported op "+op.Op+" "+op.Path)
			return
		}
	}
	next.Rev++
	*it = next
	reply(w, 200, s.wire(it, nil))
}

// admin serves the test hooks scripts/fakeaz exposes:
//
//	GET /__log                  the recorded API calls
//	PUT /__items/<id>           add or replace an item (JSON Item)
//	PATCH /__items/<id>         change fields of an item as Azure would, bumping its rev
//	DELETE /__items/<id>        delete an item
//	GET /__items/<id>           read an item
func (s *Server) admin(w http.ResponseWriter, r *http.Request, body []byte) {
	if r.URL.Path == "/__log" {
		reply(w, 200, s.Requests())
		return
	}
	idText, ok := strings.CutPrefix(r.URL.Path, "/__items/")
	id, err := strconv.Atoi(idText)
	if !ok || err != nil {
		fail(w, 404, "no admin route "+r.URL.Path)
		return
	}
	switch r.Method {
	case "GET":
		it, ok := s.Item(id)
		if !ok {
			fail(w, 404, "no item")
			return
		}
		reply(w, 200, it)
	case "PUT":
		var it Item
		if err := json.Unmarshal(body, &it); err != nil {
			fail(w, 400, err.Error())
			return
		}
		it.ID = id
		s.Put(it)
		reply(w, 200, it)
	case "PATCH":
		var it Item
		var err error
		if !s.Edit(id, func(cur *Item) { err = json.Unmarshal(body, cur); cur.ID = id }) {
			fail(w, 404, "no item")
			return
		}
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		it, _ = s.Item(id)
		reply(w, 200, it)
	case "DELETE":
		s.Remove(id)
		w.WriteHeader(204)
	default:
		fail(w, 405, r.Method)
	}
}
