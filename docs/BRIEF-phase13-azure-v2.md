# Brief: phase 13 revision, Azure Boards sync rules

Goal: change `tk az` sync so that title, state and description all sync in both directions, and logged time is never written to Azure. This revises the phase 13 build, which is uncommitted in the working tree. Read `docs/BRIEF-phase13-azure.md`, the original brief, and the "Azure Boards" section of `PLAN.md`. Then read the current code in `internal/az/`, `internal/store/az.go`, `cmd/tk/az.go`, `scripts/az-smoke.sh` and `scripts/fakeaz/`. Do not commit or push.

## The user's new rules

1. Never update the card with time. Remove the Completed Work push entirely: the change kind, `Hours`, the fields-API call made only for it, `base_pushed`, and their tests and smoke checks.
2. Sync the task file body and the card description both ways:
   - The file's body is everything below the first `# ` heading.
   - Push it as `System.Description`, converting markdown to HTML.
   - Pull the description into the file body, converting HTML to markdown and keeping the heading line.
3. Sync names both ways. A rename in tk pushes `System.Title`, and a rename in Azure renames the task through the store, as now.
4. Sync status both ways. A state change in Azure changes the tk task:

   | Azure category or state | tk |
   | --- | --- |
   | Proposed | open (unblock or reopen as needed) |
   | In Progress | open (unblock or reopen as needed) |
   | the blocked state | blocked, with a block event whose reason is `blocked in Azure` |
   | Completed or Resolved | done, written as a done event without cascading to subtasks; report open subtasks in the output |
   | Removed | cancelled; add a store cancel operation if none exists, with an event |

   Pushing tk to Azure stays as it is now.

## Base and conflicts (decided)

- A new schema migration (the next `user_version`, do not edit v4 in place, because a v4 binary was already installed on this machine) does three things:
  - drops `base_pushed`
  - adds `base_desc` (the hash of the card's description HTML at last sync)
  - adds `base_body` (the hash of the tk file body at last sync)

  Normalise both before hashing: trim whitespace, collapse runs of blank lines. A save that changes nothing then counts as no change.
- Each field (title, state, description) is compared to the base separately. Only tk changed means push. Only Azure changed means pull. Both changed, to different values, means a conflict for that field. Both changed to the same value means only the base moves.
- `--ours` and `--theirs` settle every conflicting field. Add `--ours=<field>` and `--theirs=<field>` for title, state and desc, so a single field can be settled.
- A field in conflict is not written. The card's other fields still sync. This replaces the old "a conflicted card gets no writes at all" rule, now that fields are independent.
- After pushing a description, store the hash of the HTML Azure returns, not the HTML you sent. After pulling, store the hash of the body as written to the file. Without this, a lossy conversion shows up as a change on the next status. A test must show that `status` right after `sync` reports nothing for every field.
- Writes keep the `test /rev` guard.

## Conversion

Use maintained libraries:
- `github.com/yuin/goldmark` for markdown to HTML
- `github.com/JohannesKaufmann/html-to-markdown/v2` for HTML to markdown

Replace the current `Text` HTML-stripper with the second one. `tk az new` writes the converted description too.

## Status output

- Show the fields that changed per card, with arrows:
  ```
  ↑ #4301 Fix token race  title, state Active → Closed
  ↓ #4310 Login with SSO  description, title
  ! #4312 Deploy  state (tk: done · Azure: New)
  ```
- For description changes, show the number of changed lines, for example `description (+3 −1)`, so the user can tell a small edit from a rewrite.
- No tk ids anywhere, as before.
- Update `README.md`'s Azure section and `PLAN.md`'s "Azure Boards" section to the new rules.

## Verification to run and report with real output

1. `go vet ./...` and `go test -count=1 ./...` pass. `az.Plan` tests cover:
   - each field in each direction
   - same-value convergence
   - a per-field conflict while the other fields still sync
   - `--ours=title` and `--theirs=desc`
   - the "status right after sync is empty" property for every field
   - every Azure-to-tk state mapping, including Removed to cancelled and Completed with open subtasks

   Add a test proving no request to Azure ever carries `CompletedWork`.
2. `scripts/az-smoke.sh` against the fake server covers:
   - edit the task file in the editor, and sync updates the description
   - edit the description on the fake server, and sync rewrites the file body while keeping the heading
   - rename on each side
   - a state change on each side, including Blocked, Closed and Removed coming from Azure
   - a per-field conflict
   - sync twice in a row, where the second run says nothing to sync
   - the migration from the installed v4 schema, keeping existing links
3. The existing `smoke.sh`, `ui.sh`, `widths.sh` and `form.sh`, and the desktop `npm run check`, `npm test` and `npx playwright test`, all still pass. `make perf` gates pass.
4. `GOOS=windows go build ./cmd/tk` succeeds.

Report: files changed, each verification with real output, deviations with reasons, and what the user should check in the first real run.
