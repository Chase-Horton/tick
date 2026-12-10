import { describe, expect, it } from 'vitest';
import { E, S, retarget, splitLine, toDisplay, toRaw } from '../src/lib/mentions';

const titles = { b102: { title: 'API endpoints', state: 'red' as const }, a200: { title: 'Fix token', state: 'open' as const } };

describe('mentions', () => {
  it('round-trips raw text through the display form without showing ids', () => {
    const raw = 'Waiting on ^b102 and ^a200.\n';
    const d = toDisplay(raw, titles);
    expect(d.text).not.toContain('b102');
    expect(d.text).toContain('API endpoints');
    expect(d.ids).toEqual(['b102', 'a200']);
    expect(toRaw(d.text, d.ids)).toBe(raw);
  });

  it('drops the id of a deleted chip and keeps the rest in order', () => {
    const d = toDisplay('^b102 x ^a200', titles);
    const cut = d.text.slice(d.text.indexOf(E) + 1);
    const ids = retarget(d.text, cut, d.ids);
    expect(ids).toEqual(['a200']);
    expect(toRaw(cut, ids)).toBe(' x ^a200');
  });

  it('strips stray separators from a half-deleted chip', () => {
    const d = toDisplay('a ^b102 b', titles);
    const broken = d.text.replace(E, '');
    expect(toRaw(broken, retarget(d.text, broken, d.ids))).not.toMatch(new RegExp(`[${S}${E}]`));
  });

  it('marks markdown markers and chips per line', () => {
    const d = toDisplay('- [ ] ping ^a200', titles);
    const parts = splitLine(d.text, d.ids, d.text, 0);
    expect(parts[0]).toEqual({ kind: 'marker', text: '- [ ] ' });
    expect(parts.find((p) => p.kind === 'mention')).toMatchObject({ id: 'a200' });
  });
});
