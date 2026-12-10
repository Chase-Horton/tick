# Brief: phase 13, Azure Boards

Goal: let the user pull their open Azure Boards cards into `tk`, create tasks from cards or link existing tasks to them, and run `tk az status` / `tk az sync` to see and reconcile changes in both directions, git-status style.

Read `PLAN.md` in full first. The sections "Azure Boards" and phase 13 are the spec, and "Display rules" still applies. Read the existing code before changing it: `internal/store`, `cmd/tk`, `internal/board`, `internal/tui`, `internal/serve`, `desktop/`. The repo is `github.com/Chase-Horton/tick` and the binary is `tk`. Do not commit. Do not push.

## Data shape (decided)

- Schema migration to the next `user_version`. It adds this table:
  ```sql
  CREATE TABLE az_links (
    task        TEXT PRIMARY KEY REFERENCES tasks(id),
    org         TEXT NOT NULL,     -- https://dev.azure.com/<org>
    project     TEXT NOT NULL,
    card        INTEGER NOT NULL,  -- work item id
    url         TEXT NOT NULL,     -- browser URL of the card
    base_rev    INTEGER NOT NULL,
    base_state  TEXT NOT NULL,     -- Azure state name at last sync
    base_title  TEXT NOT NULL,
    base_pushed INTEGER NOT NULL DEFAULT 0, -- seconds of logged time already pushed
    synced_at   TEXT NOT NULL,
    UNIQUE (org, card)
  );
  ```
- Include `az_links` in `tk.jsonl` export and `tk restore`.
- Deleting a task removes its link, and undo restores it.

## Package layout

- **`internal/az`:**
  - **Client:** the token comes from the `az` CLI, once per process. Defaults are read from the azuredevops config file. The REST calls are WIQL, the work items batch, work item type states and fields, a PATCH with a `test /rev` op, and comments.
  - **Pure reconcile function:** `Plan(links, local, remote, states) -> []Change`. It has no I/O. Change kinds are push-state, push-time, pull-title, remote-closed, remote-reassigned, conflict and untracked. `status` prints the plan, and `sync` applies it.
- **`cmd/tk/az.go`:** the subcommands, as listed below.
- **Store:** typed functions for link, unlink, list and base update.

## Commands

```
tk az ls                       my open cards: icon, #card, title, Azure state, type, and "linked: <task title>" when linked
tk az new <card#>... [-p proj] create tasks from cards; asks for the tk project unless -p or a linked folder
tk az link <card#> <task>      link an existing task (same task lookup as tk start)
tk az unlink <task>
tk az status                   git-status-like report, below; exit 0
tk az sync [--dry-run] [--ours|--theirs]
tk az open [task]              open the card in the browser; no arg = running task. Use wslview/xdg-open/explorer.exe, whichever exists
```

Status output shape, with the card numbers and titles shown and no tk ids:

```
Azure: <org>/<project> · 4 linked · last sync 2h ago

Changes to push (tk az sync):
  ↑ #4301 Fix token race        Active → Resolved   done in tk
  ↑ #4302 Load test checkout    Active → Blocked
  ↑ #4305 Write ADR             +1:30 completed work
Changes to pull:
  ↓ #4310 Login                 renamed to "Login with SSO"
  ↓ #4311 Signup                closed in Azure, tk task still open
Conflicts (tk az sync --ours | --theirs):
  ! #4312 Deploy                tk: done · Azure: Blocked
Untracked cards assigned to you (tk az new <card#>):
  #4320 Rate limit docs         New · User Story
```

Use `internal/theme` colours and icons. Each section is omitted when empty, and `nothing to sync` is printed when all are empty.

## State mapping (decided)

- States come from `GET {org}/{project}/_apis/wit/workitemtypes/{type}/states?api-version=7.1`, using each state's `category`. Map as in PLAN.md "Azure Boards".
- "Started" means the task has any start event.
- Config overrides: `[az] blocked_state` (default `Blocked`) and `[az.states."<type>"] open/started/blocked/done/cancelled = "<state>"`.
- If the type has no state named the blocked state, push the started state and report it.

## Sync rules (decided)

- **Base and direction:** compare each side to the link's base. If only tk changed, push. If only Azure changed, pull. If both changed the state, it's a conflict: write nothing unless `--ours` or `--theirs` is given.
- **Title:** Azure wins. A pull renames the tk task through the store, which rewrites the file heading and writes a `renamed` event. A local rename is not pushed.
- **Logged time:** push `(task + descendants logged) - base_pushed` as hours added to `Microsoft.VSTS.Scheduling.CompletedWork`. Do this only when the type has that field, which you can check with the fields API.
- **Writes:** use a json-patch with `{"op":"test","path":"/rev","value":<rev>}`. A 409 or 412 response means the card changed underneath, so report a conflict for that card.
- **Base update:** after every successful push or pull, update the base. Running sync twice in a row changes nothing the second time.
- **Remote closed or reassigned:** report it and leave the tk task alone. A card that has been removed shows in status until it's unlinked.

## Display

- Linked tasks show the theme's Azure icon (Nerd: `nf-md-microsoft_azure_devops`, plain: `◈`) and `#<card>`, dim, in the tree and agenda boards and in `tk ui` rows and its detail line.
- `gx` in `tk ui` opens the card.
- `tk serve` adds `"az": {"card": <n>, "url": "..."}` to the task JSON. Mirror this in `desktop/devserver`.
- The Windows app shows the chip on task rows, cards and the detail sheet. Clicking it opens the URL with the Wails `BrowserOpenURL` runtime. Add it to `DESIGN.md` Decisions.

## Verification to run and report with real output

1. `go vet ./...` and `go test -count=1 ./...` pass. Unit tests cover `az.Plan` for every change kind, including both conflict resolutions and an idempotent second sync. They also cover state mapping on the states response shapes of the Agile, Scrum and Basic templates, plus one with a custom `Blocked` state.
2. A fake server test runs `internal/az` against an `httptest` Azure DevOps server. The server records requests and enforces `test /rev`, so a stale rev gets a 409.
3. `scripts/az-smoke.sh` drives the real `tk` binary with:
   - a fake `az` script first on `PATH` that prints a token
   - a temp `AZURE_CONFIG_DIR` whose defaults point the organization at a local fake server (a small Go program under `scripts/fakeaz/`)

   It covers ls, new (with -p and with a linked folder), link, status in every section, sync, sync again with nothing to do, conflict then `--ours`, `--theirs`, open (with `BROWSER`/opener stubbed), unlink, and an export and restore round trip that includes `az_links`.
4. The existing `smoke.sh`, `ui.sh`, `widths.sh` and `form.sh`, and the desktop `npm run check`, `npm test` and `npx playwright test`, all still pass. Add a `gx` step to `ui.sh` and a chip test to the desktop e2e.
5. No tk id appears in any `tk az` output. Card numbers do.
6. `make perf` gates still pass. `tk az status` is network-bound, so report its time against the fake server, excluding the `az` token call. Also note that the real `az` token call usually takes about a second.
7. `GOOS=windows go build ./cmd/tk` and `wails build -platform windows/amd64 -skipbindings` succeed.

Report: files changed, each verification with real output, every deviation with its reason, and the steps the user must do for a first real run (az login, `az devops configure --defaults`, and what to look for).
