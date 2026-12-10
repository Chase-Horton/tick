package main

import (
	"errors"
	"os"

	"github.com/Chase-Horton/tick/internal/az"
	"github.com/Chase-Horton/tick/internal/theme"
	"github.com/Chase-Horton/tick/internal/tui"
)

func (a *app) ui(args []string) error {
	if len(args) > 0 {
		return errors.New("usage: tk ui")
	}
	if !a.tty {
		return errors.New("tk ui needs a terminal")
	}
	linked, _ := a.linked()
	return tui.Run(tui.Options{
		Store:  a.st,
		Theme:  theme.New(a.cfg.UI.Theme, a.cfg.UI.Icons, os.Getenv("NO_COLOR") == ""),
		Linked: linked,
		Editor: editorCommand,
		Open:   az.OpenURL,
	})
}
