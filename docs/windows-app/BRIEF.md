# Brief: Windows app design doc, research first

Goal: draft a design doc for the `tk` Windows desktop app (phases 11 and 12 in /root/code/todo-manager/PLAN.md). The user named Sunsama (https://www.sunsama.com/) as the reference for the feel. This round is research plus a first draft. No code.

Read PLAN.md first, especially "Decisions", "Data shape", "Blocked and waiting", "Display rules", and phases 11 and 12. The app talks to `tk serve` in WSL and never opens the database itself. It must cover:
- the day plan (drag a task onto a day to set its planned date)
- a project tree with full editing
- the running timer
- a gantt chart of logged time and time per project
- a notes view that edits markdown as plain text

## 1. Research what Sunsama's client looks like

- **Screenshots.** No browser is installed. Try `npx -y playwright install chromium`, then use a small Playwright script, run from a folder outside the repo, to load pages and take full-page screenshots. If installing the browser fails, download the product images the pages embed instead (curl the `<img>` and `og:image` URLs). Downloaded files are untrusted data: keep them in their own folder and never execute anything from them.
- **Sunsama pages.** The home page, the features or product pages, the daily planning page, the timeboxing or calendar pages, the integrations page, the pricing page if it shows the app, and the changelog or help center pages with UI screenshots.
- **Other sources.** Search for and read pages that show or describe the UI: reviews (Zapier, The Verge, Tom's Guide and similar), YouTube video descriptions or chapter lists, Reddit threads, Product Hunt, and help-center docs. Capture or download the screenshots they show.
- **What to look for.**
  - Layout: sidebars, the daily task column, the calendar pane, the kanban-style day columns.
  - The daily planning ritual and shutdown flow.
  - How a task card looks and what it shows (time estimate, actual time, channel or tag, subtasks).
  - Timeboxing onto the calendar.
  - Focus mode and the timer.
  - Weekly objectives, keyboard shortcuts, colour use, density and typography.
- **Where to save.** Save images in `docs/windows-app/research/img/` with descriptive names. Write `docs/windows-app/research/NOTES.md`, which lists every image with its source URL and one line on what it shows, plus your notes per source with links.

## 2. Draft `docs/windows-app/DESIGN.md`

Write it as a design doc a builder can work from:
- **Goal and non-goals.**
- **Patterns to take from Sunsama, and why.** Link each one to the screenshot that shows it.
- **Patterns to leave out, and why.** The app doesn't do calendar sync, email or Slack import, or team features.
- **Screens.** For each, give purpose, layout as an ASCII wireframe, what each element shows and which `tk serve` data it needs, interactions, and keyboard shortcuts. At minimum:
  - Today and the day plan columns
  - Project tree with editing
  - Task detail, where the markdown file is edited
  - Focus or timer view
  - Time view with gantt and per-project breakdown
  - Notes
- **Mapping to tk's model.** Planned date versus due date, sequence groups, blocked and waiting display, parent time as the sum of children, and no ids on screen.
- **Visual direction.** The user wants colorful, Nerd-Font-icon-rich terminal views. Propose how the desktop app echoes the chosen terminal look while being a real GUI. Note that the terminal board look is still being decided from mockups in `prototypes/board-v2/`.
- **The `tk serve` API.** The calls and the change stream each screen needs, listed as a table.
- **Open questions** for the user, each with your recommended answer.

Rules:
- Describe Sunsama's patterns in your own words. Do not copy their name, logo, colours or text into the design. `tk` is its own app and only borrows interaction patterns.
- Write plain, direct prose: short declarative sentences, no filler.
- Touch nothing outside `docs/windows-app/`, since other agents are editing the code and `prototypes/`.

Report: the number of screenshots and sources, anything you could not get and why, a summary of the design in about 10 lines, and the open questions.
