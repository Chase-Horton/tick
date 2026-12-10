// Pure display rules: durations, dates, chips, projections, workload, backlog groups.
import type { Day, ISODate, Task, Timer } from './api';

const pad = (n: number) => String(n).padStart(2, '0');

/** 4500 -> "1:15". Seconds in, h:mm out. */
export function hm(sec: number): string {
  const m = Math.floor(Math.max(0, sec) / 60);
  return `${Math.floor(m / 60)}:${pad(m % 60)}`;
}

/** 4517 -> "1:15:17". */
export function hms(sec: number): string {
  const s = Math.max(0, Math.floor(sec));
  return `${Math.floor(s / 3600)}:${pad(Math.floor(s / 60) % 60)}:${pad(s % 60)}`;
}

/** 22200 -> "6h 10m". */
export function long(sec: number): string {
  const m = Math.floor(Math.max(0, sec) / 60);
  const h = Math.floor(m / 60);
  return h ? `${h}h ${pad(m % 60)}m` : `${m}m`;
}

export function toDate(d: Date): ISODate {
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

export function parseDate(d: ISODate): Date {
  const [y, m, day] = d.split('-').map(Number);
  return new Date(y, m - 1, day);
}

export function addDays(d: ISODate, n: number): ISODate {
  const x = parseDate(d);
  x.setDate(x.getDate() + n);
  return toDate(x);
}

export function daysBetween(a: ISODate, b: ISODate): number {
  return Math.round((parseDate(b).getTime() - parseDate(a).getTime()) / 86400000);
}

/** The next weekday after d, skipping Saturday and Sunday. */
export function nextWorkday(d: ISODate): ISODate {
  let x = addDays(d, 1);
  while ([0, 6].includes(parseDate(x).getDay())) x = addDays(x, 1);
  return x;
}

const DAY_NAMES = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];

export const dayName = (d: ISODate) => DAY_NAMES[parseDate(d).getDay()];
export const shortDay = (d: ISODate) => dayName(d).slice(0, 3);
export const monthDay = (d: ISODate) => `${MONTHS[parseDate(d).getMonth()]} ${parseDate(d).getDate()}`;
export const shortMonthDay = (d: ISODate) => `${MONTHS[parseDate(d).getMonth()].slice(0, 3)} ${parseDate(d).getDate()}`;

/** 10:05 style clock time from an RFC3339 string or Date. */
export function clock(t: string | Date): string {
  const d = typeof t === 'string' ? new Date(t) : t;
  return `${d.getHours()}:${pad(d.getMinutes())}`;
}

export type Tone = 'red' | 'yellow' | 'dim';

/** Relative due text and its colour, per DESIGN.md "Due chips". */
export function dueChip(due: ISODate, today: ISODate): { text: string; tone: Tone } {
  const n = daysBetween(today, due);
  if (n < 0) return { text: `${-n}d late`, tone: 'red' };
  if (n === 0) return { text: 'today', tone: 'yellow' };
  if (n === 1) return { text: 'tomorrow', tone: 'yellow' };
  if (n < 7) return { text: shortDay(due).toLowerCase(), tone: 'dim' };
  return { text: `in ${n}d`, tone: 'dim' };
}

export function blockedFor(t: Task, today: ISODate): string {
  if (!t.blocked_since) return 'blocked';
  return `blocked ${Math.max(0, daysBetween(t.blocked_since, today))}d`;
}

export const isRed = (t: Task) => t.state === 'red' || t.state === 'blocked';
export const isDone = (t: Task) => t.state === 'done' || t.state === 'cancelled';

/** The time pill text: "logged / estimate", only logged without an estimate, empty when both are zero. */
export function timePill(loggedSec: number, estimateMin: number | null): string {
  if (!estimateMin) return loggedSec > 0 ? hm(loggedSec) : '';
  return `${hm(loggedSec)} / ${hm(estimateMin * 60)}`;
}

/**
 * Projected start times for the open tasks of a day, in list order.
 * Starts at now, or at the end of the running task's remaining estimate,
 * then adds each task's remaining estimate. Red and waiting tasks get no slot.
 */
export function projectStarts(tasks: Task[], now: Date, timer: Timer | null): Map<string, Date> {
  const out = new Map<string, Date>();
  let at = now.getTime();
  const remaining = (t: Task) => Math.max(0, (t.estimate ?? 0) * 60 - t.logged_total) * 1000;
  if (timer) at += remaining(timer.task);
  for (const t of tasks) {
    if (t.state === 'running' || isRed(t) || t.state === 'waiting' || isDone(t)) continue;
    out.set(t.id, new Date(at));
    at += remaining(t);
  }
  return out;
}

export type PillMode = 'logged' | 'remaining';
export type Load = 'ok' | 'near' | 'over';

/** Workload pill per DESIGN.md: logged/estimate or estimate remaining, yellow at 90% of the threshold, red above it. */
export function workloadPill(day: Pick<Day, 'workload'>, thresholdMin: number, mode: PillMode): { text: string; load: Load } {
  const { logged, estimate, remaining } = day.workload;
  const limit = thresholdMin * 60;
  const load: Load = estimate > limit ? 'over' : estimate >= 0.9 * limit ? 'near' : 'ok';
  if (!estimate) return { text: logged ? hm(logged) : '', load: 'ok' };
  if (mode === 'remaining') return { text: `${hm(remaining)} left`, load };
  return { text: `${hm(logged)} / ${hm(estimate)}`, load };
}

export function progress(day: Pick<Day, 'tasks' | 'done'>): number {
  const total = day.tasks.length + day.done.length;
  return total ? day.done.length / total : 0;
}

export type BacklogGroup = 'Overdue' | 'Due this week' | 'Due later' | 'No due date';

/** Groups backlog rows by due date, keeping the server's urgency order inside each group. */
export function backlogGroups(tasks: Task[], today: ISODate): { name: BacklogGroup; tasks: Task[] }[] {
  const order: BacklogGroup[] = ['Overdue', 'Due this week', 'Due later', 'No due date'];
  const groups = new Map<BacklogGroup, Task[]>(order.map((g) => [g, []]));
  for (const t of tasks) {
    const g: BacklogGroup = !t.due ? 'No due date' : t.due < today ? 'Overdue' : daysBetween(today, t.due) < 7 ? 'Due this week' : 'Due later';
    groups.get(g)!.push(t);
  }
  return order.map((name) => ({ name, tasks: groups.get(name)! })).filter((g) => g.tasks.length);
}

/** Moves an id inside a list to index `to`, counted in the list without the id. */
export function reorder(ids: string[], id: string, to: number): string[] {
  const rest = ids.filter((x) => x !== id);
  rest.splice(Math.max(0, Math.min(to, rest.length)), 0, id);
  return rest;
}

/** Parses "45m", "1h", "1h30", "1:30", "90" into minutes. */
export function parseEstimate(s: string): number | null {
  const v = s.trim().toLowerCase().replace(/^~/, '');
  if (!v) return null;
  let m = v.match(/^(\d+):(\d{1,2})$/);
  if (m) return +m[1] * 60 + +m[2];
  m = v.match(/^(?:(\d+)h)?\s*(?:(\d+)m?)?$/);
  if (m && (m[1] || m[2])) return (+(m[1] ?? 0)) * 60 + +(m[2] ?? 0);
  return null;
}
