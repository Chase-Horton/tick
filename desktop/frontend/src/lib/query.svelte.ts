// A small query cache. Each mounted view registers its queries; a stream event
// refetches the queries it touches. Data stays on screen while a refetch runs.
import type { StreamEvent } from './api';

export class Query<T> {
  data = $state<T | undefined>(undefined);
  error = $state<string | null>(null);
  /** Date.now() when data last arrived, for live timer ticks. */
  at = $state(0);
  key = '';
  #gen = 0;

  constructor(public fetcher: () => Promise<T>) {}

  async load(): Promise<void> {
    const gen = ++this.#gen;
    try {
      const d = await this.fetcher();
      if (gen !== this.#gen) return;
      this.data = d;
      this.error = null;
      this.at = Date.now();
    } catch (e) {
      if (gen === this.#gen) this.error = e instanceof Error ? e.message : String(e);
    }
  }
}

const live = new Set<Query<unknown>>();

/** Whether an event can change a query's result. File queries reload only for their own file. */
export function touches(key: string, ev: StreamEvent): boolean {
  if (ev.kind === 'reset' || ev.kind === 'undo' || ev.kind === 'reconnect') return true;
  if (key.startsWith('file:')) return ev.kind === 'file' && (key === `file:task:${ev.task}` || key === `file:note:${ev.note}`);
  if (ev.kind === 'ui') return key.startsWith('ui:') || key.startsWith('days');
  return true;
}

/** Registers a query for the lifetime of the calling component. Call during component init. */
export function useQuery<T>(key: () => string, fetcher: () => Promise<T>): Query<T> {
  const q = new Query<T>(fetcher);
  $effect(() => {
    q.key = key();
    q.fetcher = fetcher;
    q.load();
    live.add(q as Query<unknown>);
    return () => live.delete(q as Query<unknown>);
  });
  return q;
}

let pending: StreamEvent[] = [];
let timer: ReturnType<typeof setTimeout> | null = null;
let holdUntil = 0;

/** Delays refetches, so a finishing animation plays before its row moves. */
export function hold(ms: number) {
  holdUntil = Math.max(holdUntil, Date.now() + ms);
}

/** Queues a refetch of every live query the events touch. Bursts collapse into one pass. */
export function invalidate(ev: StreamEvent = { seq: 0, kind: 'reconnect' }) {
  pending.push(ev);
  if (timer) return;
  const run = () => {
    const wait = holdUntil - Date.now();
    if (wait > 0) {
      timer = setTimeout(run, wait);
      return;
    }
    timer = null;
    const evs = pending;
    pending = [];
    for (const q of live) if (evs.some((e) => touches(q.key, e))) q.load();
  };
  timer = setTimeout(run, 30);
}

export const liveQueries = () => [...live].map((q) => q.key);
