package az

import (
	"errors"
	"os"
	"os/exec"
	"strings"
)

// OpenURL opens a link in the browser: $BROWSER when set, else wslview,
// xdg-open or explorer.exe, whichever exists. It does not wait for the
// browser; explorer.exe exits 1 even when it worked.
func OpenURL(u string) error {
	var argv []string
	if b := strings.Fields(strings.Split(os.Getenv("BROWSER"), ":")[0]); len(b) > 0 {
		argv = b
	} else {
		for _, name := range []string{"wslview", "xdg-open", "explorer.exe"} {
			if path, err := exec.LookPath(name); err == nil {
				argv = []string{path}
				break
			}
		}
	}
	if argv == nil {
		return errors.New("no browser opener: set $BROWSER, or install wslview or xdg-open")
	}
	cmd := exec.Command(argv[0], append(argv[1:], u)...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
