// The keyboard table from DESIGN.md, as data. One handler reads it.
import { app, type View } from './app.svelte';
import type { Task } from './api';

export interface Binding {
  keys: string[]; // "c", "Shift+C", "Ctrl+K", "gg", "dd"
  label: string;
  run: (t: Task | undefined) => unknown;
  /** Needs a target task. */
  task?: boolean;
  /** Only in these views. */
  only?: View[];
  /** Not in these views. */
  not?: View[];
}

const go = (v: View) => () => app.go(v);
const withTask = (fn: (t: Task) => unknown) => (t: Task | undefined) => t && fn(t);

function step(dir: 1 | -1 | 'first' | 'last') {
  const list = app.order;
  if (!list.length) return;
  const i = list.findIndex((t) => t.id === app.selected);
  const next = dir === 'first' ? 0 : dir === 'last' ? list.length - 1 : i < 0 ? 0 : Math.max(0, Math.min(list.length - 1, i + dir));
  app.select(list[next].id);
  document.querySelector(`[data-drag-id="${CSS.escape(list[next].id)}"]`)?.scrollIntoView({ block: 'nearest' });
}

/** Board only: the first card of the column left or right of the selected card. */
function column(dir: 1 | -1) {
  const cols = [...document.querySelectorAll<HTMLElement>('[data-day]')];
  const sel = app.selected ? document.querySelector(`[data-day] [data-drag-id="${CSS.escape(app.selected)}"]`) : null;
  const at = sel ? cols.findIndex((c) => c.contains(sel)) : cols.findIndex((c) => c.dataset.day === app.date) - dir;
  for (let i = at + dir; i >= 0 && i < cols.length; i += dir) {
    const first = cols[i].querySelector<HTMLElement>('[data-drag-id]');
    if (first) {
      app.select(first.dataset.dragId!);
      first.scrollIntoView({ block: 'nearest', inline: 'nearest' });
      return;
    }
  }
}

async function shift(t: Task, dir: 1 | -1) {
  const date = t.planned && t.planned >= app.today ? t.planned : app.today;
  const ids = app.order.filter((x) => x.state !== 'done' && x.state !== 'cancelled' && (x.planned === date || (date === app.today && x.planned && x.planned < date))).map((x) => x.id);
  const i = ids.indexOf(t.id);
  if (i < 0) return;
  await app.reorderDay(date, ids, t.id, Math.max(0, i + dir));
}

export const bindings: Binding[] = [
  { keys: ['t'], label: 'Today', run: go('today') },
  { keys: ['h'], label: 'Board', run: go('board') },
  { keys: ['l'], label: 'Projects', run: go('projects') },
  { keys: ['r'], label: 'Time', run: go('time') },
  { keys: ['n'], label: 'Notes', run: go('notes') },
  { keys: ['f'], label: 'Focus on the task', run: (t) => app.openFocus(t?.id) },
  { keys: ['p'], label: 'Plan the day', run: go('plan') },
  { keys: ['o'], label: 'Shutdown', run: go('shutdown'), not: ['projects'] },
  { keys: ['ArrowDown', 'j'], label: 'Next task', run: () => (app.view === 'focus' ? app.focusNext(1) : step(1)) },
  { keys: ['ArrowUp', 'k'], label: 'Previous task', run: () => (app.view === 'focus' ? app.focusNext(-1) : step(-1)) },
  { keys: ['Shift+ArrowUp', 'gg'], label: 'First task', run: () => step('first') },
  { keys: ['Shift+ArrowDown', 'Shift+G'], label: 'Last task', run: () => step('last') },
  { keys: ['ArrowLeft'], label: 'First task of the previous day', run: () => column(-1), only: ['board'] },
  { keys: ['ArrowRight'], label: 'First task of the next day', run: () => column(1), only: ['board'] },
  { keys: ['Shift+ArrowLeft'], label: 'Previous day', run: () => app.moveDate(-1) },
  { keys: ['Shift+ArrowRight'], label: 'Next day', run: () => app.moveDate(1) },
  { keys: ['Shift+ '], label: 'Back to today', run: () => (app.date = app.today) },
  { keys: ['a'], label: 'Add a task to the focused day', run: () => focusAdd(), not: ['projects'] },
  { keys: ['Enter', 'Ctrl+Enter'], label: 'Open task detail', task: true, run: withTask((t) => app.openDetail(t)), not: ['projects'] },
  { keys: ['c', 'x'], label: 'Complete or reopen', task: true, run: withTask((t) => app.complete(t)), not: ['projects'] },
  { keys: [' ', 's'], label: 'Start or stop the timer', run: (t) => app.toggleTimer(t ?? app.timer.data?.task) },
  { keys: ['v'], label: 'Add subtask', task: true, run: withTask((t) => app.addSubtask(t)) },
  { keys: ['w'], label: 'Set estimate', task: true, run: withTask((t) => app.askEstimate(t)) },
  { keys: ['!'], label: 'Set priority', task: true, run: withTask((t) => app.askPriority(t)) },
  { keys: ['@'], label: 'Set planned date', task: true, run: withTask((t) => app.askDate(t, 'planned')) },
  { keys: ['#'], label: 'Set tags', task: true, run: withTask((t) => app.askTags(t)) },
  { keys: ['q', 'm'], label: 'Move to another project', task: true, run: withTask((t) => app.askProject(t)) },
  { keys: ['b'], label: 'Block or unblock', task: true, run: withTask((t) => app.block(t)) },
  { keys: ['='], label: 'Sequence order on or off', task: true, run: withTask((t) => app.toggleSequence(t)) },
  { keys: ['Shift+S'], label: 'Plan for today', task: true, run: withTask((t) => app.planToday(t)) },
  { keys: ['d'], label: 'Push to the next workday', task: true, run: withTask((t) => app.pushNextWorkday(t)) },
  { keys: ['z'], label: 'Move to backlog', task: true, run: withTask((t) => app.toBacklog(t)) },
  { keys: ['Ctrl+ArrowUp', 'Shift+K'], label: 'Move up', task: true, run: withTask((t) => shift(t, -1)), not: ['projects'] },
  { keys: ['Ctrl+ArrowDown', 'Shift+J'], label: 'Move down', task: true, run: withTask((t) => shift(t, 1)), not: ['projects'] },
  { keys: ['<'], label: 'Hide or show the sidebar', run: () => (app.navHidden = !app.navHidden), not: ['projects'] },
  { keys: ['>'], label: 'Hide or show the right panel', run: () => (app.panel = app.panel ? null : 'timeline'), not: ['projects'] },
  { keys: ['e'], label: 'Open the file in nvim', task: true, run: withTask((t) => app.openInEditor(t)) },
  { keys: ['Shift+E'], label: "Open the running task's file", run: () => app.timer.data && app.openInEditor(app.timer.data.task) },
  { keys: ['Ctrl+Backspace', 'dd'], label: 'Delete, with undo', task: true, run: withTask((t) => app.remove(t)) },
  { keys: ['Ctrl+z', 'u'], label: 'Undo', run: () => app.undo() },
  { keys: ['Shift+F'], label: 'Filter', run: () => (app.filterOpen = !app.filterOpen) },
  { keys: ['Ctrl+f', '/'], label: 'Search', run: () => (app.panel = 'search') },
  { keys: ['Ctrl+k'], label: 'Command palette', run: () => (app.palette = true) },
  { keys: ['Shift+C'], label: 'Timeline panel', run: () => (app.panel = app.panel === 'timeline' ? null : 'timeline') },
  { keys: ['Shift+B'], label: 'Backlog panel', run: () => (app.panel = app.panel === 'backlog' ? null : 'backlog') },
  { keys: ['Shift+P'], label: 'Projects panel', run: () => (app.panel = app.panel === 'projects' ? null : 'projects') },
  { keys: ['Shift+L'], label: 'Light or dark', run: () => app.setTheme(app.theme === 'dark' ? 'light' : 'dark') },
  { keys: ['?'], label: 'Shortcut list', run: () => (app.help = !app.help) },
  { keys: ['Ctrl+Shift+A'], label: 'Quick add', run: () => (app.quickAdd = true) },
  { keys: ['Ctrl+Shift+Enter'], label: 'Expand task detail', run: () => app.detail && (app.detailWide = !app.detailWide) },
];

let addHandler: (() => void) | null = null;
/** The view that owns an add field registers it here, for `a`. */
export function onAdd(fn: (() => void) | null) {
  addHandler = fn;
}
function focusAdd() {
  if (addHandler) addHandler();
  else app.quickAdd = true;
}

/** Normalises a keydown into the table's notation: "c", "Shift+C", "Ctrl+k", "Shift+ArrowUp", "!". */
export function chord(e: KeyboardEvent): string {
  const k = e.key;
  const letter = /^[a-z]$/i.test(k);
  const named = k.length > 1 || k === ' ';
  const mods: string[] = [];
  if (e.ctrlKey || e.metaKey) mods.push('Ctrl');
  if (e.altKey) mods.push('Alt');
  // A shifted symbol such as ! or ? already says Shift in its character.
  if (e.shiftKey && (letter || named)) mods.push('Shift');
  const key = letter ? (e.shiftKey ? k.toUpperCase() : k.toLowerCase()) : k;
  return [...mods, key].join('+');
}

const SEQ_MS = 400;
let pending: { key: string; timer: ReturnType<typeof setTimeout> } | null = null;

function find(key: string): Binding | undefined {
  return bindings.find((b) => b.keys.includes(key) && (!b.only || b.only.includes(app.view)) && (!b.not || !b.not.includes(app.view)));
}

function exec(b: Binding) {
  const t = app.target();
  if (b.task && !t) return app.toast('Select a task first.');
  b.run(t);
}

/** Handles a key press. Returns true when it used the key. */
export function handleKey(e: KeyboardEvent): boolean {
  const key = chord(e);
  // Two-key sequences: gg and dd. A lone d waits briefly, then pushes to the next workday.
  if (pending) {
    const first = pending.key;
    clearTimeout(pending.timer);
    pending = null;
    const seq = find(first + key);
    if (seq) {
      exec(seq);
      return true;
    }
    const single = find(first);
    if (single) exec(single);
  }
  if (key === 'g' || key === 'd') {
    const k = key;
    pending = {
      key: k,
      timer: setTimeout(() => {
        pending = null;
        const b = find(k);
        if (b) exec(b);
      }, SEQ_MS),
    };
    return true;
  }
  const b = find(key);
  if (!b) return false;
  exec(b);
  return true;
}
