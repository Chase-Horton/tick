package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type config struct {
	base  *url.URL
	token string
}

// loadConfig finds `tk serve` and its token. TK_SERVE_URL and TK_TOKEN override.
// Otherwise the token is read once from WSL's ~/.config/tk/serve.token.
func loadConfig() config {
	raw := os.Getenv("TK_SERVE_URL")
	if raw == "" {
		raw = "http://127.0.0.1:7878"
	}
	u, err := url.Parse(raw)
	if err != nil {
		u, _ = url.Parse("http://127.0.0.1:7878")
	}
	return config{base: u, token: findToken()}
}

func findToken() string {
	if t := strings.TrimSpace(os.Getenv("TK_TOKEN")); t != "" {
		return t
	}
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(b))
	}
	if p := os.Getenv("TK_TOKEN_FILE"); p != "" {
		return read(p)
	}
	// \\wsl.localhost\<distro>\home\<user>\.config\tk\serve.token
	for _, root := range []string{`\\wsl.localhost`, `\\wsl$`} {
		matches, _ := filepath.Glob(root + `\*\home\*\.config\tk\serve.token`)
		for _, m := range matches {
			if t := read(m); t != "" {
				return t
			}
		}
	}
	// Last resort: ask the default distro.
	out, err := exec.Command("wsl.exe", "-e", "sh", "-c", "cat ~/.config/tk/serve.token").Output()
	if err == nil {
		return strings.TrimSpace(string(out))
	}
	// Linux, for running the shell against a local server.
	if home, err := os.UserHomeDir(); err == nil {
		return read(filepath.Join(home, ".config", "tk", "serve.token"))
	}
	return ""
}

// bridge proxies the frontend's /api calls to tk serve and relays the change
// stream as Wails events, so the token never reaches the page.
type bridge struct {
	cfg    config
	proxy  *httputil.ReverseProxy
	ctx    context.Context
	cancel context.CancelFunc
	client *http.Client

	mu      sync.Mutex
	running *timerState
	native  native
}

type timerState struct {
	ID      string
	Title   string
	Started time.Time
}

func newBridge(cfg config) *bridge {
	p := httputil.NewSingleHostReverseProxy(cfg.base)
	inner := p.Director
	p.Director = func(r *http.Request) {
		inner(r)
		r.URL.Path = strings.TrimPrefix(r.URL.Path, "/api")
		r.Host = cfg.base.Host
		r.Header.Set("Authorization", "Bearer "+cfg.token)
	}
	p.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, err error) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		json.NewEncoder(w).Encode(map[string]string{"error": "tk serve is offline"})
	}
	return &bridge{cfg: cfg, proxy: p, client: &http.Client{Timeout: 10 * time.Second}}
}

func (b *bridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		http.NotFound(w, r)
		return
	}
	b.proxy.ServeHTTP(w, r)
}

func (b *bridge) startup(ctx context.Context) {
	b.ctx, b.cancel = context.WithCancel(ctx)
	b.native = startNative(b)
	go b.streamLoop()
}

func (b *bridge) shutdown(context.Context) {
	if b.cancel != nil {
		b.cancel()
	}
	b.native.stop()
}

// beforeClose hides the window to the tray while a timer runs, so it keeps counting in view.
func (b *bridge) beforeClose(ctx context.Context) bool {
	b.mu.Lock()
	run := b.running != nil
	b.mu.Unlock()
	if run && b.native.hasTray() {
		runtime.WindowHide(ctx)
		return true
	}
	return false
}

func (b *bridge) call(method, path string, body any) (*http.Response, error) {
	var rd *strings.Reader
	if body != nil {
		j, _ := json.Marshal(body)
		rd = strings.NewReader(string(j))
	} else {
		rd = strings.NewReader("")
	}
	req, err := http.NewRequestWithContext(b.ctx, method, b.cfg.base.JoinPath(path).String(), rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+b.cfg.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return b.client.Do(req)
}

// streamLoop reads GET /stream and re-emits each event. It retries every two seconds.
func (b *bridge) streamLoop() {
	online := true
	set := func(v bool) {
		if v != online {
			online = v
			runtime.EventsEmit(b.ctx, "tk:online", v)
		}
	}
	for b.ctx.Err() == nil {
		req, _ := http.NewRequestWithContext(b.ctx, "GET", b.cfg.base.JoinPath("/stream").String(), nil)
		req.Header.Set("Authorization", "Bearer "+b.cfg.token)
		req.Header.Set("Accept", "text/event-stream")
		res, err := http.DefaultClient.Do(req)
		if err == nil && res.StatusCode == http.StatusOK {
			set(true)
			b.refreshTimer()
			sc := bufio.NewScanner(res.Body)
			for sc.Scan() {
				line := sc.Text()
				if !strings.HasPrefix(line, "data:") {
					continue
				}
				var ev map[string]any
				if json.Unmarshal([]byte(strings.TrimSpace(line[5:])), &ev) == nil {
					runtime.EventsEmit(b.ctx, "tk:event", ev)
					if ev["kind"] != "file" {
						b.refreshTimer()
					}
				}
			}
			res.Body.Close()
		} else if res != nil {
			res.Body.Close()
		}
		set(false)
		select {
		case <-b.ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// refreshTimer reads GET /timer for the tray tooltip and menu.
func (b *bridge) refreshTimer() {
	res, err := b.call("GET", "/timer", nil)
	if err != nil {
		return
	}
	defer res.Body.Close()
	var t *struct {
		Task struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"task"`
		Started time.Time `json:"started"`
	}
	if json.NewDecoder(res.Body).Decode(&t) != nil {
		return
	}
	b.mu.Lock()
	if t == nil {
		b.running = nil
	} else {
		b.running = &timerState{ID: t.Task.ID, Title: t.Task.Title, Started: t.Started}
	}
	b.mu.Unlock()
	b.native.update()
}

func (b *bridge) timer() *timerState {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.running
}

// tooltip is the tray text: the running task and its session time.
func (b *bridge) tooltip() string {
	t := b.timer()
	if t == nil {
		return "tk: no timer running"
	}
	d := time.Since(t.Started).Round(time.Minute)
	return fmt.Sprintf("%s · %d:%02d", t.Title, int(d.Hours()), int(d.Minutes())%60)
}

func (b *bridge) pause() {
	if res, err := b.call("POST", "/timer/stop", map[string]any{}); err == nil {
		res.Body.Close()
	}
}

func (b *bridge) complete() {
	if t := b.timer(); t != nil {
		if res, err := b.call("POST", "/tasks/"+url.PathEscape(t.ID)+"/done", map[string]any{}); err == nil {
			res.Body.Close()
		}
	}
}

func (b *bridge) show() {
	runtime.WindowShow(b.ctx)
	runtime.WindowUnminimise(b.ctx)
}

// openRunning brings the window forward in Focus on the running task.
func (b *bridge) openRunning() {
	b.show()
	if t := b.timer(); t != nil {
		runtime.EventsEmit(b.ctx, "tk:open", t.ID)
	}
}

// toggleTimer lets the page decide: it knows the selected task.
func (b *bridge) toggleTimer() { runtime.EventsEmit(b.ctx, "tk:timer-toggle") }

func (b *bridge) quickAdd() {
	b.show()
	runtime.EventsEmit(b.ctx, "tk:quick-add")
}
