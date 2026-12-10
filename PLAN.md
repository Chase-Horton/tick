# tk: plan

Goal: a work todo tracker you open in one keystroke, with nvim keys, a clean TUI, and a timer you drive from the shell. Task data lives in SQLite. Each task has its own markdown file that you write in nvim. A sorted text copy of the database is versioned with git. A Windows app later shows a Sunsama-style daily plan, a gantt chart of logged time, and time per project.

The binary is `tk`.

## Status

Phases 0 to 4 are built: config, a markdown task file store, a clock log, edit operations, and the CLI. Phase 5 replaces the store under the CLI with SQLite and deletes the markdown parser, edit operations on raw lines, and clock log code. The config loader, CLI command set, timer rules, and `scripts/smoke.sh` carry over.

## Decisions

| Question | Choice | Why |
| --- | --- | --- |
| Language | Go | Bubble Tea and Lip Gloss give a clean TUI with little code. Cross-compiling to Windows is one env var. `tk ls` on 2,000 tasks measured 5.2 ms mean in phase 4. |
| Store | SQLite at `<dir>/tk.db`, kept out of git | Tables answer the reports with plain queries and hold the event history. |
| Git | Every change rewrites `<dir>/tk.jsonl`, sorted, one row per line. `tk restore` rebuilds the database from it. | A binary `.db` gives unreadable diffs and cannot merge. The text copy gives diffs like "task b003 due date changed". |
| SQLite driver | `modernc.org/sqlite` | Pure Go, so the Windows build needs no C compiler. |
| Task text | `tasks/<id>.md`, created with the task, holding `# <title>` and whatever you write below it | You write descriptions in nvim. The file is found by its id. |
| Windows access | `tk serve` in WSL on localhost, built with the Windows app | SQLite locking over `\\wsl.localhost` is unreliable. One process owns the database. |
| Data folder | `dir` in `~/.config/tk/config.toml`, default `~/work-todo`, `TK_DIR` overrides | Built in phase 0. |
| Directory links | `[links]` table in config.toml mapping a path to a project | Paths belong to one machine. Nothing lands in your code repos. |
| Git commits | You run git yourself | `tk` never commits. |

## Data shape

```
~/work-todo/              # `dir` in config.toml, a git repo
  tk.db                   # in .gitignore
  tk.jsonl                # sorted copy of every table, versioned
  tasks/b003.md           # "# API endpoints" plus your description
  notes/n7k2.md           # project notes
```

```sql
CREATE TABLE projects (
  id       TEXT PRIMARY KEY,         -- 4 chars [0-9a-z]
  name     TEXT NOT NULL UNIQUE,
  position INTEGER NOT NULL
);

CREATE TABLE tasks (
  id         TEXT PRIMARY KEY,
  project    TEXT NOT NULL REFERENCES projects(id),
  parent     TEXT REFERENCES tasks(id),
  position   INTEGER NOT NULL,       -- order among siblings
  sequential INTEGER NOT NULL DEFAULT 0, -- children run in order
  title      TEXT NOT NULL,          -- mirrors the "# " heading of tasks/<id>.md
  status     TEXT NOT NULL CHECK (status IN ('open','done','cancelled','blocked')),
  priority   TEXT CHECK (priority IN ('h','m','l')),
  due        TEXT,                   -- YYYY-MM-DD, the deadline
  planned    TEXT,                   -- YYYY-MM-DD, the day you plan to work on it
  estimate   INTEGER,                -- minutes, optional
  tags       TEXT NOT NULL DEFAULT '', -- space-separated
  created    TEXT NOT NULL
);

CREATE TABLE notes (
  id      TEXT PRIMARY KEY,
  project TEXT NOT NULL REFERENCES projects(id),
  title   TEXT NOT NULL,
  created TEXT NOT NULL
);

CREATE TABLE events (
  seq    INTEGER PRIMARY KEY,
  task   TEXT NOT NULL,
  at     TEXT NOT NULL,              -- RFC3339
  kind   TEXT NOT NULL CHECK (kind IN ('created','renamed','moved','start','stop',
                                       'block','unblock','done','reopened')),
  detail TEXT NOT NULL DEFAULT ''    -- block reason, old title, old project
);

CREATE TABLE ui_state (
  key   TEXT PRIMARY KEY,            -- e.g. "cursor:<project id>", "last_project"
  value TEXT NOT NULL
);
```

Rules the store enforces:

- Every change writes the task row and its event in one transaction, then rewrites `tk.jsonl` with a temp file and rename.
- The current block reason and date come from the task's latest `block` event.
- Sessions come from replaying `start` and `stop` events. One timer runs at a time. `start X` while Y runs writes `stop Y` then `start X`. `start X` while X runs and `stop` while idle write nothing.
- A task with children never runs its own timer. Its time is its own past sessions plus its descendants' sessions.
- Blocking the running task stops its timer.
- When nvim closes on `tasks/<id>.md`, `tk` reads the `# ` heading. If it differs from `title`, it renames the task and writes a `renamed` event. Renaming in tk rewrites the heading.

## Display rules

- Task ids are never shown on any display: board, `tk ls`, pickers, status lines, confirmations, reports, `tk ui`, Windows app. They stay in the database, in file names, and as an optional argument to commands.

## Blocked and waiting

- **Blocked** is a status you set: you are waiting on someone outside.
- A task with open children is shown red when its work has stopped. For a sequence group, that means its current step (first open child) is red. For an unordered group, every open child is red.
- A project is red under the same rule applied to its top-level tasks.
- Tasks after the current step of a sequence are **waiting**: dim, marked `⧗`, never red.
- Red items show a red `blocked 3d` label in every list.
- `tk next` leaves out red and waiting tasks. `tk start` on a waiting task works and prints one warning.
- `tk start` or `s` on a sequence group starts its current step. On an unordered group it shows a picker of its open, unblocked subtasks.
- `tk done` on a parent with open children asks whether to complete them too. Parents never complete themselves.

## Commands

```
tk [-A|--all] [-d|--done]   taskbook-style board; in a linked folder, that project in full
                            and others as one summary line each
tk add                      form: name, project, description, priority, due date
tk add title words [-p proj] [!h] [due:fri] [@date] [#tag]
tk ui                       the panel
tk edit [id|query]          open tasks/<id>.md in nvim; no argument opens the running task's file
tk start [id|query]         no argument shows the picker
tk stop | tk pause
tk resume
tk status [--short]
tk done [id|query]
tk block <id> [reason...]
tk unblock <id>
tk seq <id>                 turn sequence order on or off
tk link [project] | tk unlink
tk project add|rename|rm
tk note [title]             new project note in nvim; deleted if you quit without writing
tk notes [project]          numbered list, type a number to open
tk next | active | overdue | completed | projects | history | burndown | blocked | time
                            reports; filters project:, +tag, -tag, pri:h, due:today, due.before:<date>
tk restore                  rebuild tk.db from tk.jsonl
tk config
tk serve                    phase 11
```

Form: Enter moves to the next field, Shift+Tab goes back, Ctrl+S saves from any field, Enter on the last field saves, Esc cancels. An empty name blocks saving. The project field defaults to the linked project or `inbox` and completes with Tab. Priority takes one key. Due accepts `2026-12-12`, `fri`, `tomorrow`, `+3d`. The description line is written below the heading in the task's file.

Editor: `$VISUAL`, then `$EDITOR`, then `nvim`, then `vi`.

`tk next` ranks by taskwarrior's urgency coefficients: priority h, m, l add 6.0, 3.9, 1.8; due date up to 12, full when overdue; blocking other tasks (the current step of a sequence with later steps) 8; timer running 4; age up to 2 at one year.

## Board

Two layouts, both picked from the round 2 mockups in `prototypes/board-v2/` (variants B and D). The reference rendering for each is `go run . B` and `go run . D` there.

- **tree** (variant B, the default): one block per project. The header is the project icon, its name, a rule in the project's colour, `done/total`, and a progress bar. Tasks hang off tree guides in the project's colour. Each row has a Nerd Font status icon, priority icon, title, `≡` when the file has text, relative due date (`today`, `tomorrow`, `1d late`), tags, and time. Parents show `done/total`. Sequence steps show their step icon, and waiting steps show `after step N`. Blocked shows `blocked 3d · <reason>` in red. The running task is highlighted with `◀ now`.
- **agenda** (variant D): a full-width NOW banner for the running task, then tasks grouped under Overdue, Today, This week and Later, each row tagged with its project in the project's colour. Subtasks show their parent path dimmed.

Both end with the footer: counts of done, running, open, blocked and overdue tasks, and time tracked today. No ids. Done tasks are hidden except those finished today.

`tk` prints the layout named in config. `tk tree` and `tk agenda` print a given one regardless of the setting. Config keys:

```toml
[ui]
board = "tree"     # tree | agenda
theme = "rich"     # rich (fixed truecolor palette) | ansi (terminal's 16 colours)
icons = "nerd"     # nerd | plain
```

Each project gets a stable colour from the palette, by its position. `tk ui` and the Windows app read the same `theme` and `icons` keys.

## `tk ui`

```
┊ projects (24) ┊ task tree                ┊ preview of tasks/<id>.md ┊
┊               ┊                          ┊                          ┊
 due fri · !h · 2:15 · blocked 3d waiting on sign-off       (detail line)
 acme-api  ▶ b003 API endpoints 0:42                         (status line)
```

- No boxes. One thin vertical rule between panes. One accent colour for the cursor row and the running timer. Red only for blocked and overdue. Secondary text is dim.
- The preview shows the file with light styling: bold headings, styled `**bold**` and `` `code` ``, dim list markers, wrapped lines.
- Widths: projects 24 columns, preview 40% of the rest. Below 100 columns the preview gives way to the projects pane. Below 60 columns only the tree shows.
- Startup in a linked folder: projects pane hidden, linked project selected, preview open. Elsewhere: projects pane open, preview hidden, last project selected. Each project remembers its cursor in `ui_state`.
- Mockups of 2 or 3 styles come before building, and you pick one.

| Key | Action |
| --- | --- |
| `j` `k`, `gg` `G` | move, top, bottom |
| `h` `l` | focus projects pane or task tree |
| `\` | swap the projects pane for the preview |
| `p` | show or hide the preview |
| `Ctrl-d` `Ctrl-u` | scroll the preview |
| `Tab` | switch the tree between Tasks and Notes |
| `f` | fold or unfold |
| `o` | new task below, title inline |
| `a` | new subtask, title inline |
| `n` | new task with the form |
| `c` | rename inline |
| `i` | edit fields in the form: name, project, priority, due date, planned date |
| `dd` | delete, no confirmation |
| `u` | undo |
| `x` | toggle done |
| `s` | start or stop the timer |
| `b` | block or unblock, asks for a reason |
| `=` | turn sequence order on or off |
| `J` `K` | move down or up |
| `>` `<` | indent or outdent |
| `m` | move to another project |
| `e` | open the selected task's or note's file in nvim, return to the panel on close |
| `E` | open the running task's file |
| `/` `n` `N` | search |
| `?` | help |
| `q` | quit |

With the projects pane focused, `o` creates a project, `c` renames, `dd` deletes (asks first if it has open tasks), `J` `K` reorder. Project rows show open and total counts and turn red when blocked.

Quick open: `bind t display-popup -E -w 80% -h 80% "tk ui"` in tmux.

## Phases

Phases 0 to 4 are done. Each later phase lands as one change with its own check.

```
5 SQLite store
└─ 6 task files and the form
   └─ 7 board and links
      └─ 8 notes
         └─ 9 reports
            └─ 10 tk ui
5 ─ 11 tk serve ─ 12 Windows app
```

### 5. SQLite store

- [ ] Depends on 4
- [ ] Files: `internal/store/` (rewritten), `cmd/tk/*.go`, `scripts/smoke.sh`
- [ ] Builds: the schema above with a version number for later migrations, typed store functions for every operation the CLI already has, the timer rules and parent time as queries over `events`, blocked and waiting status, sequence groups, `tk block`, `tk unblock`, `tk seq`, `tk project`, the `tk.jsonl` copy and `tk restore`. Deletes the markdown parser, raw-line edit operations, clock log files and their tests.
- [ ] Verify, unit: every carried-over timer case (start twice, start Y while X runs, midnight and month splits, stray start) against `events`. Blocked and waiting rules on the Q11 example tree, including the project going red. `tk restore` from `tk.jsonl` gives a database whose `tk.jsonl` is byte-identical.
- [ ] Verify, live: `scripts/smoke.sh` passes with the new store, including two processes racing start, stop and resume 100 times with no overlapping sessions.
- [ ] Verify, perf: `tk ls` and `tk` on 2,000 tasks. Fail above 20 ms mean. Every write including the `tk.jsonl` rewrite: fail above 30 ms.

### 6. Task files and the form

- [ ] Depends on 5
- [ ] Files: `internal/store/files.go`, `internal/form/`, `cmd/tk/*.go`
- [ ] Builds: `tasks/<id>.md` created with each task, title sync when the editor closes, `tk edit` with the running-task default, the `tk add` form
- [ ] Verify, live: drive the form in tmux with `send-keys`. Typing name, Enter, Enter, description, Ctrl+S creates the task with its file. Ctrl+S on the first field with a name saves at once. Changing the heading in the editor renames the task.

### 7. Board and directory links

- [ ] Depends on 6
- [x] Prototype first: round 2 mockups in `prototypes/board-v2/`. Picked B (tree) and D (agenda).
- [ ] Files: `cmd/tk/board.go`, `internal/theme/`, `internal/store/config.go`
- [ ] Builds: both board layouts, `tk tree`, `tk agenda`, the `[ui]` config keys, `-A` and `-d`, `tk link` and `tk unlink`, link defaults for `tk add`
- [ ] Verify, live: in a linked folder, `tk` shows that project in full and the others as one line each. `tk add x` lands in the linked project. `tk -A` shows all.
- [ ] Review gate: you review the board look

### 8. Notes

- [ ] Depends on 7
- [ ] Files: `internal/store/notes.go`, `cmd/tk/notes.go`
- [ ] Builds: `tk note`, `tk notes`, deleting untouched notes, notes that mention `^id` linked to that task, the `≡` mark
- [ ] Verify, live: `tk note` then quit nvim without writing leaves no file and no row. A note mentioning `^b003` shows up in that task's details.

### 9. Reports and filters

- [ ] Depends on 8
- [ ] Files: `internal/store/report.go`, `cmd/tk/report.go`
- [ ] Builds: every report in the Commands list, the filters, and urgency
- [ ] Verify, unit: urgency order on a fixed set of tasks. `tk blocked` names the task holding up each red group and project. `tk time` totals match the sessions to the minute.

### 10. `tk ui`

- [ ] Depends on 9
- [ ] Prototype first: 2 or 3 static mockups of the panel in your terminal. You pick one.
- [ ] Files: `internal/tui/`
- [ ] Builds: the layout, keymap, startup state and preview above
- [ ] Verify, live: drive the panel in tmux with `send-keys` and capture the pane. `j j x` completes the third task. `e` opens nvim and returns to the same cursor. `\` swaps panes. At 80 columns the preview gives way.
- [ ] Verify, perf: launch to first frame. Fail above 50 ms.
- [ ] Review gate: you use it for a day

### 11. `tk serve`

- [ ] Depends on 5. Built together with phase 12.
- [ ] Builds: a localhost server inside WSL that owns the database and exposes the store operations and a change stream

### 12. Windows app

- [ ] Depends on 11
- [ ] Design: replicates Sunsama's client layout, navigation, task cards, planning flow, and focus mode closely, with tk's own name, icons, palette, and wording. Spec in `docs/windows-app/DESIGN.md`.
- [ ] Builds: a Wails app talking to `tk serve`. It has a project tree with full editing, a day plan with drag onto a day to set the planned date, the timer, a gantt chart of sessions, time per project, and a notes view that edits markdown as plain text.
- [ ] Review gate: you review the look

### 13. Azure Boards

- [ ] Depends on 12
- [ ] Brief: `docs/BRIEF-phase13-azure.md`
- [ ] Builds: `tk az ls`, `new`, `link`, `unlink`, `status`, `sync`, `open`; the `az_links` table; the card chip and open-in-browser in the board, `tk ui` (`gx`), `tk serve` and the Windows app
- [ ] Verify: against a fake Azure DevOps REST server and a fake `az` on PATH. A live run against the real org is the user's to do.

## Azure Boards

Linked tasks are ordinary tasks plus a link row and a card chip.

- **Sign-in:** the `az` CLI only. `tk` runs `az account get-access-token --resource 499b84ac-1321-427f-aa17-267ca6975798` and calls the Azure DevOps REST API (7.1) with that token. No PAT, no `azure-devops` extension needed at runtime.
- **Org and project:** the `az devops configure` defaults, read from `$AZURE_CONFIG_DIR/azuredevops/config` (default `~/.azure/azuredevops/config`), `[defaults] organization` and `project`.
- **My cards:** work items with Assigned To = @Me in the default project whose state category is not Completed or Removed.
- **States:** discovered per work item type from Azure, mapped by state category. Never started maps to the first Proposed state. Started or running maps to the first In Progress state that is not the blocked state. Blocked maps to the state named `Blocked`. Done maps to the first Completed state. Cancelled maps to the first Removed state. `[az] blocked_state` and `[az.states."<type>"]` override the names.
- **Creating:** `tk az new <card#>...` asks for the tk project, defaulting to the linked folder's project; `-p` overrides. The card's description, converted to markdown, becomes the task file's body.
- **Linking:** `tk az link <card#> <task>` links an existing task. `tk az unlink <task>`. One card links to at most one task. A new link's title base is the task's title, so the first sync takes the card's title, and it has no text base (see Base).
- **Fields:** title, state and description sync both ways. The description is the task file's body, everything below the first `# ` heading: pushed as `System.Description` with markdown converted to HTML (goldmark), pulled with HTML converted to markdown (html-to-markdown), keeping the heading line. Logged time is never written to Azure.
- **Base:** each link stores the card's revision, state and title, a hash of the card's description HTML (`base_desc`) and a hash of the file's body (`base_body`), as of the last sync. Both texts are normalized before hashing: CRLF as LF, runs of blank lines collapsed, ends trimmed. An empty text hashes to "", so a link with no text base counts both sides as having started empty. After a push the base takes the hash of the HTML Azure returns, and after a pull the hash of the body as written, so a lossy conversion never shows as a change.
- **Direction:** each field is compared to its base on its own. Only tk changed: push. Only Azure changed: pull. Both changed to the same value: only the base moves. Both changed to different values: a conflict for that field, which is not written while the card's other fields sync.
- **State, push:** done, blocked, started, reopened and cancelled set the card's state, as mapped above. A block reason is posted as a comment.
- **State, pull:** Proposed and In Progress unblock or reopen the task. The blocked state blocks it with the reason `blocked in Azure`. Resolved and Completed mark the task done with a done event, without cascading; open subtasks are reported. Removed cancels it with a cancelled event. A card deleted or reassigned in Azure is shown, and the tk task is left alone. New cards assigned to you show as untracked.
- **Conflicts:** `tk az sync --ours` or `--theirs` settles every conflicting field; `--ours=<field>` and `--theirs=<field>` (title, state, desc) settle one. Writes use a `test /rev` op so a concurrent Azure edit is caught.
- **Display:** a dim Azure icon plus `#1234` on linked tasks in the board, `tk ui`, and the Windows app. Card numbers are shown; tk ids still never are. `gx` in `tk ui`, `tk az open [task]`, and clicking the chip in the Windows app open the card in the browser.

## Open questions

1. Recurring tasks. Left out until a month of use shows you miss them.
2. Whether gantt rows group under their project. Phase 12 review decides.

## Unproven

- Write latency with the `tk.jsonl` rewrite at 2,000 tasks. Phase 5 measures it.
- How `tk serve` handles a Windows app that is open while WSL restarts. Phase 11 settles it.
