// App state and every user action. Views read state here and call actions;
// actions call the API, report errors as toasts, and refetch.
import { api, ApiError, childrenOf, type ISODate, type Project, type Task, type TaskId, type TaskPatch, type Timer, type StreamEvent } from './api';
import { Query, invalidate, hold } from './query.svelte';
import { addDays, nextWorkday, parseEstimate, reorder, toDate } from './plan';

export type View = 'today' | 'board' | 'projects' | 'time' | 'notes' | 'focus' | 'plan' | 'shutdown' | 'backlog';
export type Panel = 'timeline' | 'backlog' | 'projects' | 'search';
export type Theme = 'light' | 'dark';

export interface Toast {
  id: number;
  text: string;
  tone?: 'error' | 'warn';
  action?: { label: string; run: () => void };
}

export type Dialog =
  | { kind: 'prompt'; title: string; value: string; placeholder?: string; hint?: string; resolve: (v: string | null) => void }
  | { kind: 'choose'; title: string; options: { label: string; value: string; hint?: string; hue?: number }[]; resolve: (v: string | null) => void }
  | { kind: 'confirm'; title: string; body?: string; ok: string; resolve: (v: boolean) => void };

/** Wails injects window.runtime; the browser build has none. */
interface WailsRuntime {
  EventsOn(name: string, cb: (...a: unknown[]) => void): () => void;
  EventsEmit(name: string, ...a: unknown[]): void;
  WindowShow?(): void;
  BrowserOpenURL?(url: string): void;
}
export const wails = (globalThis as unknown as { runtime?: WailsRuntime }).runtime;

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

class App {
  view = $state<View>('today');
  back: View = 'today';
  /** The focused day: Today's date, the Board's highlighted column, the Timeline's day. */
  date = $state<ISODate>(toDate(new Date()));
  today = $state<ISODate>(toDate(new Date()));
  selected = $state<TaskId | null>(null);
  hovered: TaskId | null = null;
  /** Visible tasks in screen order, published by the current view for keyboard moves. */
  order = $state<Task[]>([]);
  detail = $state<TaskId | null>(null);
  detailWide = $state(false);
  focusTask = $state<TaskId | null>(null);
  note = $state<string | null>(null);
  search = $state('');
  panel = $state<Panel | null>('timeline');
  navHidden = $state(false);
  theme = $state<Theme>('dark');
  online = $state(true);
  toasts = $state<Toast[]>([]);
  dialog = $state<Dialog | null>(null);
  palette = $state(false);
  help = $state(false);
  quickAdd = $state(false);
  filter = $state<{ project?: string; tag?: string }>({});
  filterOpen = $state(false);
  fading = $state<Set<TaskId>>(new Set());
  pillMode = $state<'logged' | 'remaining'>('logged');
  focusOnStart = $state(true);
  closing = $state<number | null>(null); // shutdown total, shown full-window
  /** Server clock minus local clock, so projections use the server's time. */
  skew = 0;
  now = $state(new Date());

  timer = new Query<Timer | null>(() => api.timer());
  projects = new Query<Project[]>(() => api.projects());
  threshold = $state(360);

  constructor() {
    setInterval(() => (this.now = new Date(Date.now() + this.skew)), 1000);
  }

  clock(): Date {
    return new Date(Date.now() + this.skew);
  }

  #synced = false;
  syncClock(serverNow: string, today: ISODate) {
    this.skew = new Date(serverNow).getTime() - Date.now();
    // The first answer from the server sets the focused day, so its clock wins over this machine's.
    if (!this.#synced) {
      this.#synced = true;
      if (this.date === toDate(new Date())) this.date = today;
    }
    this.today = today;
    this.now = this.clock();
  }

  /** Seconds to add to a running task's logged time since its data arrived. */
  tick(t: Task, base: number, at: number): number {
    if (t.state !== 'running' || !at) return base;
    return base + Math.max(0, Math.floor((this.now.getTime() - this.skew - at) / 1000));
  }

  project(id: string): Project | undefined {
    return this.projects.data?.find((p) => p.id === id);
  }

  go(v: View) {
    if (v !== this.view && !['focus', 'plan', 'shutdown'].includes(this.view)) this.back = this.view;
    this.view = v;
    this.detail = null;
  }

  leave() {
    this.view = this.back;
  }

  /** Every task drawn on screen, so a selection in a panel still resolves. */
  known = new Map<TaskId, Task>();

  find(id: TaskId | null): Task | undefined {
    return id ? (this.order.find((t) => t.id === id) ?? this.known.get(id)) : undefined;
  }

  /** The task a letter key acts on: the selection, else the hovered task. */
  target(): Task | undefined {
    return this.find(this.selected) ?? this.find(this.hovered);
  }

  select(id: TaskId | null) {
    this.selected = id;
  }

  // ---- feedback

  #toastId = 0;
  toast(text: string, opts: Omit<Toast, 'id' | 'text'> = {}) {
    const t = { id: ++this.#toastId, text, ...opts };
    this.toasts = [...this.toasts.slice(-2), t];
    setTimeout(() => (this.toasts = this.toasts.filter((x) => x !== t && x.id !== t.id)), opts.action ? 6000 : 3500);
  }

  fail(e: unknown) {
    const msg = e instanceof ApiError ? e.message : e instanceof Error ? e.message : String(e);
    this.toast(msg.charAt(0).toUpperCase() + msg.slice(1), { tone: 'error' });
  }

  prompt(title: string, value = '', placeholder = '', hint = ''): Promise<string | null> {
    return new Promise((resolve) => (this.dialog = { kind: 'prompt', title, value, placeholder, hint, resolve: (v) => { this.dialog = null; resolve(v); } }));
  }

  choose(title: string, options: { label: string; value: string; hint?: string; hue?: number }[]): Promise<string | null> {
    return new Promise((resolve) => (this.dialog = { kind: 'choose', title, options, resolve: (v) => { this.dialog = null; resolve(v); } }));
  }

  confirm(title: string, ok: string, body = ''): Promise<boolean> {
    return new Promise((resolve) => (this.dialog = { kind: 'confirm', title, ok, body, resolve: (v) => { this.dialog = null; resolve(v); } }));
  }

  /** Runs a write, then refetches. Errors become toasts. */
  async write<T>(fn: () => Promise<T>): Promise<T | undefined> {
    if (!this.online) {
      this.toast('tk serve is offline. Changes are paused until it is back.', { tone: 'error' });
      return undefined;
    }
    try {
      const out = await fn();
      this.refresh();
      return out;
    } catch (e) {
      this.fail(e);
      return undefined;
    }
  }

  refresh() {
    invalidate({ seq: 0, kind: 'local' });
    this.timer.load();
    this.projects.load();
  }

  // ---- task actions

  async complete(t: Task) {
    if (t.state === 'done' || t.state === 'cancelled') return this.write(() => api.reopen(t.id));
    this.fading = new Set([...this.fading, t.id]);
    hold(320);
    try {
      await Promise.all([api.done(t.id), sleep(300)]);
    } catch (e) {
      const kids = childrenOf(e);
      if (!kids) {
        this.fail(e);
      } else if (await this.confirm(`Complete ${kids.length} open subtask${kids.length > 1 ? 's' : ''} too?`, 'Complete all', `"${t.title}" has open subtasks.`)) {
        await this.write(() => api.done(t.id, true));
      }
    } finally {
      this.fading = new Set([...this.fading].filter((x) => x !== t.id));
    }
    if (this.focusTask === t.id && this.view === 'focus') this.focusNext(1, true);
    this.refresh();
  }

  async toggleTimer(t?: Task) {
    const running = this.timer.data;
    if (running && (!t || t.id === running.task.id || t.children.includes(running.task.id))) {
      return this.write(() => api.stop());
    }
    if (!t) return;
    await this.startTask(t);
  }

  async startTask(t: Task) {
    try {
      const r = await api.start(t.id);
      if (r.warning) this.toast(r.warning, { tone: 'warn' });
      this.refresh();
      if (this.focusOnStart && this.view !== 'focus' && this.view !== 'plan' && this.view !== 'shutdown') this.openFocus(r.task.id);
      else if (this.view === 'focus') this.focusTask = r.task.id;
    } catch (e) {
      const kids = childrenOf(e);
      if (!kids) return this.fail(e);
      const pick = await this.choose(`Start which part of "${t.title}"?`, kids.map((k) => ({ label: k.title, value: k.id })));
      const child = kids.find((k) => k.id === pick);
      if (child) await this.startTask(child);
    }
  }

  async plan(t: Task, date: ISODate | null, index?: number, dayIds?: TaskId[]) {
    if (t.state === 'waiting' && date) this.toast('This step waits on an earlier one.', { tone: 'warn' });
    await this.write(async () => {
      if (t.planned !== date) await api.patch(t.id, { planned: date });
      if (date && dayIds) await api.setOrder(date, reorder(dayIds, t.id, index ?? dayIds.length));
    });
  }

  async reorderDay(date: ISODate, ids: TaskId[], id: TaskId, index: number) {
    await this.write(() => api.setOrder(date, reorder(ids, id, index)));
  }

  async makeChild(t: Task, parent: Task) {
    if (t.id === parent.id) return;
    await this.write(() => api.move(t.id, { parent: parent.id }));
    this.toast(`"${t.title}" is now a subtask of "${parent.title}".`, { action: { label: 'Undo', run: () => this.undo() } });
  }

  async block(t: Task) {
    if (t.status === 'blocked') return this.write(() => api.unblock(t.id));
    const reason = await this.prompt(`Block "${t.title}"`, '', 'What are you waiting on?');
    if (reason === null) return;
    await this.write(() => api.block(t.id, reason));
  }

  async remove(t: Task) {
    const ok = await this.write(() => api.remove(t.id).then(() => true));
    if (ok) this.toast(`Deleted "${t.title}".`, { action: { label: 'Undo', run: () => this.undo() } });
    if (this.detail === t.id) this.detail = null;
  }

  async undo() {
    try {
      await api.undo();
      this.refresh();
      this.toast('Undone.');
    } catch (e) {
      this.fail(e);
    }
  }

  async patch(t: Task, p: TaskPatch) {
    await this.write(() => api.patch(t.id, p));
  }

  async askEstimate(t: Task) {
    const v = await this.prompt(`Estimate for "${t.title}"`, t.estimate ? `${t.estimate}m` : '', '45m, 1h30, 2h', 'Leave empty to clear.');
    if (v === null) return;
    const min = parseEstimate(v);
    if (v.trim() && min === null) return this.toast('That is not a duration. Try 45m or 1h30.', { tone: 'error' });
    await this.patch(t, { estimate: min });
  }

  async askPriority(t: Task) {
    const v = await this.choose('Priority', [
      { label: 'High', value: 'h', hint: '!h' },
      { label: 'Medium', value: 'm', hint: '!m' },
      { label: 'Low', value: 'l', hint: '!l' },
      { label: 'None', value: '' },
    ]);
    if (v !== null) await this.patch(t, { priority: (v || null) as Task['priority'] });
  }

  async askDate(t: Task, field: 'planned' | 'due') {
    const v = await this.prompt(field === 'planned' ? `Plan "${t.title}" for` : `"${t.title}" is due`, t[field] ?? '', 'today, tomorrow, fri, +3d, 2026-12-24', 'Leave empty to clear.');
    if (v === null) return;
    await this.patch(t, { [field]: v.trim() || null });
  }

  async askTags(t: Task) {
    const v = await this.prompt(`Tags for "${t.title}"`, t.tags.join(' '), 'backend data', 'Separate tags with spaces.');
    if (v !== null) await this.patch(t, { tags: v.split(/[\s,#]+/).filter(Boolean) });
  }

  async askProject(t: Task) {
    const v = await this.choose(`Move "${t.title}" to`, (this.projects.data ?? []).map((p) => ({ label: p.name, value: p.id, hue: p.hue })));
    if (v) await this.write(() => api.move(t.id, { project: v, parent: null }));
  }

  async rename(t: Task) {
    const v = await this.prompt('Rename', t.title);
    if (v?.trim()) await this.patch(t, { title: v.trim() });
  }

  async addSubtask(t: Task) {
    const v = await this.prompt(`Add a subtask to "${t.title}"`, '', 'Title, with !h due:fri ~30m #tag');
    if (v?.trim()) await this.write(() => api.create({ text: v, parent: t.id }));
  }

  async toggleSequence(t: Task) {
    if (!t.children.length) return this.toast('Only a task with subtasks has an order.');
    await this.patch(t, { sequential: !t.sequential });
  }

  /** Opens a linked task's Azure Boards card in the default browser. */
  openCard(t: Task) {
    if (!t.az) return;
    if (wails?.BrowserOpenURL) wails.BrowserOpenURL(t.az.url);
    else window.open(t.az.url, '_blank', 'noopener');
  }

  async openInEditor(t: Task) {
    await this.write(() => api.openInEditor(t.id));
    this.toast('Opened in nvim.');
  }

  planToday(t: Task) {
    return this.plan(t, this.today);
  }

  pushNextWorkday(t: Task) {
    return this.plan(t, nextWorkday(t.planned && t.planned > this.today ? t.planned : this.today));
  }

  toBacklog(t: Task) {
    return this.plan(t, null);
  }

  // ---- navigation

  openDetail(t: Task | TaskId) {
    this.detail = typeof t === 'string' ? t : t.id;
  }

  openFocus(id?: TaskId) {
    const t = id ?? this.target()?.id ?? this.timer.data?.task.id;
    if (!t) return this.toast('Select a task to focus on.');
    this.focusTask = t;
    this.go('focus');
  }

  /** Moves Focus to the next open task in today's order. */
  focusNext(dir: 1 | -1, skipDone = false) {
    const list = this.order.filter((t) => !skipDone || (t.state !== 'done' && !this.fading.has(t.id)));
    const i = this.order.findIndex((t) => t.id === this.focusTask);
    const cur = list.findIndex((t) => t.id === this.focusTask);
    const next = cur >= 0 ? list[cur + dir] : list.find((_, j) => j >= i) ?? list[0];
    if (next) this.focusTask = next.id;
  }

  moveDate(n: number) {
    this.date = addDays(this.date, n);
  }

  setTheme(t: Theme, save = true) {
    this.theme = t;
    document.documentElement.dataset.theme = t;
    if (save) api.setUI('theme', t).catch(() => {});
  }

  // ---- stream

  connect() {
    const onEvent = (e: StreamEvent) => {
      invalidate(e);
      if (e.kind !== 'file') {
        this.timer.load();
        this.projects.load();
      }
    };
    const setOnline = (v: boolean) => {
      if (v && !this.online) this.refreshAll();
      this.online = v;
    };
    if (wails) {
      wails.EventsOn('tk:event', (e) => onEvent(e as StreamEvent));
      wails.EventsOn('tk:online', (v) => setOnline(Boolean(v)));
      wails.EventsOn('tk:timer-toggle', () => this.toggleTimer(this.target() ?? this.timer.data?.task));
      wails.EventsOn('tk:quick-add', () => (this.quickAdd = true));
      wails.EventsOn('tk:open', (id) => typeof id === 'string' && this.openFocus(id));
      return;
    }
    const loop = async () => {
      for (;;) {
        try {
          await api.stream(onEvent, () => setOnline(true));
        } catch {
          /* fall through to offline */
        }
        setOnline(false);
        await sleep(2000);
      }
    };
    loop();
  }

  refreshAll() {
    invalidate({ seq: 0, kind: 'reconnect' });
    this.timer.load();
    this.projects.load();
  }
}

export const app = new App();
