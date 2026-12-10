package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"tk/internal/store"
)

var version = "0.2.0"

const usage = `usage: tk <command> [args]

  [ls] [project] [-A] [-d]       list tasks; in a linked folder, that project in full
                                 (-A: every project in full, -d: include done and cancelled)
  add                            form: name, project, description, priority, due date
  add title words [-p proj] [-u parent] [!h|!m|!l] [due:<date>] [@<date>] [#tag]...
                                 dates: YYYY-MM-DD, today, tomorrow, mon..sun, +Nd
  edit [id|query]                open the task's file in $VISUAL/$EDITOR/nvim/vi;
                                 no argument opens the running task's file
  start [id|query]               start the timer, stopping any other
  stop, pause                    stop the timer
  resume                         restart the last task
  status [--short]               running task and elapsed time
  done [id|query] [-y]           complete a task (-y: its open subtasks too)
  block <id|query> [reason...]   mark blocked, waiting on someone outside
  unblock <id|query>
  seq <id|query>                 turn sequence order of the subtasks on or off
  project add <name> | rename <old> <new> | rm <name> [-y]
  link [project]                 link this folder to a project (rewrites config.toml,
                                 which drops its comments)
  unlink                         remove this folder's link
  time [--week|--month] [--by task|project|day]
  restore                        rebuild tk.db from tk.jsonl
  export                         print the tk.jsonl copy of the database
  config                         print the data folder
  --version                      print the version
`

type app struct {
	cfg   store.Config
	st    *store.Store
	cwd   string
	in    *bufio.Reader
	out   io.Writer
	errw  io.Writer
	now   time.Time
	color bool
	tty   bool // stdin and stdout are terminals: prompts and the form may run
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "tk:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cmd := "ls"
	if len(args) > 0 && (!strings.HasPrefix(args[0], "-") || isMeta(args[0])) {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "--version", "-v", "version":
		fmt.Println("tk", version)
		return nil
	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil
	}
	cfg, err := store.LoadConfig()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	cwd, _ := os.Getwd()
	a := &app{
		cfg:   cfg,
		cwd:   cwd,
		in:    bufio.NewReader(os.Stdin),
		out:   os.Stdout,
		errw:  os.Stderr,
		now:   time.Now(),
		color: isTTY(os.Stdout) && os.Getenv("NO_COLOR") == "",
		tty:   isTTY(os.Stdin) && isTTY(os.Stdout),
	}
	commands := map[string]func([]string) error{
		"ls":      a.ls,
		"add":     a.add,
		"edit":    a.edit,
		"start":   a.start,
		"stop":    a.stop,
		"pause":   a.stop,
		"resume":  a.resume,
		"status":  a.status,
		"done":    a.done,
		"block":   a.block,
		"unblock": a.unblock,
		"seq":     a.seq,
		"project": a.project,
		"link":    a.link,
		"unlink":  a.unlink,
		"time":    a.timeReport,
		"export":  a.export,
	}
	switch cmd {
	case "config":
		fmt.Fprintln(a.out, cfg.Dir)
		return nil
	case "restore":
		if len(args) > 0 {
			return errors.New("usage: tk restore")
		}
		if err := store.Restore(cfg.Dir); err != nil {
			return err
		}
		fmt.Fprintln(a.out, "rebuilt tk.db from tk.jsonl; the old database is tk.db.bak")
		return nil
	}
	fn, ok := commands[cmd]
	if !ok {
		return fmt.Errorf("unknown command %q\n\n%s", cmd, usage)
	}
	if a.st, err = store.Open(cfg.Dir); err != nil {
		return err
	}
	defer a.st.Close()
	return fn(args)
}

func isMeta(arg string) bool {
	switch arg {
	case "--version", "-v", "-h", "--help":
		return true
	}
	return false
}

func isTTY(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// parseArgs lets flags and positional args mix, as in `tk add title -p proj`.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	fs.SetOutput(io.Discard)
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, errors.New("see tk help")
			}
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos, args = append(pos, args[0]), args[1:]
	}
}

func (a *app) today() store.Date { return store.DateOf(a.now) }

func (a *app) linked() (string, bool) { return a.cfg.LinkedProject(a.cwd) }

func (a *app) paint(code, s string) string {
	if !a.color || s == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func hm(d time.Duration) string {
	m := int(d / time.Minute)
	return fmt.Sprintf("%d:%02d", m/60, m%60)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n+1 {
		return s
	}
	return string(r[:n]) + "…"
}

// choose prints a numbered list on stderr and reads the chosen number from stdin.
func (a *app) choose(labels []string) (int, error) {
	for i, l := range labels {
		fmt.Fprintf(a.errw, "%3d  %s\n", i+1, l)
	}
	fmt.Fprint(a.errw, "number: ")
	line, err := a.in.ReadString('\n')
	if err != nil && line == "" {
		return 0, errors.New("nothing chosen")
	}
	n, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || n < 1 || n > len(labels) {
		return 0, fmt.Errorf("pick a number from 1 to %d", len(labels))
	}
	return n - 1, nil
}

// confirm asks a yes/no question on a terminal. Without one it reports false.
func (a *app) confirm(question string) bool {
	if !a.tty {
		return false
	}
	fmt.Fprint(a.errw, question+" [y/N] ")
	line, _ := a.in.ReadString('\n')
	return strings.EqualFold(strings.TrimSpace(line), "y")
}
