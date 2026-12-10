import { describe, expect, it, vi } from 'vitest';
import { touches, Query } from '../src/lib/query.svelte';
import { chord } from '../src/lib/keys';

describe('query invalidation', () => {
  it('refetches file queries only for their own file', () => {
    expect(touches('file:task:t1', { seq: 1, kind: 'file', task: 't1' })).toBe(true);
    expect(touches('file:task:t1', { seq: 1, kind: 'file', task: 't2' })).toBe(false);
    expect(touches('file:task:t1', { seq: 1, kind: 'task', task: 't1' })).toBe(false);
    expect(touches('file:note:n1', { seq: 1, kind: 'file', note: 'n1' })).toBe(true);
  });
  it('refetches every list on writes, undo, and reconnect', () => {
    expect(touches('days:2026-12-09', { seq: 1, kind: 'task' })).toBe(true);
    expect(touches('file:task:t1', { seq: 0, kind: 'reconnect' })).toBe(true);
    expect(touches('backlog:true', { seq: 1, kind: 'undo' })).toBe(true);
  });
  it('keeps the newest response when loads race', async () => {
    const resolvers: ((v: number) => void)[] = [];
    const q = new Query(() => new Promise<number>((r) => resolvers.push(r)));
    const a = q.load();
    const b = q.load();
    resolvers[1](2);
    resolvers[0](1);
    await Promise.all([a, b]);
    expect(q.data).toBe(2);
  });
  it('records load errors and keeps the last data', async () => {
    const fetcher = vi.fn().mockResolvedValueOnce('ok').mockRejectedValueOnce(new Error('tk serve is offline'));
    const q = new Query<string>(fetcher);
    await q.load();
    await q.load();
    expect(q.data).toBe('ok');
    expect(q.error).toBe('tk serve is offline');
  });
});

describe('key chords', () => {
  const ev = (key: string, mods: Partial<KeyboardEvent> = {}) => ({ key, ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, ...mods }) as KeyboardEvent;
  it('writes keys the way the table does', () => {
    expect(chord(ev('c'))).toBe('c');
    expect(chord(ev('C', { shiftKey: true }))).toBe('Shift+C');
    expect(chord(ev('K', { ctrlKey: true, shiftKey: false }))).toBe('Ctrl+k');
    expect(chord(ev('!', { shiftKey: true }))).toBe('!');
    expect(chord(ev(' ', { shiftKey: true }))).toBe('Shift+ ');
    expect(chord(ev('ArrowUp', { ctrlKey: true }))).toBe('Ctrl+ArrowUp');
    expect(chord(ev('A', { ctrlKey: true, shiftKey: true }))).toBe('Ctrl+Shift+A');
  });
});
