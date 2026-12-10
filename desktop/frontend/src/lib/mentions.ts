// Task mentions. A file stores `^<id>`. The editor shows a token instead:
// S + status glyph + nbsp + title + E, where S and E are invisible separators.
// Ids live in a side list in token order, so no id is ever on screen or in the DOM text.
import type { State } from './api';

export const S = '⁣';
export const E = '⁤';
export const GLYPH: Record<string, string> = { open: '○', running: '▶', done: '●', cancelled: '×', blocked: '!', red: '!', waiting: '⧗' };

const RAW = /\^([0-9a-z]{4})\b/g;
const TOKEN = new RegExp(`${S}[^${S}${E}\\n]*${E}`, 'g');

export function mentionIds(raw: string): string[] {
  return [...raw.matchAll(RAW)].map((m) => m[1]);
}

export function toDisplay(raw: string, titles: Record<string, { title: string; state: State }>): { text: string; ids: string[] } {
  const ids: string[] = [];
  const text = raw.replace(RAW, (_, id: string) => {
    ids.push(id);
    const t = titles[id];
    return `${S}${GLYPH[t?.state ?? 'open']} ${t?.title ?? 'missing task'}${E}`;
  });
  return { text, ids };
}

export function toRaw(text: string, ids: string[]): string {
  let i = 0;
  return clean(text).replace(TOKEN, () => (ids[i] !== undefined ? `^${ids[i++]}` : ''));
}

/** Drops stray separators left by a partial edit of a token. */
function clean(text: string): string {
  const keep: string[] = [];
  let last = 0;
  for (const m of text.matchAll(TOKEN)) {
    keep.push(text.slice(last, m.index).replaceAll(S, '').replaceAll(E, ''), m[0]);
    last = m.index! + m[0].length;
  }
  keep.push(text.slice(last).replaceAll(S, '').replaceAll(E, ''));
  return keep.join('');
}

const tokens = (text: string) => [...text.matchAll(TOKEN)].map((m) => m[0]);

/** After an edit, keeps the ids of the tokens that survived, in order. */
export function retarget(prev: string, next: string, ids: string[]): string[] {
  const before = tokens(prev);
  const after = tokens(next);
  if (before.length === after.length) return ids;
  const out: string[] = [];
  let j = 0;
  for (const tok of after) {
    while (j < before.length && before[j] !== tok) j++;
    if (j < before.length) out.push(ids[j++]);
  }
  return out;
}

export type Part = { kind: 'text' | 'marker' | 'heading'; text: string } | { kind: 'mention'; text: string; id: string };

/** Splits one display line into styled parts: dim markdown markers, headings, and mention chips. */
export function splitLine(line: string, ids: string[], text: string, lineIndex: number): Part[] {
  const offset = text.split('\n').slice(0, lineIndex).join('\n').split(S).length - 1;
  const parts: Part[] = [];
  const lead = line.match(/^(\s*(?:#{1,6} |[-*+] \[[ xX]\] |[-*+] |\d+\. |> ))/);
  let rest = line;
  if (lead) {
    parts.push({ kind: 'marker', text: lead[1] });
    rest = line.slice(lead[1].length);
  }
  const heading = /^#{1,6} $/.test(lead?.[1] ?? '');
  let n = offset;
  let last = 0;
  for (const m of rest.matchAll(TOKEN)) {
    if (m.index! > last) parts.push({ kind: heading ? 'heading' : 'text', text: rest.slice(last, m.index) });
    parts.push({ kind: 'mention', text: m[0], id: ids[n++] ?? '' });
    last = m.index! + m[0].length;
  }
  if (last < rest.length) parts.push({ kind: heading ? 'heading' : 'text', text: rest.slice(last) });
  return parts;
}
