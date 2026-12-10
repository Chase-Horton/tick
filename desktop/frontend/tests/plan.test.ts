import { describe, expect, it } from 'vitest';
import type { Task, Timer } from '../src/lib/api';
import { backlogGroups, dueChip, hm, long, nextWorkday, parseEstimate, projectStarts, reorder, timePill, workloadPill } from '../src/lib/plan';

const task = (p: Partial<Task>): Task => ({
  id: 'x', title: 'x', project: 'p', project_name: 'p', hue: 0, parent: null, parent_title: null, status: 'open', state: 'open',
  blocked_since: null, block_reason: null, priority: null, due: null, planned: null, tags: [], sequential: false, step: null,
  has_text: false, estimate: null, logged_today: 0, logged_total: 0, children: [], completed: null, az: null, ...p,
});

describe('durations', () => {
  it('formats', () => {
    expect(hm(4500)).toBe('1:15');
    expect(hm(59)).toBe('0:00');
    expect(long(22200)).toBe('6h 10m');
    expect(long(600)).toBe('10m');
  });
  it('parses estimates', () => {
    expect(parseEstimate('45m')).toBe(45);
    expect(parseEstimate('~1h30')).toBe(90);
    expect(parseEstimate('1:15')).toBe(75);
    expect(parseEstimate('2h')).toBe(120);
    expect(parseEstimate('soon')).toBeNull();
    expect(parseEstimate('')).toBeNull();
  });
});

describe('chips', () => {
  it('names due dates relative to today', () => {
    expect(dueChip('2026-12-08', '2026-12-09')).toEqual({ text: '1d late', tone: 'red' });
    expect(dueChip('2026-12-09', '2026-12-09')).toEqual({ text: 'today', tone: 'yellow' });
    expect(dueChip('2026-12-10', '2026-12-09')).toEqual({ text: 'tomorrow', tone: 'yellow' });
    expect(dueChip('2026-12-11', '2026-12-09').text).toBe('fri');
    expect(dueChip('2026-12-20', '2026-12-09')).toEqual({ text: 'in 11d', tone: 'dim' });
  });
  it('shows logged / estimate, logged alone, or nothing', () => {
    expect(timePill(1200, 60)).toBe('0:20 / 1:00');
    expect(timePill(1200, null)).toBe('0:20');
    expect(timePill(0, null)).toBe('');
  });
});

describe('projected starts', () => {
  const now = new Date('2026-12-09T10:00:00');
  it('stacks remaining estimates from now, skipping red and waiting', () => {
    const list = [
      task({ id: 'a', estimate: 30 }),
      task({ id: 'b', state: 'red' }),
      task({ id: 'c', estimate: 60, logged_total: 1800 }),
      task({ id: 'd', state: 'waiting', estimate: 30 }),
      task({ id: 'e' }),
    ];
    const s = projectStarts(list, now, null);
    expect([...s.keys()]).toEqual(['a', 'c', 'e']);
    expect(s.get('c')!.toTimeString().slice(0, 5)).toBe('10:30');
    expect(s.get('e')!.toTimeString().slice(0, 5)).toBe('11:00');
  });
  it('starts after the running task finishes its estimate', () => {
    const running = task({ id: 'r', state: 'running', estimate: 60, logged_total: 2400 });
    const timer: Timer = { task: running, started: '' };
    const s = projectStarts([running, task({ id: 'a' })], now, timer);
    expect(s.has('r')).toBe(false);
    expect(s.get('a')!.toTimeString().slice(0, 5)).toBe('10:20');
  });
});

describe('workload pill', () => {
  const day = (logged: number, estimate: number, remaining = 0) => ({ workload: { logged, estimate, remaining } });
  it('colours by the threshold', () => {
    expect(workloadPill(day(0, 3 * 3600), 360, 'logged').load).toBe('ok');
    expect(workloadPill(day(0, 5.5 * 3600), 360, 'logged').load).toBe('near');
    expect(workloadPill(day(0, 7 * 3600), 360, 'logged').load).toBe('over');
  });
  it('cycles to remaining, and shows logged only without estimates', () => {
    expect(workloadPill(day(1800, 3600, 1800), 360, 'logged').text).toBe('0:30 / 1:00');
    expect(workloadPill(day(1800, 3600, 1800), 360, 'remaining').text).toBe('0:30 left');
    expect(workloadPill(day(1800, 0), 360, 'logged').text).toBe('0:30');
  });
});

describe('lists', () => {
  it('groups the backlog by due date, keeping urgency order', () => {
    const g = backlogGroups(
      [task({ id: '1', due: '2026-12-01' }), task({ id: '2' }), task({ id: '3', due: '2026-12-12' }), task({ id: '4', due: '2027-01-30' }), task({ id: '5', due: '2026-12-10' })],
      '2026-12-09',
    );
    expect(g.map((x) => [x.name, x.tasks.map((t) => t.id)])).toEqual([
      ['Overdue', ['1']],
      ['Due this week', ['3', '5']],
      ['Due later', ['4']],
      ['No due date', ['2']],
    ]);
  });
  it('reorders by index in the list without the moved id', () => {
    expect(reorder(['a', 'b', 'c', 'd'], 'a', 2)).toEqual(['b', 'c', 'a', 'd']);
    expect(reorder(['a', 'b', 'c'], 'x', 0)).toEqual(['x', 'a', 'b', 'c']);
    expect(reorder(['a', 'b'], 'b', 99)).toEqual(['a', 'b']);
  });
  it('skips weekends for the next workday', () => {
    expect(nextWorkday('2026-12-11')).toBe('2026-12-14'); // Fri -> Mon
    expect(nextWorkday('2026-12-09')).toBe('2026-12-10');
  });
});
