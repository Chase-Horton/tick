import { expect, type Page } from '@playwright/test';

export const API = 'http://127.0.0.1:7979';
export const TODAY = '2026-12-09';
const AUTH = { Authorization: 'Bearer dev-token' };

export interface Logged {
  method: string;
  path: string;
  body?: unknown;
}

export async function reset() {
  await fetch(`${API}/__reset`, { method: 'POST' });
}

/** Every request the app sent since the last reset, writes only. */
export async function writes(): Promise<Logged[]> {
  const all: Logged[] = await (await fetch(`${API}/__log`)).json();
  return all.filter((r) => r.method !== 'GET');
}

export async function expectWrite(match: Partial<Logged>, body?: Record<string, unknown> | unknown[]) {
  await expect
    .poll(async () => {
      const ws = await writes();
      return ws.some((w) => w.method === match.method && w.path === match.path && (body === undefined || JSON.stringify(w.body) === JSON.stringify(body) || (typeof body === 'object' && !Array.isArray(body) && w.body !== null && typeof w.body === 'object' && Object.entries(body).every(([k, v]) => JSON.stringify((w.body as Record<string, unknown>)[k]) === JSON.stringify(v)))));
    }, { message: `expected ${match.method} ${match.path} ${body ? JSON.stringify(body) : ''}` })
    .toBe(true);
}

/** Every id the store knows: tasks, projects, notes. */
export async function allIds(): Promise<string[]> {
  const get = async (p: string) => (await fetch(API + p, { headers: AUTH })).json();
  const projects: { id: string }[] = await get('/projects');
  const ids = new Set(projects.map((p) => p.id));
  for (const p of projects) for (const t of (await get(`/projects/${p.id}/tree?done=1`)).tasks) ids.add(t.id);
  for (const n of await get('/notes')) ids.add(n.id);
  return [...ids];
}

/** Fails if any id shows in the page's text, or in a title, label, placeholder, or field value. */
export async function expectNoIds(page: Page, ids: string[], where: string) {
  const text: string = await page.evaluate(() => {
    const parts = [document.body.innerText];
    for (const el of document.querySelectorAll('*')) {
      for (const a of ['title', 'aria-label', 'placeholder', 'alt']) {
        const v = el.getAttribute(a);
        if (v) parts.push(v);
      }
      if (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement) parts.push(el.value);
    }
    return parts.join('\n');
  });
  const found = ids.filter((id) => new RegExp(`(^|[^0-9a-z])${id}([^0-9a-z]|$)`, 'i').test(text));
  expect(found, `task ids visible on ${where}`).toEqual([]);
}

export async function open(page: Page, query = '') {
  await page.goto('/' + query);
  await expect(page.getByText('Wireframes').first()).toBeVisible();
}

/** Drags with real pointer moves, so the app's pointer-driven drag runs. */
export async function drag(page: Page, from: { x: number; y: number }, to: { x: number; y: number }, opts: { alt?: boolean } = {}) {
  await page.mouse.move(from.x, from.y);
  await page.mouse.down();
  for (let i = 1; i <= 12; i++) await page.mouse.move(from.x + ((to.x - from.x) * i) / 12, from.y + ((to.y - from.y) * i) / 12);
  if (opts.alt) await page.keyboard.down('Alt');
  await page.mouse.move(to.x, to.y + 1);
  await page.waitForTimeout(80);
  await page.mouse.up();
  if (opts.alt) await page.keyboard.up('Alt');
}

export async function center(page: Page, selector: string) {
  const b = await page.locator(selector).first().boundingBox();
  if (!b) throw new Error('no box for ' + selector);
  return { x: b.x + b.width / 2, y: b.y + b.height / 2 };
}
