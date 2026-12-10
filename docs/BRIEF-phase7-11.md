# Brief: tk phases 7 to 11

Goal: finish `tk` through phase 11 of /root/code/todo-manager/PLAN.md. That means the board in both layouts with theme config (rest of 7), notes (8), reports and filters (9), the `tk ui` panel (10), and `tk serve` (11). It builds on the SQLite store, task files, form and links that phases 5 and 6 delivered.

PLAN.md is the spec. Read all of it, especially "Display rules", "Board", "`tk ui`", and phases 7 to 11. Read the existing code before changing it. Do not git commit; the operator commits. Work phase by phase in order (7, 8, 9, 10, 11), and get each phase's verification green before starting the next.

## Decisions beyond PLAN.md

- **Board look.** The reference implementation is `prototypes/board-v2/main.go`: variant B (`go run . B`) is the `tree` layout and variant D (`go run . D`) is the `agenda` layout. Match their output for the same data, including icons, palette, colours per project, the relative dates and the footer. Port the palette and icon tables into one package, `internal/theme`, with the `rich` and `ansi` palettes and the `nerd` and `plain` icon sets. The board, the form and `tk ui` all take their colours and glyphs from there, so nothing else hardcodes a colour or glyph. Read `[ui] board`, `theme` and `icons` from config, defaulting to tree, rich and nerd. `NO_COLOR` or non-TTY output drops colour but keeps the layout.
- **Width.** Read the terminal width. Truncate titles with `…` so no line wraps, down to 60 columns. Prove it at 60, 80 and 120 columns in tmux.
- **Estimate (do this first in phase 7):** the `tasks.estimate` column in PLAN.md, in minutes and nullable, was added after phase 5 shipped. Add it with a schema migration keyed on `PRAGMA user_version`, include it in `tk.jsonl` and `tk restore`, and accept `est:90m`, `est:1h30`, `est:2h` in `tk add`. Add an Estimate field to the form after Due, using the same parser, and a `tk est <task> <duration>` command. Where time shows, the board and reports show `logged/estimate` (for example `0:42/2:00`) when an estimate exists. Parent estimate is the sum of its children's when the parent has none. Also add an Estimate field to `tk ui`'s `i` form.
- **No ids** in any output, anywhere. Grep your test outputs to prove it.
- **Notes (8).** Follow PLAN.md. The `≡` mark means `tasks/<id>.md` has non-blank text below its first heading.
- **Reports (9).** Each report uses the `theme` package and the same row style as the tree board. Filters are parsed once into a typed filter struct at the CLI boundary. Each report is one store query plus a render function.
- **`tk ui` (10).** Use Bubble Tea and follow PLAN.md's layout and keymap exactly. Colours and icons come from `internal/theme`, and the task tree rows look like the tree board's rows, so the panel and board feel like one app. `e` and `E` suspend the program with `tea.ExecProcess`, open the editor, and on return rerun title sync and reload. Undo keeps a stack of inverse store operations for this session. Every write goes through the same store functions the CLI uses. Reload when the db changes underneath (poll the `PRAGMA data_version` once a second) so a `tk start` from another shell shows up.
- **`tk serve` (11).** This is the API the Windows app will use. If `docs/windows-app/DESIGN.md` exists when you get here, implement the API table in it. Otherwise implement:
  - localhost-only HTTP+JSON for every store operation the CLI has
  - `GET /tasks/:id/file` and `PUT /tasks/:id/file` for the markdown file
  - `GET /events` as a Server-Sent Events change stream that fires when `data_version` changes
  - a bearer token kept in `<dir>/serve.token`, mode 0600

  Bind to 127.0.0.1 only. No Windows app work.

## Verification to run and report with real output

1. `go vet ./...` and `go test -count=1 ./...` pass. Tests assert observable output and store state.
2. `scripts/smoke.sh` still passes. Extend it with `tk tree`, `tk agenda`, each report with at least one filter, `tk note` (using an `EDITOR` script that writes text, and one that writes nothing, which must leave no note), and `tk notes`.
3. Board: golden output tests for tree and agenda in both themes with `plain` icons, against a fixed clock and fixed data. Also run `tk` in tmux at 60, 80 and 120 columns, check that no line wraps, and attach the captures' plain text.
4. `tk ui`: drive it in tmux with `send-keys` and capture the pane after each step. The steps are:
   - j/k moves
   - `x` completes a task, and the db shows it
   - `o` adds a task inline
   - `dd` then `u` restores it
   - `\` swaps the panes
   - `p` toggles the preview
   - `e` opens the editor script and returns to the same cursor
   - `b` blocks with a reason
   - `=` toggles sequence
   - `tk start` from another shell appears within 2 s
   - resizing to 80 columns drops the preview

   Also measure launch to first frame, with a gate of 50 ms.
5. `tk serve`: a Go test starts the server on a random port and checks four things. It creates, edits, starts and stops a task over HTTP. Rejects a missing token. Delivers an SSE event after a CLI write. Refuses non-loopback binds.
6. Perf: hyperfine `tk` (tree), `tk agenda` and `tk next` on 2,000 tasks, each under 20 ms mean. Report mean and p95, and say what dominates.
7. `GOOS=windows go build ./cmd/tk` succeeds.

Report: files changed per phase, each verification with real output, every deviation from PLAN.md or this brief with the reason, and what is left open, including anything that needs the user's review (the panel look).
