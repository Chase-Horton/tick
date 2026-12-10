# tk for Windows: design

Status: first draft, 2026-12-09. Covers phases 11 (`tk serve`) and 12 (the Windows app) in [PLAN.md](../../PLAN.md). Research and screenshots are in [research/NOTES.md](research/NOTES.md).

## Goal

Build a Windows desktop app that copies the Sunsama desktop client's layout and interactions as closely as `tk`'s data allows. You plan your day by dragging tasks onto day columns, run the timer from a card or a focus screen, edit your projects as a tree, read where your time went on a gantt chart, and edit task and note markdown as plain text.

The app talks only to `tk serve` running in WSL on `localhost`. It never opens `tk.db` or the files under `<dir>` itself.

The app keeps `tk`'s own name, icon, wording, icon set, and colour palette. It borrows Sunsama's structure and behaviour, not its brand, illustrations, or text.

## Non-goals

- Calendar sync, calendar events, meetings, or timeboxing onto a calendar.
- Importing from email, Slack, or any other tool.
- Teams, sharing, comments, highlights feeds, or publishing a daily summary.
- AI planning or summaries.
- Weekly objectives and weekly rituals.
- Recurring tasks. [PLAN.md](../../PLAN.md) leaves them out until a month of use shows a need.
- Opening the database from Windows, or working while `tk serve` is down.
- A mobile or web build.

## Window anatomy

The window has three regions, as in Sunsama ([board-calendar-light-2022.jpg](research/img/board-calendar-light-2022.jpg), [left-nav-2025.jpg](research/img/left-nav-2025.jpg)). Sizes are for a 1440 px wide window and come from the screenshots, so treat them as starting values.

```
┌──────────────┬────────────────────────────────────────────┬──────────────────┬────┐
│ left nav     │ main view                                  │ right panel      │rail│
│ 240 px       │ fills the rest                             │ 300 px           │48px│
│              │                                            │                  │    │
│ tk ▾         │ ‹ Today ›  Tue Dec 9          [Filter] [⊞] │ Timeline         │ 󰥔  │
│ 󰋜 Today   T  │                                            │  9 ─             │ 󰄱  │
│ 󰕰 Board   H  │                                            │ 10 ─ ▇▇ Auth     │ 󰠮  │
│ 󰙅 Projects L │                                            │ 11 ─ ▇▇▇▇        │ 󰍉  │
│ 󰔛 Time    R  │                                            │ 12 ─────── now   │    │
│ 󰠮 Notes   N  │                                            │                  │    │
│ 󰈈 Focus   F  │                                            │                  │    │
│              │                                            │                  │    │
│ DAILY        │                                            │                  │    │
│ 󰖨 Plan  START│                                            │                  │    │
│ 󰖔 Shutdown   │                                            │                  │    │
│              │                                            │                  │    │
│ 󰄱 Backlog B  │                                            │                  │    │
│              │                                            │                  │    │
│ PROJECTS     │                                            │                  │    │
│ ● website  7 │                                            │                  │    │
│ ● acme-api 3 │                                            │                  │    │
│ ● inbox    2 │                                            │                  │    │
│              │                                            │                  │    │
│ ▶ Wireframes │                                            │                  │    │
│   0:42  ⏸ ✓  │                                            │                  │    │
└──────────────┴────────────────────────────────────────────┴──────────────────┴────┘
```

- **Left nav, 240 px.** It holds the app menu, the views with their shortcut letters, the daily rituals with a due badge, the backlog, and the project list. The project list takes the place of Sunsama's channel list. Each row has a coloured dot in the project's hue, the name, and the open count. A red project shows its dot and count in red. The running timer sits at the bottom in a compact strip with pause and complete buttons. `<` hides the nav. While it is hidden, moving the pointer to the left edge slides it back over the main view. Below 1100 px the nav drops to 56 px with icons only.
- **Main view.** It shows the current view. The toolbar is 48 px tall. It has the date with `‹` and `›` arrows and the date picker on the left, and **Filter** plus the view switch on the right, as in [board-toolbar-2024.jpg](research/img/board-toolbar-2024.jpg).
- **Right panel, 300 px, plus a 48 px icon rail.** The rail opens one panel at a time: Timeline (Shift+C), Backlog (Shift+B), Projects (Shift+P), and Search (Ctrl+F). `>` hides the panel and the rail stays. Below 1280 px the panel closes by default and opens over the main view.

## Screens

Every list and card below reads its rows from `tk serve`. The API section names each call. Nothing on any screen shows a task, note, or project id.

### Today

Purpose: one day's list in order, with the time you logged today beside it. This view is the default on launch, as in Sunsama.

Reference: [today-list-and-calendar-2025.jpg](research/img/today-list-and-calendar-2025.jpg) for rows, [planning-add-tasks-step.jpg](research/img/planning-add-tasks-step.jpg) for the header.

```
 ‹ Today ›                                                        [ Filter] [List|Board]
   Tuesday
   December 9
   ████████████░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░  (3 of 8 done)
  ┌──────────────────────────────────────────────────────────────────────────────┐
  │ +  Add task                                                   ⇅   2:15 / 5:30│
  └──────────────────────────────────────────────────────────────────────────────┘
  10:05 ┃ ○ Wireframes                       1. of 2  #website   ▶ 0:42 / 1:00  │ running
        ┃    └ Frontend                                                          │
   ~11:05 ○ Fix token refresh race    !h 󰃭 tomorrow  #acme-api  #backend   ≡ 0:45 │
   ~11:50 ○ Review analytics plan       󰃭 today      #website   #data        0:30 │
          󰀦 API endpoints  blocked 3d  waiting on business sign-off  #website     │ red
          ⧗ Build pages                 2. of 2      #website                    │ dim
  ── Done ──────────────────────────────────────────────────────────────────────
   9:12  ● Rate limiter                              #website          1:05 / 1:00│
```

Elements, in order:

1. **Day header.** Day name at 26 px bold, date at 14 px dim, then a 4 px progress bar. The bar fills with the share of today's tasks that are done. It uses the done green.
2. **Add row.** A full-width card with `+ Add task`, a sort button (`⇅`), and the workload pill. The pill shows `logged / estimated` for the day, as in [workload-counter-actual-vs-planned.jpg](research/img/workload-counter-actual-vs-planned.jpg). Clicking it cycles to `estimate remaining`. The pill turns yellow at 90% of the workload threshold and red above it. Without estimates it shows only the logged time.
3. **Time gutter, 64 px.** A done task shows the clock time of its first session today. An open task shows a projected start in dim text with a `~`. The projection starts at now, or at the end of the running session, and adds each task's remaining estimate down the list. The running task shows its session start in the accent colour, with a vertical accent bar.
4. **Task rows.** One row per task, 52 px tall, with a 1 px divider. From left to right, a row shows the status icon, the title, the step label for sequence children (`1. of 2`), the priority chip, the due chip, the project chip, tag chips, `≡` when the file has text, and the time pill. Chips sit right-aligned in a fixed order so they line up down the list. Under 900 px of main width a row wraps to two lines, and under 600 px it becomes a card as on the Board.
5. **Parent context.** A child task shows its parent's title on a second, dim line with `└`. The parent itself is not a row unless it was planned for today.
6. **Done section.** Tasks finished today sink below a `Done` divider, dimmed, with a filled green check. Sunsama keeps them in place. tk sinks them, because the list otherwise loses its order after a few completions.

Data:

- `GET /days/{date}` returns the day's tasks in day order, each with state, time today, total time, estimate, parent title, and step label.
- `GET /timer` returns the running task and its session start.
- The stream updates rows, the pill, and the gutter.

Interactions:

- Hover a row to show three round buttons on the right: complete, start, and open. [board-projected-and-repeat.jpg](research/img/board-projected-and-repeat.jpg) shows Sunsama's version.
- Click a row to select it. Double-click or Enter opens Task detail.
- Drag a row to reorder the day. Drag it onto a day in the mini date picker, a Board column, or the Backlog item in the nav to change its planned date. The drag shows the row as a lifted card with a 4 px shadow. A blue 2 px insertion line marks the drop point.
- Click the status circle to complete. The circle fills green, the row fades for 300 ms, and then it moves to the Done section.
- Type in the add row and press Enter to create a task planned for this day. The title accepts tk's directives: `!h`, `due:fri`, `#tag`, and `-p project` from `tk add`, plus `~45m` for an estimate.

### Board

Purpose: plan several days at once by dragging tasks between day columns. Reference: [board-calendar-light-2022.jpg](research/img/board-calendar-light-2022.jpg), [board-annotated-regions.jpg](research/img/board-annotated-regions.jpg), [board-dark-mode.jpg](research/img/board-dark-mode.jpg).

```
 ‹ ›  Dec 8 to 13                                                     [ Filter] [List|Board]
 ┌───────────────────────┐┌───────────────────────┐┌───────────────────────┐┌──────────
 │ Monday        Review  ││ Tuesday   Shutdown    ││ Wednesday     Plan    ││ Thursday
 │ December 8            ││ December 9            ││ December 10           ││ December
 │ ░░░░░░░░░░░░░░░░░░░░  ││ ████████░░░░░░░░░░░░  ││                       ││
 │ ┌───────────────────┐ ││ ┌───────────────────┐ ││ ┌───────────────────┐ ││ ┌────────
 │ │ +            3:10 │ ││ │ + Add task  2:15/5│ ││ │ +            1:30 │ ││ │ +
 │ └───────────────────┘ ││ └───────────────────┘ ││ └───────────────────┘ ││ └────────
 │ ┌───────────────────┐ ││ ┌───────────────────┐ ││ ┌───────────────────┐ ││
 │ │ Rate limiter 1:05 │ ││ │▌Wireframes  ▶0:42 │ ││ │ Fix token    0:45 │ ││
 │ │ ●         #website│ ││ │ ○ Login           │ ││ │ ○  !h  #acme-api  │ ││
 │ └───────────────────┘ ││ │ ○ Token refresh   │ ││ └───────────────────┘ ││
 │  Auth (worked on)    ││ │ ○      #website   │ ││                       ││
 │                       ││ └───────────────────┘ ││                       ││
```

Columns:

- Each column is 272 px wide with a 12 px gutter. The board scrolls sideways. On open it puts yesterday at the left edge and today second, as Sunsama does.
- The header holds the day name (22 px bold), the date (13 px dim), a link on the right, and the progress bar. The link reads `Plan` on today and future days before you plan them. It reads `Shutdown` on today after you plan. It reads `Review` on past days.
- Clicking a header makes that day the focused day. The Timeline panel then shows that day.
- The add card at the top holds `+`, the title field when active, and the workload pill.

Card anatomy, top to bottom. Reference: [board-timeboxed-cards.jpg](research/img/board-timeboxed-cards.jpg), [working-session-popout.jpg](research/img/working-session-popout.jpg).

```
┌─────────────────────────────────────┐
│ 󰃭 fri   !h               0:20 / 1:00│  row 1: due chip, priority chip, time pill
│ Fix token refresh race              │  row 2: title, 15 px, wraps to 3 lines
│  ○ Reproduce in test                │  row 3: open children, up to 5, then "+2 more"
│  ● Patch refresh lock               │
│ ○  ≡  ⧗                  #acme-api  │  row 4: status circle, marks, project chip
└─────────────────────────────────────┘
```

- Row 1 appears only when the task has a due date, a priority, or time. Sunsama puts the timebox start badge in that slot. tk puts the due chip there.
- The time pill shows `logged today / estimate`. It shows only the logged time when the task has no estimate, and it is hidden when both are zero. A running card turns the pill into the accent colour with a pause glyph and a live seconds tick, as in [task-detail-modal-running-card.jpg](research/img/task-detail-modal-running-card.jpg).
- Children show as a checklist, which is how Sunsama shows subtasks. A sequence group numbers them `1.` `2.` `3.`. Waiting steps are dim with `⧗`. Each child has its own hover start button.
- Row 4 holds the completion circle at the left, then `≡` when the file has text, then the tag chips, and the project chip at the right.
- The card has 12 px padding, a 6 px radius, and a 1 px border in the surface-2 colour. It has no shadow until hover. Cards stack with an 8 px gap.
- A blocked or red card gets a 3 px red left edge, a red `󰀦 blocked 3d` line under the title, and the reason in dim text.
- A running card gets a 3 px accent left edge and a faint accent tint.
- A done card drops to 55% opacity with a filled green circle.
- A breadcrumb card appears on a past day for a task you logged time on that day but did not finish. It is faded, has no circle, and shows `worked on` with the time logged. This copies Sunsama's completion credit.

Interactions:

- Hover a card to raise it 1 px and show the action row: complete, start, and open, as round 24 px buttons.
- Drag a card between columns to set `planned` to that column's date. Drag within a column to reorder. Drag onto the Backlog nav item or the Backlog panel to clear `planned`.
- Hold Alt and drag a card onto another card to make it a child of that card, as Sunsama's merge gesture does. The target card gets an accent outline. Without Alt, a drop only reorders.
- Click a child in the checklist to toggle it done. Click its title to open its detail.
- Scroll the board with the mouse wheel and Shift, or drag on empty column space.

### Daily planning

Purpose: the morning ritual from Sunsama's legacy flow, using tk data. Reference: [planning-add-tasks-step.jpg](research/img/planning-add-tasks-step.jpg).

The flow takes the whole window. The left pane is 400 px wide and holds the step title, one sentence, and **Back** and **Next**. The rest of the window shows the day being planned and a source panel.

```
┌────────────────────────┬──────────────────────────────┬─────────────────────────┐
│ Step 2 of 4            │ Today                        │ Backlog  Projects       │
│                        │ Tuesday, December 9          │ ┌─────────────────────┐ │
│ What do you want to    │ ┌──────────────────────────┐ │ │ 󰄱 Upgrade Go 1.25   │ │
│ get done today?        │ │ + Add task      0:00/5:30│ │ │ 󰄱 Load test checkout│ │
│                        │ └──────────────────────────┘ │ │   blocked 6d        │ │
│ Drag from your backlog │ ┌──────────────────────────┐ │ │ 󰄱 Book dentist      │ │
│ or projects, or type   │ │ Wireframes        1:00   │ │ └─────────────────────┘ │
│ a new task.            │ └──────────────────────────┘ │                         │
│                        │                              │                         │
│  [←]  [ Next        ]  │                              │                         │
└────────────────────────┴──────────────────────────────┴─────────────────────────┘
```

Steps:

1. **Yesterday.** This step shows only if you skipped yesterday's shutdown. It lists yesterday's open tasks. For each one you choose **Today**, **Later** (a day picker), or **Backlog**. Shortcuts: `S`, `D`, and `Z`.
2. **Add.** The source panel has two tabs. **Backlog** lists open tasks with no planned date, ranked by `tk next` urgency, without red and waiting tasks. **Projects** shows the tree. Drag rows into the day, or type in the add row.
3. **Fit.** This step shows the workload bar against the threshold and a projected finish time against your shutdown time. Tasks past the threshold get a yellow edge. `D` sends the selected task to the next workday and `Z` sends it to the backlog.
4. **Order.** Drag to set the order. **Start day** closes the flow, writes the day order, marks the day planned, and opens Today.

The nav item shows a `START` badge in the accent colour from the configured planning time until you finish the flow. It shows a check afterwards. You can run the flow again with `P` at any time.

### Shutdown

Purpose: end the day by looking at where time went and deciding where unfinished tasks go. Reference: [shutdown-today-in-review.jpg](research/img/shutdown-today-in-review.jpg).

```
┌────────────────────────┬────────────────────────────┬────────────────────────────┐
│ Today in review        │ Worked on                  │ Didn't get to              │
│                        │ ┌────────────────────────┐ │ ┌────────────────────────┐ │
│ 6h 10m logged          │ │ Wireframes   2:05/1:00 │ │ │ Review analytics  0:30 │ │
│ ████████████░░ 5h plan │ │ ● #website             │ │ │ ○ #website             │ │
│                        │ └────────────────────────┘ │ │ [Tomorrow][Later][Back]│ │
│ By project             │ ┌────────────────────────┐ │ └────────────────────────┘ │
│   ◔  website  3:40     │ │ Rate limiter 1:05/1:00 │ │                            │
│      acme-api 2:30     │ │ ● #website             │ │                            │
│                        │ └────────────────────────┘ │                            │
│ [←]  [ Done for today ]│                            │                            │
└────────────────────────┴────────────────────────────┴────────────────────────────┘
```

- **Left pane.** Total logged time with a bar against the day's estimate. Below it, a donut of time by project in project hues with a legend.
- **Worked on.** Every task with a session today, done or not, with `logged / estimate`.
- **Didn't get to.** Open tasks planned for today with no session. Each card has **Tomorrow**, **Later**, and **Backlog** buttons. Tasks you leave alone stay on today and show up in tomorrow's step 1.
- **Done for today** stops a running timer, marks the day shut down, and shows a full-window closing screen with the day's total. Any key dismisses it.

Sunsama's second step, highlights and sharing ([shutdown-highlights.jpg](research/img/shutdown-highlights.jpg)), is left out.

### Projects

Purpose: edit the whole project tree with the mouse or the keyboard. This screen has no Sunsama counterpart. It borrows the row style of Sunsama's backlog list ([backlog-time-buckets.jpg](research/img/backlog-time-buckets.jpg)) and the keys of `tk ui`.

```
 Projects                                       [ Filter]  [Show done]  [+ Project]
 ▾ ● website-launch                         4/9   󰔛 6:20         ← tinted header row
     ▾ 󰉋 Backend                            1/3   󰔛 3:15
         ● Rate limiter                            1:05   done today
         󰀦 API endpoints     !h  ≡       blocked 3d  waiting on business sign-off
         ▸ 󰉋 Auth                           0/2
     ▾ 󰉋 Frontend   ⇢ sequence              0/2   󰔛 0:42
         1. ▶ Wireframes    !m                    0:42
         2. ⧗ Build pages
       ○ Write launch email  !l  #comms     󰃭 1d late
       ○ Review analytics plan  #data       󰃭 today   󰃭 Tue
 ▸ ● acme-api                                1/4   󰔛 2:30
 ▸ ● inbox                                   0/2
```

- One section per project. Its header row has the hue tint at 12% opacity, a fold arrow, the dot, the name, `done/total`, and the project's total time. A red project shows `blocked` in red on its header.
- Rows are 36 px tall. Children indent 24 px with a faint guide line in the project hue.
- A row shows the status icon, the title, a step number in a sequence, the priority chip, tag chips, `≡`, a due chip, a planned-day chip (`Tue`), and the total time. Parent time is the sum of its own sessions and its descendants' sessions, as the store computes it.
- Inline editing follows `tk ui`. `o` adds a sibling below, `a` adds a child, `c` renames in place, and `i` opens the field form.
- Drag a row to reorder. Drag it right or left past 24 px to indent or outdent. Drag it onto a project header to move it there. Drag it onto a Board column or a day in the date picker to plan it.
- Right-click opens a menu with every action and its key.
- With a project header selected, `o` adds a project, `c` renames it, `dd` deletes it after confirmation if it has open tasks, and `J` and `K` reorder.

Data: `GET /projects`, `GET /projects/{id}/tree`, plus the write calls in the API table.

### Task detail

Purpose: see and edit one task, including its markdown file as plain text. Reference: [task-detail-timer-panel.jpg](research/img/task-detail-timer-panel.jpg), [actual-time-history-popover.jpg](research/img/actual-time-history-popover.jpg), [task-detail-modal-running-card.jpg](research/img/task-detail-modal-running-card.jpg).

It opens as a sheet from the right edge, 640 px wide, over a dimmed main view. Ctrl+Shift+Enter or the expand button makes it fill the main view.

```
┌──────────────────────────────────────────────────────────────────────────┐
│ ● website-launch ▾   󰃭 Planned Tue ▾   󰃭 Due fri ▾   !h ▾   #tags   ⋯ ⤢ ✕│
│                                                                          │
│ ○  API endpoints                               [▶ Start]   LOGGED  EST   │
│    Backend ›                                                1:20   2:00  │
│    󰀦 blocked 3d · waiting on business sign-off   [Unblock]              │
│                                                                          │
│    Subtasks   ⇢ in order                                                  │
│    ○ Draft schema                                0:20                    │
│    ○ Write handlers                              1:00                    │
│    + Add subtask                                                         │
│ ──────────────────────────────────────────────────────────────────────── │
│  1 │ # API endpoints                                                     │
│  2 │                                                                     │
│  3 │ Endpoints for the launch. Waiting on the pricing call.              │
│  4 │ - [ ] /v1/plans                                                     │
│    │                                                         saved 10:42 │
│ ──────────────────────────────────────────────────────────────────────── │
│  Activity                                                                │
│  • created Dec 2 · moved from inbox Dec 3 · blocked Dec 6                │
│  • 0:45 on Dec 8 · 0:35 on Dec 9                                         │
└──────────────────────────────────────────────────────────────────────────┘
```

- **Header row.** Each field is a button that opens a picker: project, planned date, due date, priority, tags, and the sequence toggle (`⇢ in order`) for tasks with children. `⋯` opens move, block, delete, and **Open in nvim**.
- **Title line.** The status circle, the title at 26 px, the start or stop button, and LOGGED and EST in caps labels with large numbers. Clicking LOGGED opens the per-day history popover. tk has no manual time entry, so the popover has no **Edit entries** link.
- **Breadcrumb.** The parent chain in dim text, each part clickable.
- **Block line.** Shows only when the task is red, with the reason and **Unblock**.
- **Subtasks.** The children with their own circles, start buttons, and times.
- **Markdown editor.** It is plain text in the monospace font with line numbers and soft wrap. The only styling is dim `#` and list markers, as in the `tk ui` preview. Saves happen 800 ms after the last keystroke, and on blur and Ctrl+S. Changing the `# ` line renames the task on save, which is the same rule as closing nvim.
- **Activity.** The task's events, grouped by day, with logged time per day.

Conflict rule: the app sends the file's version with each save. If the file changed on disk since the app read it, for example in nvim, the server refuses the save. The editor then shows a bar with **Reload** and **Overwrite**.

### Focus

Purpose: one task on screen with its timer, children, and notes. Reference: [focus-mode-tablet.jpg](research/img/focus-mode-tablet.jpg), [focus-mode-subtasks.jpg](research/img/focus-mode-subtasks.jpg).

```
 «  [󰔛 Focus]                                          up next: Fix token refresh race
                                                       
        ○  Wireframes                           LOGGED     EST
           website-launch › Frontend · step 1 of 2     0:42:17   1:00    [⏸ Pause]
                                                       
           ○ Low-fi sketches                   0:30     
           ○ Review with design                 --:--   
           + Add subtask                                 
                                                       
           │ # Wireframes                                  
           │ Sketch the three launch pages first.          
```

- The left nav and right panel hide. The content column is 760 px wide and centred.
- The title is 30 px. LOGGED counts seconds in the accent colour while the timer runs. EST is static.
- Children list as in Task detail. Below them sits the same plain-text editor.
- The top-right corner shows the next task in today's list, dim.
- Moving the pointer to the right edge slides in the Timeline panel.
- Up and Down move focus to the previous or next task in today's order. Completing the task moves focus to the next open one. Esc returns to the view you came from.
- `F` on any selected task opens Focus on it. Starting the timer opens Focus too, and a setting turns that off.

The focus bar, Sunsama's small always-on-top window, becomes a tray icon in tk. The tray tooltip shows the running task and time. Its menu has pause, complete, and open. Ctrl+Shift+Space starts or stops the timer from any app. See the open questions about a floating window.

### Timeline panel

Purpose: the right panel that replaces Sunsama's calendar. It shows the focused day's sessions on a vertical time axis. Reference for layout only: [board-calendar-light-2022.jpg](research/img/board-calendar-light-2022.jpg).

- The hour grid is 48 px per hour, from the earliest session or 8:00, whichever comes first, to the current time plus two hours.
- Each session is a block in its project hue with the task title and `10:05 to 10:47`. The running session grows live and has an accent border.
- A red line marks the current time.
- Clicking a block selects its task. Sessions are read-only, because the store derives them from `start` and `stop` events.
- Tasks cannot be dropped on it, because tk has no scheduled times.

### Time

Purpose: a gantt chart of logged sessions and time per project. This screen replaces Sunsama's analytics page. Reference: [weekly-daily-breakdown-chart.jpg](research/img/weekly-daily-breakdown-chart.jpg).

```
 ‹ This week ›  Dec 8 to 14     [Week|Month|Custom]   [ Filter]   [Group: project ▾]
 ┌─────────────┐┌─────────────┐┌─────────────┐┌─────────────┐
 │ 21h 40m     ││ 4h 20m      ││ 12          ││ 9h 30m      │
 │ logged      ││ daily avg   ││ done        ││ estimated   │
 └─────────────┘└─────────────┘└─────────────┘└─────────────┘
  Daily                                             By project
  6h ┤      ▆                                       ● website-launch  ████████ 11:10  52%
     │  ▅   █   ▃                                       Backend        ███     4:05
     │  █   █   █   ▂                                   Frontend       ████    6:20
     └──Mo──Tu──We──Th──Fr──Sa──Su                  ● acme-api        █████   7:30  35%
                                                    ● inbox           ██      3:00  13%
  Sessions                        Mon       Tue       Wed       Thu       Fri
  ● website-launch               ▕▔▔▔▔▔▔▔▔▕▔▔▔▔▔▔▔▔▕▔▔▔▔▔▔▔▔▕▔▔▔▔▔▔▔▔▕▔▔▔▔▔▔▔▔
      Wireframes                   ▇▇  ▇      ▇▇▇
      Rate limiter                 ▇▇▇
  ● acme-api
      Fix token refresh race                 ▇▇▇▇    ▇▇
```

- **Totals.** Four tiles: logged time, daily average over days with sessions, tasks completed, and the estimate total for tasks planned in the range.
- **Daily chart.** Stacked bars per day coloured by project, with the estimate as a dim outline behind each bar.
- **By project.** A table with a bar per project and an indented row per top-level task group. Parent rows sum their descendants. Clicking a row filters the gantt.
- **Gantt.** One row per task that has sessions in the range, grouped under its project header. The x axis is time across the range, one column per day, showing hours 6:00 to 24:00 by default. Each session is a bar in the project hue. Hovering a bar shows the task, start, end, and duration. Clicking it opens Task detail. In the month range, bars of the same task on one day merge into one block.
- Range presets: This week, Last week, This month, Last month, and Custom up to 93 days.

### Notes

Purpose: list and edit project notes as plain text.

```
 Notes                  [ website-launch ▾]  [+ Note]
 ┌──────────────────────────┬─────────────────────────────────────────────────────┐
 │ 󰠮 Launch checklist  Dec 8│  1 │ # Launch checklist                             │
 │ 󰠮 Pricing call     Dec 3 │  2 │                                                │
 │ 󰠮 Vendor list      Nov 28│  3 │ Waiting on [API endpoints] before we announce. │
 │                          │  4 │ - [ ] DNS cutover                              │
 └──────────────────────────┴─────────────────────────────────────────────────────┘
```

- The left list is 280 px wide with the title and date, newest first, for the chosen project or all projects.
- The editor is the same plain-text editor as Task detail.
- A task mention is stored in the file as `^` plus the task id. The editor never shows the id. It draws each mention as a chip with the task's title and status icon, and the chip deletes as one unit. Typing `^` opens a title search that inserts the mention.
- **+ Note** creates a note and focuses its title line. A note you leave without typing is deleted, which matches `tk note`.

### Backlog panel and view

The backlog is every open task with no planned date. The nav item opens it as a full view. Shift+B opens it as the right panel. Rows follow [backlog-time-buckets.jpg](research/img/backlog-time-buckets.jpg). Groups are **Overdue**, **Due this week**, **Due later**, and **No due date**, and rows inside each group are ranked by urgency. Drag a row onto a day to plan it.

## Mapping to tk's model

| Sunsama element | tk field or rule | Notes |
| --- | --- | --- |
| Task on a day | `tasks.planned` | Dropping a task on a day sets `planned`. Moving it to the backlog clears it. |
| Start date (`@`) | `tasks.planned` | Same field. |
| Due date | `tasks.due` | Shown as a chip, red when overdue. It never decides which column a task sits in. |
| Rollover at midnight | Display rule | Today shows open tasks with `planned` before today with a dim `from Mon` chip. tk writes nothing at midnight. A planned date only changes when you act on it. |
| Completion credit | `events` sessions | A past day shows a breadcrumb for each unfinished task with a session that day. |
| Planned time | New `estimate` field | tk has no estimate. See open question 1. |
| Actual time | Sessions from `start` and `stop` events | Read-only. tk has no manual entry. |
| Subtasks | Child tasks via `parent` | Children are full tasks. They can have their own planned dates and children. |
| Channel | Project | Each project gets a hue. The `#name` chip uses it. |
| Channel context (work, personal) | None | Left out. |
| Priority | `tasks.priority` `h` `m` `l` | Shown as `!h` chips in three colours. |
| Tags | `tasks.tags` | Shown as chips after the project chip. |
| Task notes | `tasks/<id>.md` | Plain text, not rich text. |
| Day order | New per-day order | Sunsama orders each day. tk's `position` orders siblings only. See open question 2. |
| Timer | `tk start`, `tk stop` | One timer. A parent never runs its own timer. Starting a sequence group starts its current step. Starting an unordered group asks which child. |
| Parallel timers | None | tk runs one timer at a time. |
| Workload threshold | New setting in `ui_state` | Default 6 hours. |
| Planned or shut-down flag per day | New keys in `ui_state` | `planned:<date>` and `shutdown:<date>`. |

### Where tk's model forces a difference

- **Blocked and red.** Sunsama has no blocked state. tk shows a red card edge, a red `blocked 3d` label, and the reason on every list, card, and row. A parent or project is red under the rules in [PLAN.md](../../PLAN.md). The server computes red, and the app only draws it.
- **Waiting.** Later steps of a sequence are dim with `⧗` and are never red. Planning and backlog lists leave out red and waiting tasks, as `tk next` does. Dragging a waiting task onto a day still works, and the app shows one toast warning.
- **Sequence groups.** A card's checklist numbers the steps. Only the current step has an active start button. The sequence toggle lives in Task detail and on `=` in the tree.
- **Parents.** A parent card shows its children's time summed with its own. Its start button starts the current step, or opens a child picker for an unordered group. Completing a parent with open children asks whether to complete them too, as `tk done` does.
- **No ids.** No screen, tooltip, error, or toast shows an id. Mentions render as titles. Copy-link actions copy titles.
- **No calendar.** The right panel shows logged sessions instead of events. Nothing can be scheduled at a clock time. Projected start times come from list order and estimates.
- **Single user.** The app has no avatars, owners, or comments.

## Fidelity

| Sunsama pattern | tk | How |
| --- | --- | --- |
| Three-region window: left nav, main view, right panel with icon rail | Replicated | Same proportions. |
| Left nav with views, daily rituals, and backlog | Replicated | Weekly rituals and highlights are dropped. Projects, Time, and Notes are added. |
| Channel list in the nav | Adapted | It becomes the project list with hues and counts. |
| Mini month calendar in the nav | Adapted | It moves into the date picker popover to free nav space for projects. |
| Today view as a single list with a time gutter | Replicated | The gutter shows the first session time and projected starts. |
| Kanban day columns | Replicated | Same header, add card, and progress bar. |
| Card anatomy: badge and time pill, title, subtasks, circle and channel chip | Replicated | The due chip takes the badge slot. Blocked and waiting marks are added. |
| Hover action row on cards | Replicated | |
| Drag between days to reschedule | Replicated | Writes `planned`. |
| Alt-drag onto a card to merge as a subtask | Replicated | It makes the dragged task a child. |
| Workload counter with threshold colours | Replicated | It depends on estimates. Without them it shows logged time only. |
| Rollover of unfinished tasks | Adapted | A display rule, not a write. |
| Completion credit breadcrumbs | Replicated | From sessions. |
| Guided daily planning, legacy flow | Replicated | Four steps. Calendar import and sharing are dropped. |
| AI daily planning | Left out | Non-goal. |
| Shutdown "Today in review" | Replicated | |
| Highlights, reflection, and sharing | Left out | Team feature. |
| Task detail sheet with field row, title, timer, and ACTUAL and PLANNED | Replicated | Labels read LOGGED and EST. |
| Rich-text notes with a slash menu | Adapted | Plain-text markdown. |
| Actual time history popover | Replicated | Read-only, with no edit entries. |
| Focus mode | Replicated | |
| Focus bar window | Adapted | A tray icon and a global shortcut. |
| Pomodoro tab and breaks (`K`) | Left out | Not in tk's timer model. |
| Calendar pane with events | Adapted | A read-only session timeline. |
| Timeboxing and working sessions | Left out | No scheduled times in tk. |
| Projected `~` start times | Replicated | |
| Weekly objectives and This week ([this-week-objectives.jpg](research/img/this-week-objectives.jpg), [weekly-objective-detail.jpg](research/img/weekly-objective-detail.jpg)) | Left out | Projects cover grouping. The per-weekday time grid in the objective detail is the one piece worth keeping, and the daily chart in the Time screen covers it. |
| Backlog with time buckets | Adapted | Buckets by due date, ranked by urgency. |
| Analytics | Adapted | The Time screen with a gantt chart added. |
| Integrations rail and imports | Left out | Non-goal. |
| Filter by channel (Shift+F) | Replicated | Filter by project or tag. |
| Command palette (Ctrl+K) | Replicated | |
| Keyboard shortcuts | Replicated | Where the action exists. See the table below. |
| Light and dark themes (Shift+L) | Adapted | Dark is the default. Light is a second palette. |
| Global add task (Ctrl+Shift+A) | Replicated | A small quick-add window. |
| Teammates, invites, and comments | Left out | Non-goal. |
| Recurring tasks | Left out | Deferred in PLAN.md. |

## Keyboard

Sunsama's letter keys win when tk has the same action. The `tk ui` keys work as aliases when they do not collide. Letter keys act on the selected task, or on the hovered task when nothing is selected, as in Sunsama.

| Key | Action | Source |
| --- | --- | --- |
| `T` `H` `L` `R` `N` `F` | Today, Board, Projects, Time, Notes, Focus | Sunsama for `T` `H` `F`. tk for the rest, using letters Sunsama spends on dropped features. |
| `P` `O` `B` | Plan, Shutdown, Backlog | Sunsama |
| Up, Down, `j`, `k` | Select previous or next task | Sunsama and tk ui |
| Shift+Up, Shift+Down, `gg`, `G` | First or last task | Sunsama and tk ui |
| Left, Right | First task of the previous or next day on the Board | Sunsama |
| Shift+Left, Shift+Right | Move the view one day | Sunsama |
| Shift+Space | Back to today | Sunsama |
| `A` | Add task to the focused day | Sunsama |
| `o`, `a` | Add sibling below, add child (Projects) | tk ui |
| Enter, Ctrl+Enter | Open Task detail | tk and Sunsama |
| `C`, `x` | Complete or reopen | Sunsama and tk ui |
| Space, `s` | Start or stop the timer | Sunsama and tk ui |
| `V` | Add subtask | Sunsama |
| `W` | Set estimate | Sunsama |
| `!` | Set priority | Sunsama |
| `@` | Set planned date | Sunsama |
| `#` | Set tags | tk |
| `Q`, `m` | Move to another project | Sunsama (channel) and tk ui |
| `b` | Block or unblock | tk ui |
| `=` | Sequence order on or off | tk ui |
| `S` | Plan for today | Sunsama |
| `D` | Push to the next workday | Sunsama |
| `Z` | Move to backlog | Sunsama |
| Ctrl+Up, Ctrl+Down, `J`, `K` | Move up or down in the list | Sunsama and tk ui |
| `>` `<` in Projects | Indent, outdent | tk ui |
| `<` `>` elsewhere | Hide or show the left nav or right panel | Sunsama |
| `c` | Rename inline | tk ui |
| `e`, `E` | Open the file in nvim through WSL, or open the running task's file | tk ui |
| Ctrl+Backspace, `dd` | Delete, with undo | Sunsama and tk ui |
| Ctrl+Z, `u` | Undo | Sunsama and tk ui |
| Shift+F | Filter | Sunsama |
| Ctrl+F, `/` | Search | Sunsama and tk ui |
| Ctrl+K | Command palette | Sunsama |
| Shift+C, Shift+B, Shift+P | Timeline, Backlog, Projects panel | Sunsama for C and B |
| Shift+L | Light or dark | Sunsama |
| `?` | Shortcut list | Both |
| Esc | Close sheet, leave Focus or a flow | Both |
| Ctrl+Shift+A (global) | Quick add | Sunsama |
| Ctrl+Shift+Space (global) | Start or stop the timer | Sunsama |

Single letters are off while a text field has focus. `<` and `>` mean indent and outdent only while the Projects tree has focus.

## Visual direction

The app should look like the colourful terminal board set in a real window. The board look is still being chosen from the mockups in `prototypes/board-v2/`, so this section defines tokens that follow whichever variant wins.

- **Theme.** Dark by default, using the same truecolor palette as the board's `--theme rich` option (Catppuccin Mocha or Tokyo Night, whichever the user picks). A light palette from the same family is the alternative. The app does not use Sunsama's colours.
- **Surfaces.** Base for the window, surface 1 for columns and the nav, surface 2 for cards. Borders are 1 px in a colour one step above the surface. Shadows appear only on hover and drag.
- **Project hues.** Each project gets a hue from an eight-colour list in the palette, in project `position` order, the same as the terminal board. The hue colours the dot, the `#project` chip, the tree guide lines, the timeline blocks, and the chart segments.
- **State colours.** The accent is used only for the running task: its edge, pill, timer digits, and tray icon. It should be the most saturated colour on screen. Red is for blocked, red parents, overdue dates, and the over-threshold pill. Done is dim green. Waiting is the dim text colour.
- **Priority.** `!h` in red-orange, `!m` in yellow, `!l` in blue, as chips with a 15% tint background.
- **Due chips.** Relative text (`today`, `tomorrow`, `1d late`, `in 11d`). Red when late, yellow today and tomorrow, dim later.
- **Icons.** Nerd Font glyphs from the Material Design set (`nf-md-*`) to match the terminal. Bundle "Symbols Nerd Font" in the app so it renders on any Windows machine. Status icons match the board: circle open, check done, play running, hourglass waiting, alert blocked, cancel cancelled.
- **Type.** Titles and labels use a proportional sans at 15 px on cards and 14 px in rows, for the airy feel of the reference. Times, chips, the editor, and the gutter use a Nerd Font mono, such as JetBrains Mono Nerd Font, so numbers line up and the app still reads as tk. See open question 5.
- **Density.** Sunsama's spacing, not the terminal's. Cards have 12 px padding and 8 px gaps. Rows are 52 px on Today and 36 px in the tree.
- **Motion.** 120 ms ease-out on hover and selection. 200 ms on drag lift. A 300 ms fade when a task completes. No other animation.

## The `tk serve` API

`tk serve` is an HTTP server on `127.0.0.1:7878` inside WSL. Windows reaches it through WSL's localhost forwarding. It speaks JSON and uses one bearer token from `~/.config/tk/serve.token`. The app reads that token over `\\wsl.localhost` once at startup. Every write goes through the store functions the CLI uses, so every write also produces an event and rewrites `tk.jsonl`.

Each task in a response has its id, used only as a key and never drawn. It also carries `title`, `project`, `parent`, `parent_title`, `status`, `state` (`open`, `running`, `done`, `cancelled`, `blocked`, `red`, `waiting`), `blocked_since`, `block_reason`, `priority`, `due`, `planned`, `tags`, `sequential`, `step` (`{n, of}` or null), `has_text`, `estimate`, `logged_today`, `logged_total`, and `children` (ids).

| Screen | Call | Purpose |
| --- | --- | --- |
| All | `GET /stream` | Server-sent events. Each write sends `{seq, kind, task, project, date}`. File edits on disk send `{kind: "file", task or note}`. The app refetches the queries that event touches. |
| All | `GET /timer` | Running task and session start, or null. |
| All | `POST /timer/start {task}`, `POST /timer/stop` | Timer rules from the store, including sequence and picker cases. Start on an unordered group returns `409` with the child list for the picker. |
| All | `GET /projects` | Projects with hue index, open and total counts, red flag, and total time. |
| All | `GET /search?q=` | Tasks and notes by title and text. |
| Today, Board | `GET /days?from=&to=` | Per day, the tasks in day order, done tasks, and breadcrumbs, plus `planned` and `shutdown` flags and workload totals. Today includes earlier open planned tasks. |
| Today, Board, Planning | `PUT /days/{date}/order [ids]` | Saves the day order. |
| Today, Board, Projects | `PATCH /tasks/{id}` | Any of title, planned, due, priority, tags, estimate, sequential. |
| Today, Board, Projects | `POST /tasks` | Create from title text with directives, plus optional project, parent, planned, and position. |
| Board, Projects | `POST /tasks/{id}/move {project, parent, position}` | Reorder, indent, outdent, reparent, change project. |
| All lists | `POST /tasks/{id}/done`, `/reopen`, `/block {reason}`, `/unblock`, `DELETE /tasks/{id}` | Status changes. Done on a parent with open children returns `409` until it is sent with `cascade: true`. |
| All lists | `POST /undo` | Undoes the last write from this client. |
| Planning, Backlog | `GET /backlog` | Open, unplanned tasks with urgency, red and waiting excluded unless `all=1`. |
| Planning, Shutdown | `PUT /days/{date}/state {planned, shutdown}` | Ritual flags, stored in `ui_state`. |
| Shutdown | `GET /days/{date}/review` | Worked-on tasks, didn't-get-to tasks, total, and time per project. |
| Projects | `GET /projects/{id}/tree?done=` | Full tree with times. |
| Projects | `POST /projects`, `PATCH /projects/{id}`, `DELETE /projects/{id}`, `POST /projects/{id}/move {position}` | Project edits. |
| Task detail, Focus | `GET /tasks/{id}` | Task plus children, parent chain, events, and logged time per day. |
| Task detail, Focus | `GET /tasks/{id}/file`, `PUT /tasks/{id}/file {text, version}` | File text and a version from size and mtime. A stale version returns `409`. |
| Task detail | `POST /tasks/{id}/edit` | Opens the file in the WSL editor through `tk edit` in a new Windows Terminal tab. |
| Timeline, Time | `GET /sessions?from=&to=` | Sessions with task, project, start, and end. The running session has no end. |
| Time | `GET /time?from=&to=&group=project` | Totals, daily stacks, and the per-project tree with parent sums. |
| Notes | `GET /notes?project=`, `POST /notes`, `GET /notes/{id}/file`, `PUT /notes/{id}/file`, `DELETE /notes/{id}` | Notes with the same version rule as task files. |
| Notes | `GET /tasks/titles?ids=` | Titles and states for mention chips. |
| Settings | `GET /ui/{key}`, `PUT /ui/{key}` | Workload threshold, planning and shutdown times, theme, panel widths. |

When the stream drops, the app shows a slim banner reading **tk serve is offline**, keeps the last data on screen read-only, and retries every two seconds. After it reconnects it refetches every view. This settles the WSL restart case in PLAN.md's "Unproven" list.

## Open questions

1. **Estimates.** Sunsama's workload counter, projected times, planning step 3, and shutdown bar all need a planned time per task. tk has none. Recommendation: add `estimate INTEGER` in minutes to `tasks`, settable with `~45m` in `tk add` and with `W` in the app. Without it, the app hides those features and the day plan loses most of its value.
2. **Day order.** Recommendation: store a `day_order` table of `(date, task, position)` in the store rather than in `ui_state`, so it lands in `tk.jsonl` and in git like other plan data.
3. **Rollover.** Should unfinished tasks from earlier days stay on their old date and show on Today with a `from Mon` chip, or should the app move them to today when you open it? Recommendation: leave the date alone, and let planning step 1 decide. Silent writes would make the git history noisy.
4. **Focus bar.** A floating always-on-top timer window matches Sunsama more closely than a tray icon, but Wails v2 has one window per app. Recommendation: ship the tray icon and global shortcut first, and add the floating window if you miss it after a week.
5. **Fonts.** Proportional titles with mono numbers, or mono everywhere for a stronger terminal feel? Recommendation: proportional titles with mono numbers and chips. Mono titles wrap badly in 272 px columns. A setting can switch.
6. **Gantt grouping.** PLAN.md asks whether gantt rows group under their project. Recommendation: group under project headers, with tasks under them in tree order, collapsible.
7. **Done tasks on Today.** Sunsama keeps them in place, dimmed. Recommendation: sink them under a Done divider, as drawn above.
8. **Default view.** Today or Board on launch? Recommendation: Today, as Sunsama does, because Board needs a wide window.
9. **Server port and token.** Recommendation: fixed port `7878`, overridable in `config.toml`, with a token file created by `tk serve` on first run.

## Decisions

These were settled while building the app against the fake server in `desktop/devserver/`. The real `tk serve` must match them, or the app's typed client in `desktop/frontend/src/lib/api.ts` must change with it.

### Units and shapes

1. **Units.** `estimate` is minutes. `logged_today`, `logged_total`, `logged_day`, every `logged` field, and the `workload` numbers are seconds. The workload threshold is minutes.
2. **Task fields.** Tasks also carry `project_name`, `hue` (0 to 7, the project's palette slot), and `completed` (date or null). Tree responses add `depth`. Day responses add `logged_day`. Backlog responses add `urgency`.
3. **Days.** `GET /days?from=&to=` returns `{today, now, threshold, days}`. `today` and `now` are the server's clock, and the app uses them rather than the Windows clock. Each day is `{date, tasks, done, breadcrumbs: [{task, logged}], planned, shutdown, workload: {logged, estimate, remaining}}`. Open tasks are listed only on today and later days. Today also lists open tasks planned for an earlier day, which is the rollover. Past days list done tasks and breadcrumbs only. Today's view calls `/days?from=d&to=d` rather than a separate `/days/{date}`.
4. **Day order.** `PUT /days/{date}/order` takes a bare JSON array of task ids.
5. **Timer.** `GET /timer` returns `{task, started}` or `null`. `POST /timer/start {task}` returns the same shape, plus `warning` when the task is waiting.
6. **409 bodies.** Starting an unordered group, or completing a parent with open subtasks, returns `{error, children}`, where `children` is a list of tasks. A stale file save returns `{error, text, version}` with the disk copy, so the conflict bar can reload without another request.
7. **Tree.** `GET /projects/{id}/tree?done=` returns `{project, tasks}` with `tasks` flat in depth-first order and a `depth` on each.
8. **Task detail.** `GET /tasks/{id}` returns `{task, children, chain: [{id, title}], events: [{at, kind, detail}], days: [{date, logged}]}`.
9. **Review.** `GET /days/{date}/review` returns `{date, worked: [{task, logged}], missed, total, estimate, by_project: [{project, name, hue, logged}]}`.
10. **Time.** `GET /time?from=&to=` returns `{total, daily_avg, done, estimated, days: [{date, by_project, estimate}], projects: [{project, name, hue, logged, groups: [{task, title, logged}]}]}`. `groups` are the top-level tasks, with descendant time summed in.
11. **Projects.** `GET /projects` returns `{id, name, position, hue, open, total, red, logged}` per project.
12. **Dates in writes.** `planned` and `due` in `PATCH /tasks/{id}` accept the same words as the CLI (`today`, `tomorrow`, `fri`, `+3d`) as well as ISO dates. The server parses them. `null` clears.
13. **Create.** `POST /tasks {text, project?, parent?, planned?, position?}`. `text` carries directives (`!h`, `due:fri`, `@tomorrow`, `#tag`, `-p project`, `~45m`), parsed by the server as in `tk add`.
14. **Stream events.** Each event is `{seq, kind, task?, note?, project?, date?}`. Kinds are `task`, `timer`, `order`, `day`, `project`, `file`, `note`, `ui`, `undo`, and `reset`. A `file` event names the task or the note whose file changed. The app refetches every query on `undo`, `reset`, and reconnect.
15. **ui_state keys.** `workload_threshold` (minutes, default 360), `planning_time` and `shutdown_time` (`HH:MM`), `theme` (`light` or `dark`, absent means follow Windows), `focus_on_start` (`0` turns it off), and `planned:<date>` and `shutdown:<date>` for the ritual flags. `GET /ui/{key}` returns `{value}`.

### Transport

16. **The token never reaches the page.** The Wails app serves the frontend and proxies `/api/*` to `tk serve`, adding the bearer token in Go. WebView2 buffers responses from that proxy, so the stream cannot pass through it. A Go bridge reads `/stream` and re-emits each event as a Wails event (`tk:event`, `tk:online`). In a plain browser, for development, the page reads `/stream` with `fetch` instead.
17. **Token discovery.** In order: `TK_TOKEN`, `TK_TOKEN_FILE`, `\\wsl.localhost\*\home\*\.config\tk\serve.token`, the same under `\\wsl$`, `wsl.exe -e sh -c 'cat ~/.config/tk/serve.token'`, then `~/.config/tk/serve.token`. `TK_SERVE_URL` overrides `http://127.0.0.1:7878`.
18. **Writes while offline.** The app refuses writes while the stream is down and says so in a toast, rather than queueing them.
19. **Mentions.** A note stores a mention as `^` followed by the task id. The editor shows a chip with the title and keeps the ids in a side list, so no id appears on screen.

### Where the app departs from this document

20. **Theme follows Windows.** The build brief overrides "dark by default". `Shift+L` toggles and saves the choice to `ui_state`.
21. **Icons and type.** Lucide icons, Inter for text, and JetBrains Mono for numbers, chips, and the editor, all bundled. The brief overrides the Nerd Font glyphs. Status shapes match the board: circle, check, play, hourglass, alert.
22. **Surfaces and motion.** The brief asks for layered translucent surfaces, soft resting shadows, and spring motion. Shadows show at rest, not only on hover and drag, and drag lift, drops, and sheets use springs. Everything falls back to instant changes under `prefers-reduced-motion`.
23. **Row wrapping.** Today rows wrap their chips under the title when the list is narrower than 720 px, not 900 px. At 900 px there was still room for every chip on one line.
24. **Keys are case-sensitive.** The table above writes letters in capitals, but `B` and `Shift+B`, `S` and `s`, `C` and `c` collide if read loosely. The app reads them so: `s` starts the timer and `Shift+S` plans for today. `c` completes outside Projects and renames inside it. `b` blocks or unblocks, and `Shift+B` toggles the Backlog panel, so the Backlog view has no letter (it is one click in the nav). `d` pushes to the next workday after a 400 ms pause, and `dd` deletes. `o` opens Shutdown except in Projects, where it adds a sibling.
25. **Close while the timer runs.** Closing the window hides it to the tray while a timer runs, so the tray keeps the running task in reach. With no timer, closing quits.
26. **Azure Boards card chip.** A task linked to an Azure Boards card (phase 13, `tk az`) carries `"az": {"card": 4301, "url": "..."}` in every task response, `null` when unlinked. The app shows a dim chip, a Lucide `square-kanban` icon and `#4301`, on Today rows, board cards, mini rows and the detail sheet's field bar. On Today rows it sits beside the title, because the hover actions cover the end of the chips. Clicking it opens the card in the default browser through the Wails `BrowserOpenURL` runtime, `window.open` in a plain browser, and does not select or open the task. Card numbers show; tk ids still do not.
