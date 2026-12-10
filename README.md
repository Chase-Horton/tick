# tk

A fast terminal todo tracker with a built-in timer. Tasks live in SQLite, each task has its own markdown file you edit in nvim, and a sorted text copy of the database (`tk.jsonl`) can be versioned with git.

## Install

```sh
go install github.com/Chase-Horton/tick/cmd/tk@latest   # puts tk in ~/go/bin
tk --version
```

Prebuilt binaries for Linux, macOS and Windows, and the Windows desktop app, are on the [releases page](https://github.com/Chase-Horton/tick/releases).

Go 1.26 is required. Go downloads it automatically if an older Go is installed.

## Where your data lives

```
~/work-todo/          the data folder (change it in config)
  tk.db               the database, keep it out of git
  tk.jsonl            a sorted text copy, rewritten on every change; commit this
  tasks/<id>.md       one file per task: "# Title", then your description
  notes/<id>.md       project notes
  trash/              files of deleted tasks
```

`tk config` prints the data folder. To version your todos, run `git init` in it and add `tk.db*` to its `.gitignore`.

## Config

`~/.config/tk/config.toml`:

```toml
dir = "~/work-todo"   # data folder; TK_DIR in the environment overrides it

[ui]
board = "tree"        # tree | agenda: what plain `tk` prints
theme = "rich"        # rich (truecolor palette) | ansi (your terminal's 16 colours)
icons = "nerd"        # nerd (needs a Nerd Font) | plain (Unicode)

[serve]
port = 7878

[az]                  # Azure Boards state names; see Azure Boards below
blocked_state = "Blocked"

[links]               # written by `tk link`
"~/code/acme-api" = "acme-api"
```

`NO_COLOR` turns colour off. `CLICOLOR_FORCE` forces it on when output is not a terminal.

## Picking a task

Commands that take `<id|query>` accept:

- part of the title, case-insensitive: `tk start token` matches "Fix token refresh race"
- nothing: a numbered list appears, and you type a number
- a task id, if you know it (ids are never shown on screen, but they are the file names in `tasks/`)

When several tasks match, the numbered list appears.

## Dates and durations

| Kind | Accepted forms |
| --- | --- |
| Dates | `2026-12-12`, `today`, `tomorrow`, `mon` to `sun` (the next one, never today), `+3d` |
| Durations | `90m`, `1h30`, `2h` |

## Viewing tasks

| Command | What it does |
| --- | --- |
| `tk` or `tk ls [project]` | Prints the board in the layout set by `[ui] board`. In a folder linked to a project, that project is shown in full and the others as one line each. |
| `tk tree [project]` | The board as a tree per project, whatever the config says. |
| `tk agenda [project]` | The board grouped by Overdue, Today, This week and Later, with the running task in a banner on top. |
| `tk ui` | Opens the interactive panel. See [The panel](#the-panel). |

Flags for all three board commands:
- `-A` shows every project in full, even in a linked folder.
- `-d` includes done and cancelled tasks. Without it, only tasks finished today are shown.

What the board shows:
- ○ open, ✔ done, ▶ running, ⊘ blocked, ⧗ waiting for an earlier step in a sequence
- ① ② ③ steps of a sequence group
- coloured priority marks
- relative due dates such as `tomorrow` or `1d late`
- `≣` when the task's file has text below its heading
- logged time against the estimate, such as `0:42/2:00`
- a footer with counts and today's tracked time

## Adding and changing tasks

| Command | What it does |
| --- | --- |
| `tk add` | Opens a form with name, project, description, priority, due date and estimate. Enter moves to the next field, Shift+Tab goes back, Ctrl+S saves from any field, Esc cancels. |
| `tk add <title words> [options]` | Adds a task in one line, without quotes. See below. |
| `tk est <task> <duration>` | Sets the estimate. Use `-` to clear it. |
| `tk edit [task]` | Opens the task's file in `$VISUAL`, `$EDITOR`, `nvim` or `vi`. With no argument, opens the running task's file. If you change the `# ` heading, the task is renamed. |
| `tk done [task] [-y]` | Completes a task. On a parent with open subtasks it asks whether to complete them too, and `-y` answers yes. Completing the running task stops its timer. |
| `tk block <task> [reason...]` | Marks a task blocked: you are waiting on someone outside. Stops its timer if it is running. |
| `tk unblock <task>` | Clears the block. |
| `tk seq <task>` | Turns sequence order on or off for a task's subtasks. In a sequence, only the first open step is workable, and later steps show as waiting. |

Options for one-line `tk add`:

| Option | Meaning |
| --- | --- |
| `-p <project>` | Project. Defaults to the linked project, else `inbox`. A new name creates the project. |
| `-u <parent>` | Adds it as a subtask of that task. |
| `!h` `!m` `!l` | Priority high, medium, low. |
| `due:<date>` | Deadline. |
| `@<date>` | The day you plan to work on it. |
| `est:<duration>` | Estimate. |
| `#tag` | Tag. Repeat for more tags. |

Example:

```sh
tk add fix token refresh race -p acme-api !h due:fri est:1h30 #backend
```

### Blocked and waiting

- A blocked task shows red with `blocked 3d` and its reason.
- A group shows red when its work has stopped. For a sequence, that means its current step is blocked. For an unordered group, every open subtask is blocked.
- A project shows red under the same rule.
- Later steps of a sequence show ⧗ waiting, not red.

## Timer

One timer runs at a time.

| Command | What it does |
| --- | --- |
| `tk start [task]` | Starts the timer on a task and stops any other. On a sequence group, it starts the current step. On an unordered group, it asks which subtask. On a waiting task, it starts anyway and prints a warning. |
| `tk stop` or `tk pause` | Stops the timer. |
| `tk resume` | Restarts the last task you stopped. |
| `tk status` | The running task and elapsed time. |
| `tk status --short` | One short line, or nothing when idle. Use it in a tmux status bar or shell prompt. |

Running any of these twice does nothing extra. A parent's time is the sum of its subtasks' time.

## Notes

| Command | What it does |
| --- | --- |
| `tk note [title] [-p project]` | Creates a project note and opens it in your editor. If you quit without writing anything, the note is deleted. The project is `-p`, else the linked project, else `inbox`. |
| `tk notes [project]` | Lists notes with numbers. Type a number to open one. |

Writing a task's id as `^id` in a note links the note to that task in `tk ui`.

## Projects and folder links

| Command | What it does |
| --- | --- |
| `tk project add <name>` | Creates a project. |
| `tk project rename <old> <new>` | Renames a project, and updates folder links to it. |
| `tk project rm <name> [-y]` | Deletes a project. It asks first if the project has open tasks, and `-y` skips the question. Its task files move to `trash/`. |
| `tk link [project]` | Links the current folder to a project. With no argument, you pick from a list. Inside a linked folder or any subfolder, `tk add` and `tk note` default to that project, and `tk` shows it first. This rewrites `config.toml`, which drops any comments in it. |
| `tk unlink` | Removes the current folder's link. |

## Reports

```sh
tk <report> [filters] [-A]
```

| Report | Shows |
| --- | --- |
| `tk next` | Open, workable tasks ranked by urgency, which counts priority, due date, age, the running timer, and whether other tasks wait on it. Blocked and waiting tasks are left out. |
| `tk active` | Open tasks that have time logged. |
| `tk overdue` | Open tasks past their due date. |
| `tk completed` | Tasks completed in the last 14 days. |
| `tk projects` | Open, done and total counts per project, with percent complete. |
| `tk history` | Tasks added and completed per week. |
| `tk burndown` | A text chart of open tasks over time. |
| `tk blocked` | Blocked tasks, longest-blocked first, with reasons. Also lists red groups and projects, and names the task holding each one up. |
| `tk time [--week\|--month] [--by task\|project\|day]` | Time logged. Defaults to today, grouped by project. |

Reports show 20 rows. `-A` shows all of them.

Filters, which can be combined:

| Filter | Keeps |
| --- | --- |
| `project:<name>` | tasks in that project |
| `+tag` and `-tag` | tasks with or without a tag |
| `pri:h`, `pri:m`, `pri:l` | tasks with that priority |
| `due:<date>` | tasks due on that date |
| `due.before:<date>` | tasks due before that date |

Example:

```sh
tk next project:acme-api +backend
```

## The panel

`tk ui` opens a two-pane panel: projects on the left and the task tree on the right. A preview of the selected task's file can open on the right. The bottom line shows the task's details and the running timer.

- **In a linked folder,** the panel opens with the projects pane hidden and the preview open.
- **Narrow terminals:** below 100 columns, the preview gives way. Below 60, only the tree shows.

| Keys | Action |
| --- | --- |
| `j` `k`, `gg` `G` | Move, jump to top, jump to bottom |
| `h` `l` | Focus the projects pane or the task tree |
| `\` | Swap the projects pane for the preview |
| `p` | Show or hide the preview |
| `Ctrl-d` `Ctrl-u` | Scroll the preview |
| `Tab` | Switch between tasks and notes |
| `f` | Fold or unfold |
| `o` | New task below the cursor |
| `a` | New subtask |
| `n` | New task with the full form, or the next search match while searching |
| `c` | Rename |
| `i` | Edit fields: name, project, priority, due date, planned date, estimate |
| `dd` | Delete. Its file goes to `trash/`. |
| `u` | Undo |
| `x` | Toggle done |
| `s` | Start or stop the timer |
| `b` | Block or unblock, asking for a reason |
| `=` | Turn sequence order on or off |
| `J` `K` | Move down or up |
| `>` `<` | Indent or outdent |
| `m` | Move to another project |
| `e` | Open the task's or note's file in your editor, then return to the panel |
| `E` | Open the running task's file |
| `gx` | Open the task's Azure Boards card in the browser |
| `/` `n` `N` | Search, next match, previous match |
| `?` | Show the keys |
| `q` | Quit |

In the projects pane:
- `o` creates a project.
- `c` renames it.
- `dd` deletes it.
- `J` and `K` reorder projects.

Changes made from another shell, such as a `tk start`, show up within about a second.

## Backup and restore

| Command | What it does |
| --- | --- |
| `tk export` | Prints the `tk.jsonl` copy of the database. |
| `tk restore` | Rebuilds `tk.db` from `tk.jsonl`. The old database is kept as `tk.db.bak`. If the rebuilt copy does not match exactly, the old database is put back. |

To restore on a new machine, clone your data repo and run `tk restore`.

## Azure Boards

tk can pull the Azure Boards cards assigned to you, make tasks from them, and keep each linked task and its card in step. A linked task shows a dim `◈ #4301` chip in the board, `tk ui` and the Windows app.

| Command | What it does |
| --- | --- |
| `tk az ls` | Lists your open cards: number, title, state, type, and the task each is linked to. |
| `tk az new <card#>... [-p project]` | Makes a task from each card, with the card's description as the file body in markdown. Without `-p` it uses the linked folder's project, or asks. |
| `tk az link <card#> <task>` | Links an existing task. A card links to one task, and a task to one card. The next sync gives the task the card's title. |
| `tk az unlink <task>` | Removes the link. |
| `tk az status` | Shows what changed since the last sync, like `git status`: changes to push, changes to pull, conflicts, and cards assigned to you with no task. |
| `tk az sync [--dry-run]` | Pushes what changed in tk and pulls what changed in Azure: title, state and description. |
| `tk az sync --ours` or `--theirs` | Settles every field changed on both sides: `--ours` pushes tk's value, `--theirs` takes Azure's. `--ours=<field>` and `--theirs=<field>` settle one field: `title`, `state` or `desc`. |
| `tk az open [task]` | Opens the card in the browser. With no task, it opens the running task's card. |

**Sign-in.** tk uses the Azure CLI only: it runs `az account get-access-token` once per command. No personal access token is needed. Run once:

```sh
az login
az devops configure --defaults organization=https://dev.azure.com/<org> project=<project>
```

**What syncs.** Title, state and description sync both ways. Logged time stays in tk: tk never writes Completed Work or any other time field. Each link remembers the card's title, state and description, and the task file's body, as of the last sync. Status compares each field on each side with that, like git's merge base.

- Only tk changed a field: sync pushes it. Only Azure changed it: sync pulls it. Both changed it to the same value: nothing is written. Both changed it to different values: that field is a conflict and is not written, while the card's other fields still sync.
- Title: a rename in tk sets the card's title. A rename in Azure renames the task and rewrites the file's heading.
- Description: the task file's body, everything below the first `# ` heading, is the card's description. tk sends it as HTML and writes the card's HTML back as markdown, keeping the heading. Status shows how many lines change, as in `description (+3 −1)`. Blank lines and trailing whitespace at the ends do not count as a change.
- State, tk to Azure: done, blocked, started (any timer start), reopened and cancelled set the card's state. A block reason is posted as a comment.
- State, Azure to tk: a Proposed or In Progress card unblocks or reopens the task. The blocked state blocks it, with the reason `blocked in Azure`. Resolved or Completed marks the task done, without its subtasks; status lists how many subtasks are still open. Removed cancels the task.
- A card deleted or assigned to someone else is shown, and the task is left alone.
- Writes test the card's revision, so a card edited in Azure while you sync is reported, not overwritten.

Status shows one line per card and direction, listing the fields:

```
Changes to push (tk az sync):
  ↑ #4301 Fix token race   title, state Active → Closed
Changes to pull:
  ↓ #4310 Login with SSO   title, description (+3 −1)
Conflicts (tk az sync --ours[=field] | --theirs[=field]):
  ! #4312 Deploy           state (tk: done · Azure: New)
```

A link made with `tk az link`, or by an older tk, has no description base yet. Its first sync fills whichever side is empty, and calls two different texts a conflict for you to settle with `--ours=desc` or `--theirs=desc`.

**States** come from each work item type's state categories. Never started is the first Proposed state, started the first In Progress state, done the first Completed state, cancelled the first Removed state, and blocked the state named `Blocked`. When a type has no `Blocked` state, blocking pushes the started state and the reason goes in the comment. To use other names:

```toml
[az]
blocked_state = "On Hold"

[az.states."Product Backlog Item"]
started = "Committed"
done = "Done"
```

## Windows app server

```sh
tk serve [--port N]
```

`tk serve` runs the HTTP API that the Windows desktop app uses. It listens on 127.0.0.1 only, on port 7878 unless you set another, and refuses any other address. Each request needs the token in `~/.config/tk/serve.token`, which is created on first run with permissions only you can read. The app itself lives in `desktop/`. See `desktop/README.md`.

## Quick open

tmux, in `~/.tmux.conf`:

```
bind t display-popup -E -w 80% -h 80% "tk ui"
set -g status-right "#(tk status --short)"
set -g status-interval 5
```

Shell aliases:

```sh
alias ts='tk start'
alias tp='tk pause'
alias tn='tk next'
```

## Other commands

| Command | What it does |
| --- | --- |
| `tk config` | Prints the data folder. |
| `tk --version` | Prints the version. |
| `tk help` | Prints the command list. |
