package store

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Dir   string
	Links map[string]string // folder path (absolute or ~) to project name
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
	}
	if _, err := toml.DecodeFile(path, &file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return c, err
	}
	c.Dir, c.Links = file.Dir, file.Links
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
