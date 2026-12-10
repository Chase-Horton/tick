# Brief: build the tk Windows app

Goal: build phase 12 of /root/code/todo-manager/PLAN.md. It is a Windows desktop app for `tk` that replicates Sunsama's client layout, flows, task cards and focus mode, with a rich, Apple-like visual design. It talks to `tk serve` and never opens the database itself.

## Read first

- `docs/windows-app/DESIGN.md`, in full. This is the spec: screens, wireframes, the fidelity table, keyboard, visual direction and the `tk serve` API table.
- `docs/windows-app/research/NOTES.md`, and the screenshots in `docs/windows-app/research/img/`. Open them with your image reader. They are the visual reference for layout and behaviour.
- `PLAN.md`, the sections "Display rules", "Blocked and waiting", "Data shape" and phase 12.
- The poteto-mode playbooks `prototype.md` and `feature.md`, and the principle skills **experience-first** and **exhaust-the-design-space** (under `../principle-*/SKILL.md` from the poteto-mode skill folder).

## Visual direction: rich and Apple-like

The user asked for a rich design in the style of Apple's apps. Concretely:
- **Surfaces:** a Windows 11 Mica or acrylic backdrop for the sidebar (Wails `windows.Options` backdrop with a transparent webview), with layered translucent surfaces.
- **Shape and spacing:** soft multi-layer shadows, hairline separators, 10 to 14 px corner radii, and an 8 pt spacing grid with generous whitespace.
- **Type:** bundle Inter (OFL) for titles and body, and a mono for numbers. The look is SF-like but fully licensed.
- **Motion:** spring-based transitions for drag, sheet open and view switch. Honour `prefers-reduced-motion`.
- **Colour:** the vivid per-project hues from the terminal board's rich palette (`prototypes/board-v2/main.go`, the rich theme), used the way Apple uses tint colours. The accent is reserved for the running task, and red is for blocked and overdue.
- **Icons:** a clean line icon set with an open licence, such as Phosphor or Lucide. In the GUI they read more Apple-like than Nerd Font glyphs.
- **Themes:** light and dark, following the Windows setting.
- **Identity:** keep tk's own name, logo and wording. Do not use Sunsama's logo, brand colours, illustrations or marketing text.

Before building the screens, follow the Prototype playbook. Make 2 or 3 static HTML visual directions of the Today screen in `desktop/prototypes/`. Screenshot each with Playwright, pick one with your reasoning, and go on. Keep the screenshots for the user.

## Stack and layout

- Wails v2 with Svelte and TypeScript (the PLAN.md decision), in `desktop/` as its own Go module with its own `go.mod`. Do not import `tk/internal/...`. The only link to tk is the HTTP API.
- Install the CLI with `go install github.com/wailsapp/wails/v2/cmd/wails@latest`.
- Cross-compile with `wails build -platform windows/amd64`. If cross-compiling fails, report exactly why and what a Windows-side build needs.
- One typed API client module, `desktop/frontend/src/lib/api.ts`, built from the DESIGN.md API table. All screens go through it.
- `tk serve` is being built right now by another agent (phase 11), from the same DESIGN.md API table. Until it lands, develop against a fake server, `desktop/devserver/`: a small Go program, in-memory, with seeded sample data and the same endpoints, auth and SSE stream. The real server will replace it without app changes. If you find the API table ambiguous, decide, record the decision in a "Decisions" list at the end of DESIGN.md, and tell me in the report.
- Where DESIGN.md leaves an open question, use its recommended answer. Question 1 (estimates) is decided as yes: `tasks.estimate` exists, in minutes.

## Build order

Build in this order. Each step must work against the fake server before the next.
1. Window shell, sidebar, Today view and task cards.
2. Day columns, with drag to set `planned`.
3. Task detail sheet with the markdown editor.
4. Project tree with editing.
5. Focus mode and timer, with the tray icon and global hotkey.
6. Time view: totals, daily chart, per-project table and gantt.
7. Notes.
8. Daily planning and shutdown rituals.

## Verification to run and report

1. `npm run check` (svelte-check plus tsc) passes. Vitest unit tests for the API client and the stores.
2. Playwright drives the frontend against the dev server (`wails dev` browser mode or the Vite dev server). It takes screenshots of every screen at 1440x900 in light and dark, saved to `desktop/screenshots/`.
3. Behaviour checks in Playwright against the fake server, asserting on the requests it records:
   - dragging a card to tomorrow sends the `planned` update
   - completing a task
   - starting and stopping the timer
   - blocking with a reason
   - editing the markdown and saving, including the conflict banner when the file changed
   - the keyboard shortcuts from the DESIGN.md table
4. No task id appears in any screenshot or the DOM text. Check this with a script.
5. `wails build -platform windows/amd64` produces `tk.exe`. Report its size. It can't be run on Windows from here, so list what the user should test there.

Do not commit. Touch nothing outside `desktop/` and `docs/windows-app/`. Another agent is editing `cmd/`, `internal/` and `scripts/`.

Report:
- the visual direction you picked, with the prototype screenshots' paths
- every screen's screenshot path
- each verification with its real output
- every deviation from DESIGN.md, with the reason
- what is left open
