// Package serve is `tk serve`: the HTTP API in docs/windows-app/DESIGN.md that
// the Windows app talks to. It binds to loopback only, checks one bearer token,
// and writes through the same store functions as the CLI. Ids appear in
// responses only as keys.
package serve

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Chase-Horton/tick/internal/store"
)

type Options struct {
	Store *store.Store
	Token string
	Now   func() time.Time // the clock; time.Now when nil
	Poll  time.Duration    // how often to look for writes by other processes; 250 ms when 0
}

type Server struct {
	st    *store.Store
	token string
	now   func() time.Time
	poll  time.Duration

	mu    sync.Mutex // one request at a time touches the store
	undos []undo

	subMu   sync.Mutex
	subs    map[chan []byte]bool
	seq     int64 // stream sequence
	lastEv  int64 // newest store event already announced
	files   map[string]time.Time
	stopped chan struct{}
}

type undo func() error

func New(o Options) (*Server, error) {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Poll == 0 {
		o.Poll = 250 * time.Millisecond
	}
	last, err := o.Store.LastSeq()
	if err != nil {
		return nil, err
	}
	s := &Server{st: o.Store, token: o.Token, now: o.Now, poll: o.Poll, subs: map[chan []byte]bool{}, lastEv: last, stopped: make(chan struct{})}
	s.files = s.scanFiles()
	return s, nil
}

// Listen binds addr, refusing anything but a loopback address.
func Listen(addr string) (net.Listener, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	if host != "localhost" {
		if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
			return nil, fmt.Errorf("tk serve binds to loopback only, not %q", host)
		}
	}
	return net.Listen("tcp", addr)
}

// Serve answers on l until it closes, and watches for writes by other processes.
func (s *Server) Serve(l net.Listener) error {
	go s.watch()
	defer close(s.stopped)
	return http.Serve(l, s.Handler())
}

// TokenFile returns the token kept in path, creating it with mode 0600 on first run.
func TokenFile(path string) (string, error) {
	if b, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(b))) >= 32 {
		return strings.TrimSpace(string(b)), nil
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(buf)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(tok+"\n"), 0o600); err != nil {
		return "", err
	}
	return tok, os.Chmod(path, 0o600)
}

// apiErr is an error with a status and a JSON body.
type apiErr struct {
	code int
	body map[string]any
}

func (e apiErr) Error() string { return fmt.Sprint(e.body["error"]) }

func fail(code int, msg string) error { return apiErr{code, map[string]any{"error": msg}} }

// change is what a write announces on the stream.
type change struct {
	Kind    string `json:"kind"`
	Task    string `json:"task,omitempty"`
	Note    string `json:"note,omitempty"`
	Project string `json:"project,omitempty"`
	Date    string `json:"date,omitempty"`
}

// reply is a handler's result: a body, and for writes the change and its undo.
type reply struct {
	body   any
	change *change
	undo   undo
}

type handler func(r *http.Request, body []byte) (reply, error)

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	h := func(pattern string, fn handler) { mux.Handle(pattern, s.wrap(fn)) }
	mux.HandleFunc("GET /stream", s.stream)
	h("GET /timer", s.getTimer)
	h("POST /timer/start", s.startTimer)
	h("POST /timer/stop", s.stopTimer)
	h("GET /projects", s.getProjects)
	h("GET /search", s.search)
	h("GET /days", s.getDays)
	h("PUT /days/{date}/order", s.putOrder)
	h("PUT /days/{date}/state", s.putDayState)
	h("GET /days/{date}/review", s.review)
	h("GET /tasks/titles", s.titles)
	h("GET /tasks/{id}", s.getTask)
	h("PATCH /tasks/{id}", s.patchTask)
	h("POST /tasks", s.createTask)
	h("POST /tasks/{id}/move", s.moveTask)
	h("POST /tasks/{id}/done", s.done)
	h("POST /tasks/{id}/reopen", s.reopen)
	h("POST /tasks/{id}/block", s.block)
	h("POST /tasks/{id}/unblock", s.unblock)
	h("DELETE /tasks/{id}", s.deleteTask)
	h("GET /tasks/{id}/file", s.getFile(false))
	h("PUT /tasks/{id}/file", s.putFile(false))
	h("POST /tasks/{id}/edit", s.openEditor)
	h("POST /undo", s.undo)
	h("GET /backlog", s.backlog)
	h("GET /projects/{id}/tree", s.tree)
	h("POST /projects", s.createProject)
	h("PATCH /projects/{id}", s.patchProject)
	h("DELETE /projects/{id}", s.deleteProject)
	h("POST /projects/{id}/move", s.moveProject)
	h("GET /sessions", s.sessions)
	h("GET /time", s.timeReport)
	h("GET /notes", s.notes)
	h("POST /notes", s.createNote)
	h("GET /notes/{id}/file", s.getFile(true))
	h("PUT /notes/{id}/file", s.putFile(true))
	h("DELETE /notes/{id}", s.deleteNote)
	h("GET /ui/{key}", s.getUI)
	h("PUT /ui/{key}", s.putUI)
	return s.auth(mux)
}

// auth checks the bearer token. CORS headers let a dev build in a browser call the API.
func (s *Server) auth(next http.Handler) http.Handler {
	want := []byte("Bearer " + s.token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), want) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing or wrong token"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) wrap(fn handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		s.mu.Lock()
		out, err := fn(r, body)
		if err == nil && out.undo != nil {
			s.undos = append(s.undos, out.undo)
		}
		if err == nil && out.change != nil {
			// The write's own events are announced by this change, not again by the watcher.
			if last, e := s.st.LastSeq(); e == nil {
				s.lastEv = last
			}
		}
		s.mu.Unlock()
		if err != nil {
			var ae apiErr
			switch {
			case errors.As(err, &ae):
				writeJSON(w, ae.code, ae.body)
			case errors.Is(err, store.ErrNotFound):
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
			default:
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			}
			return
		}
		if out.change != nil {
			s.broadcast(*out.change)
		}
		if out.body == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, http.StatusOK, out.body)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.Encode(v)
}

func decode(body []byte, v any) error {
	if len(strings.TrimSpace(string(body))) == 0 {
		return nil
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fail(http.StatusBadRequest, "bad JSON: "+err.Error())
	}
	return nil
}

// undo pops the newest inverse. DESIGN.md asks for undo per client; the one
// app is the one client, so the server keeps one stack.
func (s *Server) undo(*http.Request, []byte) (reply, error) {
	if len(s.undos) == 0 {
		return reply{}, fail(http.StatusConflict, "nothing to undo")
	}
	u := s.undos[len(s.undos)-1]
	s.undos = s.undos[:len(s.undos)-1]
	if err := u(); err != nil {
		return reply{}, err
	}
	return reply{body: map[string]bool{"ok": true}, change: &change{Kind: "undo"}}, nil
}

// stream sends each change as one SSE frame, with a comment every 15 s to keep it open.
func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch := make(chan []byte, 64)
	s.subMu.Lock()
	s.subs[ch] = true
	s.subMu.Unlock()
	defer func() {
		s.subMu.Lock()
		delete(s.subs, ch)
		s.subMu.Unlock()
	}()
	fmt.Fprint(w, ": hello\n\n")
	fl.Flush()
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.stopped:
			return
		case b := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", b)
			fl.Flush()
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		}
	}
}

func (s *Server) broadcast(c change) {
	s.subMu.Lock()
	defer s.subMu.Unlock()
	s.seq++
	b, _ := json.Marshal(struct {
		Seq int64 `json:"seq"`
		change
	}{s.seq, c})
	for ch := range s.subs {
		select {
		case ch <- b:
		default: // a stalled client misses events; it refetches on reconnect
		}
	}
}

// watch announces writes by other processes: a changed data_version means
// another connection committed. New events name their task; a write without
// events (a reorder, a project edit) sends reset. Edited files send file.
func (s *Server) watch() {
	version, _ := s.st.DataVersion()
	tick := time.NewTicker(s.poll)
	defer tick.Stop()
	n := 0
	for {
		select {
		case <-s.stopped:
			return
		case <-tick.C:
		}
		n++
		var out []change
		s.mu.Lock()
		if v, err := s.st.DataVersion(); err == nil && v != version {
			version = v
			out = s.externalChanges()
		}
		if n%max(1, int(time.Second/s.poll)) == 0 {
			out = append(out, s.fileChanges()...)
		}
		s.mu.Unlock()
		for _, c := range out {
			s.broadcast(c)
		}
	}
}

func (s *Server) externalChanges() []change {
	evs, err := s.st.EventsAfter(s.lastEv)
	if err != nil || len(evs) == 0 {
		return []change{{Kind: "reset"}}
	}
	s.lastEv = evs[len(evs)-1].Seq
	sn, _ := s.st.Load()
	project := map[store.ID]store.ID{}
	if sn != nil {
		for _, t := range sn.Tasks {
			project[t.ID] = t.Project
		}
	}
	var out []change
	seen := map[change]bool{}
	for _, e := range evs {
		c := change{Kind: "task", Task: string(e.Task), Project: string(project[e.Task])}
		if e.Kind == store.EvStart || e.Kind == store.EvStop {
			c.Kind = "timer"
		}
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// scanFiles maps each task and note file to its mtime.
func (s *Server) scanFiles() map[string]time.Time {
	out := map[string]time.Time{}
	for _, dir := range []string{"tasks", "notes"} {
		entries, _ := os.ReadDir(filepath.Join(s.st.Dir, dir))
		for _, e := range entries {
			if info, err := e.Info(); err == nil && strings.HasSuffix(e.Name(), ".md") {
				out[dir+"/"+e.Name()] = info.ModTime()
			}
		}
	}
	return out
}

func (s *Server) fileChanges() []change {
	now := s.scanFiles()
	var out []change
	for k, t := range now {
		if old, ok := s.files[k]; ok && old.Equal(t) {
			continue
		}
		dir, name, _ := strings.Cut(k, "/")
		id := strings.TrimSuffix(name, ".md")
		if dir == "tasks" {
			out = append(out, change{Kind: "file", Task: id})
		} else {
			out = append(out, change{Kind: "file", Note: id})
		}
	}
	s.files = now
	return out
}
