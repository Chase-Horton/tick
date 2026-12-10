import { describe, expect, it, vi } from 'vitest';
import { ApiError, childrenOf, createApi, type StreamEvent } from '../src/lib/api';

function fake(status = 200, body: unknown = {}) {
  const calls: { url: string; method: string; body?: unknown }[] = [];
  const fetchImpl = vi.fn(async (url: string | URL | Request, init?: RequestInit) => {
    calls.push({ url: String(url), method: init?.method ?? 'GET', body: init?.body ? JSON.parse(String(init.body)) : undefined });
    return new Response(body === null ? '' : JSON.stringify(body), { status });
  });
  return { api: createApi(fetchImpl as unknown as typeof fetch, '/api'), calls };
}

describe('api client', () => {
  it('builds day range queries', async () => {
    const { api, calls } = fake(200, { today: '2026-12-09', now: '', threshold: 360, days: [] });
    await api.days('2026-12-08', '2026-12-14');
    expect(calls[0]).toEqual({ url: '/api/days?from=2026-12-08&to=2026-12-14', method: 'GET', body: undefined });
  });

  it('sends planned as a PATCH, and null to clear it', async () => {
    const { api, calls } = fake(200, {});
    await api.patch('b102', { planned: '2026-12-10' });
    await api.patch('b102', { planned: null });
    expect(calls.map((c) => [c.method, c.url, c.body])).toEqual([
      ['PATCH', '/api/tasks/b102', { planned: '2026-12-10' }],
      ['PATCH', '/api/tasks/b102', { planned: null }],
    ]);
  });

  it('writes the day order as a bare id list', async () => {
    const { api, calls } = fake(200, null);
    await api.setOrder('2026-12-09', ['a', 'b']);
    expect(calls[0]).toMatchObject({ method: 'PUT', url: '/api/days/2026-12-09/order', body: ['a', 'b'] });
  });

  it('sends cascade only when asked', async () => {
    const { api, calls } = fake(200, {});
    await api.done('t1');
    await api.done('t1', true);
    expect(calls.map((c) => c.body)).toEqual([{}, { cascade: true }]);
  });

  it('sends the file version with a save', async () => {
    const { api, calls } = fake(200, { version: '2' });
    const r = await api.saveTaskFile('t1', { text: '# x\n', version: '1' });
    expect(calls[0]).toMatchObject({ method: 'PUT', url: '/api/tasks/t1/file', body: { text: '# x\n', version: '1' } });
    expect(r.version).toBe('2');
  });

  it('turns a 409 with children into a picker list', async () => {
    const kids = [{ id: 'c1', title: 'Child' }];
    const { api } = fake(409, { error: 'pick a subtask', children: kids });
    const err = await api.start('p1').catch((e) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err.message).toBe('pick a subtask');
    expect(childrenOf(err)).toEqual(kids);
    expect(childrenOf(new Error('x'))).toBeNull();
  });

  it('keeps the file conflict body on a stale save', async () => {
    const { api } = fake(409, { error: 'file changed on disk', text: 'new', version: '9' });
    const err = await api.saveNoteFile('n1', { text: 'old', version: '1' }).catch((e) => e);
    expect(err.status).toBe(409);
    expect(err.body).toMatchObject({ text: 'new', version: '9' });
  });

  it('encodes search text', async () => {
    const { api, calls } = fake(200, { tasks: [], notes: [] });
    await api.search('a&b c');
    expect(calls[0].url).toBe('/api/search?q=a%26b+c');
  });

  it('parses the SSE stream across chunk boundaries', async () => {
    const chunks = [': hello\n\n', 'data: {"seq":1,"kind":"ta', 'sk","task":"t1"}\n\ndata: {"seq":2,"kind":"timer"}\n\n'];
    const fetchImpl = async () =>
      new Response(new ReadableStream({ start(c) { for (const x of chunks) c.enqueue(new TextEncoder().encode(x)); c.close(); } }), { status: 200 });
    const api = createApi(fetchImpl as unknown as typeof fetch);
    const got: StreamEvent[] = [];
    let opened = false;
    await api.stream((e) => got.push(e), () => (opened = true));
    expect(opened).toBe(true);
    expect(got).toEqual([{ seq: 1, kind: 'task', task: 't1' }, { seq: 2, kind: 'timer' }]);
  });

  it('rejects the stream when the server is down', async () => {
    const api = createApi((async () => new Response('', { status: 502 })) as unknown as typeof fetch);
    await expect(api.stream(() => {}, () => {})).rejects.toBeInstanceOf(ApiError);
  });
});
