package store_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chase-Horton/tick/internal/store"
)

func TestLoadConfig(t *testing.T) {
	cases := []struct {
		name, file, env, want string
	}{
		{name: "missing file", want: "HOME/work-todo"},
		{name: "missing dir key", file: "other = 1\n", want: "HOME/work-todo"},
		{name: "dir with tilde", file: `dir = "~/notes/tk"` + "\n", want: "HOME/notes/tk"},
		{name: "absolute dir", file: `dir = "/srv/todo"` + "\n", want: "/srv/todo"},
		{name: "TK_DIR overrides file", file: `dir = "/srv/todo"` + "\n", env: "~/override", want: "HOME/override"},
		{name: "wsl path kept as-is", file: `dir = '\\wsl.localhost\Ubuntu\home\me\work-todo'` + "\n", want: `\\wsl.localhost\Ubuntu\home\me\work-todo`},
		{name: "tilde inside a name is not expanded", file: `dir = "~bob/x"` + "\n", want: "~bob/x"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
			t.Setenv("TK_DIR", c.env)
			if c.file != "" {
				path, err := store.ConfigPath()
				if err != nil {
					t.Fatal(err)
				}
				os.MkdirAll(filepath.Dir(path), 0o755)
				os.WriteFile(path, []byte(c.file), 0o644)
			}
			cfg, err := store.LoadConfig()
			if err != nil {
				t.Fatal(err)
			}
			want := c.want
			if len(want) >= 4 && want[:4] == "HOME" {
				want = home + want[4:]
			}
			if cfg.Dir != want {
				t.Errorf("Dir = %q, want %q", cfg.Dir, want)
			}
		})
	}
}

func TestLoadConfigRejectsBadToml(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("TK_DIR", "")
	path, _ := store.ConfigPath()
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte("dir = \n"), 0o644)
	if _, err := store.LoadConfig(); err == nil {
		t.Error("want an error for malformed toml")
	}
}

func TestLinks(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("TK_DIR", "/data")
	path, _ := store.ConfigPath()
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte("# a comment\ndir = \"/srv/todo\"\n[links]\n\"~/code\" = \"code\"\n"), 0o644)
	err := store.UpdateLinks(func(links map[string]string) { links[home+"/code/api"] = "api" })
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := store.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		home + "/code":         "code",
		home + "/code/web/src": "code",
		home + "/code/api":     "api",
		home + "/code/api/x/y": "api",
		home + "/code-other":   "",
		home:                   "",
	}
	for dir, want := range cases {
		got, ok := cfg.LinkedProject(dir)
		if got != want || ok != (want != "") {
			t.Errorf("LinkedProject(%q) = %q, %v; want %q", dir, got, ok, want)
		}
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), `dir = "/srv/todo"`) {
		t.Errorf("other keys must survive a links rewrite:\n%s", b)
	}
}

func TestUIConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	path, _ := store.ConfigPath()
	os.MkdirAll(filepath.Dir(path), 0o755)
	cfg, err := store.LoadConfig()
	if err != nil || cfg.UI != (store.UI{Board: "tree", Theme: "rich", Icons: "nerd"}) {
		t.Errorf("defaults = %+v, %v", cfg.UI, err)
	}
	os.WriteFile(path, []byte("[ui]\nboard = \"agenda\"\ntheme = \"ansi\"\nicons = \"plain\"\n"), 0o644)
	if cfg, err = store.LoadConfig(); err != nil || cfg.UI != (store.UI{Board: "agenda", Theme: "ansi", Icons: "plain"}) {
		t.Errorf("set = %+v, %v", cfg.UI, err)
	}
	os.WriteFile(path, []byte("[ui]\nboard = \"kanban\"\n"), 0o644)
	if _, err = store.LoadConfig(); err == nil || !strings.Contains(err.Error(), "tree, agenda") {
		t.Errorf("bad board error = %v", err)
	}
}
