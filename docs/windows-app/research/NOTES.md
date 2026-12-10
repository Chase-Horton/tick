# Sunsama client research notes

Research for [DESIGN.md](../DESIGN.md). Collected 2026-12-09.

All images are third-party screenshots kept here for reference only. They do not ship with `tk`. Each file was re-encoded to JPEG by a headless browser, so the bytes differ from the source.

## How the images were collected

- Playwright with Chromium loaded the Sunsama site and the help center, saved full-page captures, and listed every embedded image.
- Google Images answered every headless request with its "unusual traffic" captcha page, so it gave no results. Bing Images gave the same kind of results for the same queries ("sunsama app screenshot", "sunsama daily planning screenshot", "sunsama kanban today view"). Its result list links each image to the page that embeds it. 221 candidates were downloaded into a scratch folder outside the repo, viewed on contact sheets, and the 22 most informative kept. The queries for focus mode and weekly objectives returned unrelated photos.
- Reddit refused unauthenticated requests. YouTube was not scraped. The help center's video chapter list for daily planning stands in for it.

## Image index

The second column is the image URL. The third is the page that shows it.

| File | Image URL | Page | What it shows |
| --- | --- | --- | --- |
| [board-calendar-light-2022.jpg](img/board-calendar-light-2022.jpg) | https://thesweetsetup.com/wp-content/uploads/2022/12/Sunsama-First-Impressions-1.png | https://thesweetsetup.com/some-first-impressions-of-sunsama-the-focus-course-in-app-form/ | Full desktop window. Left nav with month calendar and channel list, two day columns, single-day calendar pane with timeboxed blocks, icon rail on the far right. |
| [board-annotated-regions.jpg](img/board-annotated-regions.jpg) | https://juliety.com/wp-content/uploads/2023/09/sunsama-app-review-dashboard.jpg | https://juliety.com/sunsama-review | The same layout with the mini calendar, the day columns, and the integrations rail outlined. Cards show inline subtasks and a duration pill. |
| [board-dark-mode.jpg](img/board-dark-mode.jpg) | https://9to5mac.com/wp-content/uploads/sites/6/2023/01/Screenshot-2023-01-23-at-4.49.58-PM.png | https://9to5mac.com/2023/01/24/hands-on-sunsama-is-a-new-daily-planner-app-that-claims-its-not-a-productivity-app/ | Dark theme board with four day columns. Selected channel row filled green. "Shutdown" and "Plan" links in column headers. Done cards dimmed. |
| [board-timeboxed-cards.jpg](img/board-timeboxed-cards.jpg) | https://thesweetsetup.com/wp-content/uploads/2022/12/Sunsama-First-Impressions-7.png | https://thesweetsetup.com/some-first-impressions-of-sunsama-the-focus-course-in-app-form/ | Left nav collapsed. Cards with coloured start-time badges that match their calendar blocks. Current-time red line in the calendar. |
| [board-projected-and-repeat.jpg](img/board-projected-and-repeat.jpg) | https://thesweetsetup.com/wp-content/uploads/2023/01/Sunsama-Habits-1.png | https://thesweetsetup.com/how-to-create-habits-with-sunsama/ | Cards with a grey projected time (`~8:00 am`), repeat icons, and a hover row of three round action buttons. |
| [board-toolbar-2024.jpg](img/board-toolbar-2024.jpg) | https://squeezegrowth.com/wp-content/uploads/2024/07/Sunsama-interface-scaled.jpeg | https://squeezegrowth.com/sunsama-vs-ellie/ | 2024 board with the left nav hidden, a toolbar (Today, Filter, Board), five day columns, and a slim right icon rail. |
| [today-list-and-calendar-2025.jpg](img/today-list-and-calendar-2025.jpg) | https://pub-f7ae218077e542729e28e6f8f45a9a40.r2.dev/images/home-hero-day-360bfd6024d6d050.webp | https://www.sunsama.com/ | Current Today view. One task per row with start times in a left gutter, meta chips on the right, a running timer pill, and the calendar pane. |
| [left-nav-2025.jpg](img/left-nav-2025.jpg) | https://pub-37dd0e021abc49ef9686b2ccbe48ab5f.r2.dev/images/left-navigation-panel-real-e3e36c7892c59252.png | https://help.sunsama.com/docs/usage-guides/workspace-navigation | Current left nav. Today, This week, Board, Calendar, Focus, then Daily rituals, Weekly rituals, Backlog. A "Start" badge marks a ritual that is due. |
| [planning-add-tasks-step.jpg](img/planning-add-tasks-step.jpg) | https://thesweetsetup.com/wp-content/uploads/2023/03/Startup-Shutdown-Sunsama-1.png | https://thesweetsetup.com/how-to-startup-and-shutdown-your-day-with-sunsama/ | Daily planning step "add tasks". Prompt pane on the left, Today list in the middle with a workload counter, calendar on the right. |
| [shutdown-today-in-review.jpg](img/shutdown-today-in-review.jpg) | https://maplemetric.com/wp-content/uploads/2024/07/image-20-1024x553.png | https://maplemetric.com/sunsama-review/ | Shutdown step one. Total time bar against planned, a donut by channel, and "worked on" and "didn't get to" columns. |
| [shutdown-highlights.jpg](img/shutdown-highlights.jpg) | https://pub-37dd0e021abc49ef9686b2ccbe48ab5f.r2.dev/images/daily-highlights-beta-303edb8bf9c863f2.png | https://help.sunsama.com/docs/usage-guides/daily-highlights | Shutdown step two. A written reflection and a list of the day's work with summaries. |
| [task-detail-modal-running-card.jpg](img/task-detail-modal-running-card.jpg) | https://images.ctfassets.net/dm4oa8qtogq0/2hAIzoUe46orPU2pyJ80tZ/a77a036239ca516cd06b3b4727b202e7/Screen_Shot_2020-09-21_at_1.17.59_PM.png | https://todoist.com/integrations/apps/sunsama | Task detail modal over the board. Behind it, a running card expands to show a pause button and ACTUAL and PLANNED times. |
| [task-detail-timer-panel.jpg](img/task-detail-timer-panel.jpg) | https://pub-37dd0e021abc49ef9686b2ccbe48ab5f.r2.dev/images/task-timer-38a36c5d3df57012.png | https://help.sunsama.com/docs/usage-guides/tasks/planned-and-actual-times | Current task detail as a right-side sheet. Header row of fields, title with a play button, ACTUAL and PLANNED. The board card shows `0:05 / 1:00`. |
| [actual-time-history-popover.jpg](img/actual-time-history-popover.jpg) | https://pub-37dd0e021abc49ef9686b2ccbe48ab5f.r2.dev/images/actual-time-history-839d13e9a5759c0a.png | https://help.sunsama.com/docs/usage-guides/tasks/planned-and-actual-times | Actual time popover with preset durations, per-day history, and "Edit entries". Activity log under the task. |
| [workload-counter-actual-vs-planned.jpg](img/workload-counter-actual-vs-planned.jpg) | https://pub-37dd0e021abc49ef9686b2ccbe48ab5f.r2.dev/images/workload-actual-vs-planned-a875beb07fa4b473.png | https://help.sunsama.com/docs/usage-guides/tasks/planned-and-actual-times | The workload pill at the top of a day column in its "actual / planned" mode. |
| [working-session-popout.jpg](img/working-session-popout.jpg) | https://pub-37dd0e021abc49ef9686b2ccbe48ab5f.r2.dev/images/working-session-popout-4fbb178fd1b2a21e.png | https://help.sunsama.com/docs/usage-guides/timeboxing | Card with a start-time badge, hover action row, and an expanded play and planned strip. A pop-out single-day calendar. |
| [focus-mode-tablet.jpg](img/focus-mode-tablet.jpg) | https://onplanners.com/sites/default/files/styles/fancybox/public/collection/screenshot/sunsama_22.png | https://onplanners.com/apps/time-management | Focus mode. Focus and Pomodoro tabs, large title, green running ACTUAL time, PLANNED, a STOP button, subtasks and notes. |
| [focus-mode-subtasks.jpg](img/focus-mode-subtasks.jpg) | https://pub-f7ae218077e542729e28e6f8f45a9a40.r2.dev/images/68cb22351c5fe3d29e974b02_e87c72bbca9b684c034e694f677592a2_Focus-Page2.avif | https://www.sunsama.com/ | Focus mode with per-subtask ACTUAL and PLANNED columns and notes below. |
| [weekly-objective-detail.jpg](img/weekly-objective-detail.jpg) | https://thesweetsetup.com/wp-content/uploads/2022/12/Sunsama-First-Impressions-4.png | https://thesweetsetup.com/some-first-impressions-of-sunsama-the-focus-course-in-app-form/ | Objective modal with linked tasks, `actual / planned` per task, and a Mon to Sun grid of time worked. Objectives list in the right pane. |
| [this-week-objectives.jpg](img/this-week-objectives.jpg) | https://pub-37dd0e021abc49ef9686b2ccbe48ab5f.r2.dev/images/this-week-page-objectives-e3e0863cf73e3263.png | https://help.sunsama.com/docs/usage-guides/weekly-objectives | This week page. Objectives as cards with nested tasks and time pills, and two summary cards on the right. |
| [backlog-time-buckets.jpg](img/backlog-time-buckets.jpg) | https://pub-37dd0e021abc49ef9686b2ccbe48ab5f.r2.dev/images/backlog-time-buckets-71e1a7e17e88b58b.png | https://help.sunsama.com/docs/usage-guides/backlog | Backlog as a dense row list grouped under tinted section headers. Each row has a title, a folder, and meta on the right. |
| [weekly-daily-breakdown-chart.jpg](img/weekly-daily-breakdown-chart.jpg) | https://pub-f7ae218077e542729e28e6f8f45a9a40.r2.dev/images/68b1ca73e31f495521c6e4af_time%20went.avif | https://www.sunsama.com/ | Weekly review chart. Stacked bars per day coloured by channel, with a legend. |
| [site-home-fullpage.jpg](img/site-home-fullpage.jpg) | Playwright full-page capture | https://www.sunsama.com/ | The marketing home page as rendered on 2026-12-09, for context. |

The full-page capture of `/daily-planning` came out blank because the page draws its content on scroll, so it was dropped. `/features`, `/timeboxing`, `/integrations`, `/changelog`, `/focus-mode`, and `/daily-shutdown` return 404 on the current site. Their content moved to `/features/daily-planning`, `/integrations/<tool>`, and the help center.

## Notes per source

### Help center, workspace navigation

https://help.sunsama.com/docs/usage-guides/workspace-navigation

- The window has three parts: left panel, main view, right panel.
- Left panel order: workspace menu, Today (T), This week (N), Board (H), Calendar (J), Focus (F), Daily rituals (Plan P, Shutdown O, Highlights), Weekly rituals (Plan, Review), Backlog (B) with folders.
- A ritual shows a "Start" badge when it is due and a check once it is done.
- `<` hides the left panel. While hidden, the cursor at the left edge slides it back in. `>` hides the right panel.
- Date arrows move by a day, week, or month depending on the view. Shift+Space returns to today.
- The right panel has an icon strip on its right edge: calendar, integrations, objectives, backlog, archive, search, trash, and `+`.

### Help center, Today view and Kanban board

https://help.sunsama.com/docs/usage-guides/today-view and https://help.sunsama.com/docs/getting-started/basics/kanban-task-view

- Today is the default view. It shows one day's list with this week's objectives to its left. The objectives column hides below 1024 px.
- On a wide window each task is one row with details on the right. Narrower windows wrap rows to two lines, then to cards.
- A timeboxed task shows its time as a coloured badge. A grey time starting with `~` is projected from the list order.
- Board: one column per day, each with a date header, an add button, and the list.
- Unfinished tasks roll over to the next day at midnight.
- A task you worked on but did not finish leaves a faded "completion credit" on that past day, with no checkbox.

### Help center, keyboard shortcuts

https://help.sunsama.com/docs/usage-guides/keyboard-driven-actions/keyboard-shortcuts

- `?` lists shortcuts. Cmd+K (Ctrl+K on Windows) opens the command palette.
- Add: `A`. Directives in the title: `~` planned time, `#` channel, `!` priority, `@` start date, `>` make subtask of.
- Select: arrows or hover. Shift+Up and Shift+Down jump to the first or last task. Left and Right jump to the previous or next day.
- On a task: Ctrl+Enter open, `C` complete, Space timer, `Q` channel, `W` planned time, `E` actual time, `!` priority, `@` start date, `V` add subtask, Ctrl+D duplicate, Ctrl+Backspace delete, Ctrl+Z undo.
- Move: `S` to today, `D` snooze one day, `Z` to backlog, Ctrl+Up and Ctrl+Down reorder.
- Views: `H` board, `J` calendar, `T` today, `N` this week, `P` plan, `O` shutdown, `B` backlog, `F` focus, `K` break, Shift+F filter, Shift+L dark mode, Ctrl+F search.
- Right panels: Shift plus a letter, such as Shift+C calendar and Shift+B backlog.
- Global shortcuts in the desktop app: Ctrl+Shift+A add task, Ctrl+Shift+Space start or stop the timer.

### Help center, focus mode and focus bar

https://help.sunsama.com/docs/usage-guides/focus-mode and https://help.sunsama.com/docs/usage-guides/focus-bar

- `F` on a hovered task enters focus mode. Starting a timer enters it by default.
- In focus mode you can add subtasks, edit notes, run the timer, and complete. Up and Down move focus to the next task in today's list. `A` adds a task without leaving.
- Completing the focused task moves focus to the next one.
- Esc exits.
- The focus bar is a small always-on-top window with play, pause, and check buttons. Clicking it brings the main window forward.

### Help center, planned and actual times

https://help.sunsama.com/docs/usage-guides/tasks/planned-and-actual-times

- Planned time is the estimate. The sum of planned times is the day's workload.
- Actual time comes from the timer or manual entry. History lists the time per day.
- Board and focus mode show the time for that day. The open task shows totals over all days.
- The workload counter at the top of the column cycles through time remaining, work time remaining, and actual versus planned. It turns yellow near the threshold and red over it.

### Help center, daily planning, legacy flow

https://help.sunsama.com/docs/usage-guides/daily-planning/legacy

- Steps: reflect on yesterday if no shutdown happened, add tasks to today, check predicted workload against a threshold, finalize order and optional timeboxes, share.
- During the workload step, `D` defers a task and `Z` sends it to the backlog.
- The help page advises new users to plan about 5.5 hours of an 8-hour day.
- The current default flow is an AI planner. It is out of scope for `tk`.

### Help center, shutdown and highlights

https://help.sunsama.com/docs/usage-guides/daily-highlights

- Start with `O` or the Shutdown nav item. The item shows "Start" after the configured shutdown time.
- Step one, "Today in review": total time, what you worked on, what you did not get to.
- Step two: highlights and a reflection, then "Done for the day".
- Shutdown does not move unfinished tasks. They roll over.

### Help center, timeboxing

https://help.sunsama.com/docs/usage-guides/timeboxing

- Drag a task onto the calendar to create a working session as long as its remaining planned time. Moves snap to 5 minutes.
- A task can have several working sessions. Its planned time is their total.

### Help center, analytics

https://help.sunsama.com/docs/usage-guides/analytics

- Range picker: this week, last week, this month, last month, this quarter, or custom up to 93 days.
- Four totals: time tracked, planned time, daily average over days with tracking, tasks completed.
- Daily chart of tracked versus planned time, coloured by channel.
- Time breakdown by channel. Planned versus actual by task size.

### Help center, backlog and weekly objectives

https://help.sunsama.com/docs/usage-guides/backlog and https://help.sunsama.com/docs/usage-guides/weekly-objectives

- The backlog holds tasks with no day. It groups them into folders or time buckets, such as "next week or two" and "next month".
- Weekly objectives are goals with linked tasks. The This week page sums their planned time against the time available.

### The Sweet Setup, first impressions and startup and shutdown

https://thesweetsetup.com/some-first-impressions-of-sunsama-the-focus-course-in-app-form/ and https://thesweetsetup.com/how-to-startup-and-shutdown-your-day-with-sunsama/

- The reviewer describes the morning flow in four steps: dump everything in, estimate and categorize, defer until the workload fits, schedule onto the calendar.
- He starts most days with about 16 hours planned and defers down to 8 or 9.
- Shutdown takes about two minutes. It ends on a full-screen "done for the day" message.
- He skips shutdown often and reviews yesterday at the start of the next morning's plan, which is why the planning flow starts with "reflect on yesterday".

### 9to5Mac hands-on, Juliety, Maple Metric, squeezegrowth, Todoist integration page, onplanners

Links are in the image index. These pages gave screenshots only. The 9to5Mac article URL guessed from the image path returned 404, and the other articles repeated what the help center says.

### Product Hunt and Reddit

https://www.producthunt.com/products/sunsama returned a bot check page. Reddit's search API refused unauthenticated requests. Neither source added anything.

## Measurements from the screenshots

These numbers are estimates read from screenshots, scaled to a 1440 px wide window. Label: inferred.

| Element | Size |
| --- | --- |
| Left nav | 240 px wide, mini month calendar about 200 px tall at the top in the 2022 layout |
| Day column | about 270 px wide, cards inset 8 px, 12 to 16 px gutter between columns |
| Card | 12 px padding, 6 px radius, 1 px shadow, white on a light grey column. Title 15 px, meta 12 px |
| Right calendar pane | about 280 to 300 px wide plus a 48 px icon rail |
| Today row (2025) | about 58 px tall, title 17 px, a 60 px time gutter on the left |
| Column header | day name 24 px bold, date 14 px grey, 4 px progress bar under it |
| Focus mode | title about 28 px, ACTUAL and PLANNED as 24 px numbers with 10 px caps labels above |
