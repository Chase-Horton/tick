package store

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Dir   string
	Links map[string]string // folder path (absolute or ~) to project name
	UI    UI
	Serve Serve
	Az    Az
}

// Az holds the [az] keys: state names that override the ones tk az derives
// from each work item type's state categories.
type Az struct {
	BlockedState string                       // default "Blocked"
	States       map[string]map[string]string // work item type to level (open, started, blocked, done, cancelled) to state
}

// AzLevels are the keys an [az.states."<type>"] table may set.
var AzLevels = []string{"open", "started", "blocked", "done", "cancelled"}

// UI holds the [ui] keys, validated and defaulted at load.
type UI struct {
	Board string // tree | agenda
	Theme string // rich | ansi
	Icons string // nerd | plain
}

// Serve holds the [serve] keys.
type Serve struct {
	Port int // default 7878
}

var uiChoices = []struct {
	key     string
	field   func(*UI) *string
	choices []string // the first is the default
}{
	{"board", func(u *UI) *string { return &u.Board }, []string{"tree", "agenda"}},
	{"theme", func(u *UI) *string { return &u.Theme }, []string{"rich", "ansi"}},
	{"icons", func(u *UI) *string { return &u.Icons }, []string{"nerd", "plain"}},
}

func ConfigPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "tk", "config.toml"), nil
}

func LoadConfig() (Config, error) {
	var c Config
	path, err := ConfigPath()
	if err != nil {
		return c, err
	}
	var file struct {
		Dir   string            `toml:"dir"`
		Links map[string]string `toml:"links"`
		UI    struct {
			Board string `toml:"board"`
			Theme string `toml:"theme"`
			Icons string `toml:"icons"`
		} `toml:"ui"`
		Serve struct {
			Port int `toml:"port"`
		} `toml:"serve"`
		Az struct {
			BlockedState string                       `toml:"blocked_state"`
			States       map[string]map[string]string `toml:"states"`
		} `toml:"az"`
	}
	if _, err := toml.DecodeFile(path, &file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return c, err
	}
	c.Dir, c.Links = file.Dir, file.Links
	c.UI = UI(file.UI)
	for _, k := range uiChoices {
		v := k.field(&c.UI)
		if *v == "" {
			*v = k.choices[0]
		}
		if !slices.Contains(k.choices, *v) {
			return c, fmt.Errorf("[ui] %s = %q, want one of %s", k.key, *v, strings.Join(k.choices, ", "))
		}
	}
	c.Az = Az(file.Az)
	if c.Az.BlockedState == "" {
		c.Az.BlockedState = "Blocked"
	}
	for typ, levels := range c.Az.States {
		for k := range levels {
			if !slices.Contains(AzLevels, k) {
				return c, fmt.Errorf("[az.states.%q] %s: want one of %s", typ, k, strings.Join(AzLevels, ", "))
			}
		}
	}
	c.Serve.Port = file.Serve.Port
	if c.Serve.Port == 0 {
		c.Serve.Port = 7878
	}
	if dir := os.Getenv("TK_DIR"); dir != "" {
		c.Dir = dir
	}
	if c.Dir == "" {
		c.Dir = "~/work-todo"
	}
	c.Dir, err = expandHome(c.Dir)
	return c, err
}

func expandHome(p string) (string, error) {
	rest, ok := strings.CutPrefix(p, "~")
	if !ok || rest != "" && rest[0] != '/' && rest[0] != '\\' {
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return home + rest, nil
}

// LinkedProject returns the project linked to cwd or its deepest linked ancestor.
func (c Config) LinkedProject(cwd string) (string, bool) {
	best, bestLen := "", -1
	for path, project := range c.Links {
		p := LinkPath(path)
		if (cwd == p || strings.HasPrefix(cwd, strings.TrimSuffix(p, string(filepath.Separator))+string(filepath.Separator))) && len(p) > bestLen {
			best, bestLen = project, len(p)
		}
	}
	return best, bestLen >= 0
}

// LinkPath turns a [links] key into a clean absolute path.
func LinkPath(key string) string {
	p, err := expandHome(key)
	if err != nil {
		return key
	}
	return filepath.Clean(p)
}

// UpdateLinks rewrites config.toml with the links fn leaves behind. Other keys
// are kept; comments are lost because the file goes through the toml encoder.
func UpdateLinks(fn func(links map[string]string)) error {
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	file := map[string]any{}
	if _, err := toml.DecodeFile(path, &file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	links := map[string]string{}
	if old, ok := file["links"].(map[string]any); ok {
		for k, v := range old {
			if s, ok := v.(string); ok {
				links[k] = s
			}
		}
	}
	fn(links)
	if len(links) == 0 {
		delete(file, "links")
	} else {
		file["links"] = links
	}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(file); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeAtomic(path, buf.Bytes())
}
