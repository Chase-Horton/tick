<script lang="ts">
  import { api, ApiError, type FileText, type State, type Task } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { useQuery } from '../lib/query.svelte';
  import { clock } from '../lib/plan';
  import { toDisplay, toRaw, splitLine, mentionIds, GLYPH, S, E, retarget } from '../lib/mentions';

  /** Plain-text markdown in mono with line numbers. Mentions show as title chips; ids never reach the screen. */
  let { kind, id, minLines = 6, onTitle }: { kind: 'task' | 'note'; id: string; minLines?: number; onTitle?: (t: string) => void } = $props();

  const load = () => (kind === 'task' ? api.taskFile(id) : api.noteFile(id));
  const save = (f: FileText) => (kind === 'task' ? api.saveTaskFile(id, f) : api.saveNoteFile(id, f));
  const q = useQuery(() => `file:${kind}:${id}`, load);

  let text = $state('');
  let ids = $state<string[]>([]);
  let version = '';
  let lastRaw = '';
  let dirty = $state(false);
  let saving = $state(false);
  let savedAt = $state<Date | null>(null);
  let conflict = $state<FileText | null>(null);
  let titles = $state<Record<string, { title: string; state: State }>>({});
  let area: HTMLTextAreaElement;
  let timer: ReturnType<typeof setTimeout> | null = null;

  // Apply server text when it differs and nothing local is pending.
  $effect(() => {
    const f = q.data;
    if (!f || dirty) return;
    version = f.version;
    if (f.text === lastRaw) return;
    lastRaw = f.text;
    const need = mentionIds(f.text).filter((m) => !titles[m]);
    const apply = () => {
      const d = toDisplay(f.text, titles);
      text = d.text;
      ids = d.ids;
    };
    if (need.length) api.titles(need).then((r) => ((titles = { ...titles, ...r }), apply())).catch(apply);
    else apply();
  });

  async function flush(force?: FileText) {
    if (timer) clearTimeout(timer);
    timer = null;
    if ((!dirty || conflict) && !force) return;
    const raw = toRaw(text, ids);
    saving = true;
    try {
      const r = await save({ text: raw, version: force?.version ?? version });
      version = r.version;
      lastRaw = raw;
      dirty = false;
      conflict = null;
      savedAt = new Date();
      const h = raw.split('\n')[0];
      if (h.startsWith('# ')) onTitle?.(h.slice(2).trim());
      app.refresh();
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) conflict = { text: String(e.body.text ?? ''), version: String(e.body.version ?? '') };
      else app.fail(e);
    } finally {
      saving = false;
    }
  }

  function reload() {
    if (!conflict) return;
    const d = toDisplay(conflict.text, titles);
    text = d.text;
    ids = d.ids;
    version = conflict.version;
    lastRaw = conflict.text;
    dirty = false;
    conflict = null;
  }

  function changed(prev: string) {
    ids = retarget(prev, text, ids);
    dirty = true;
    if (timer) clearTimeout(timer);
    timer = setTimeout(() => flush(), 800);
  }

  function oninput(e: Event) {
    const prev = text;
    text = area.value;
    changed(prev);
    const ie = e as InputEvent;
    if (ie.data === '^') openPicker();
  }

  // A mention deletes as one unit.
  function onkeydown(e: KeyboardEvent) {
    if ((e.ctrlKey || e.metaKey) && e.key === 's') {
      e.preventDefault();
      flush();
      return;
    }
    const a = area.selectionStart;
    const b = area.selectionEnd;
    if (a !== b) return;
    let from = -1;
    let to = -1;
    if (e.key === 'Backspace' && text[a - 1] === E) {
      from = text.lastIndexOf(S, a - 1);
      to = a;
    } else if (e.key === 'Delete' && text[a] === S) {
      from = a;
      to = text.indexOf(E, a) + 1;
    }
    if (from >= 0 && to > from) {
      e.preventDefault();
      const prev = text;
      text = text.slice(0, from) + text.slice(to);
      area.value = text;
      area.setSelectionRange(from, from);
      changed(prev);
    }
  }

  // ---- ^ picker
  let picker = $state<{ at: number; top: number } | null>(null);
  let pq = $state('');
  let results = $state<Task[]>([]);
  let pi = $state(0);
  function openPicker() {
    const at = area.selectionStart - 1;
    const line = text.slice(0, at).split('\n').length - 1;
    const el = area.parentElement?.querySelectorAll('.line')[line] as HTMLElement | undefined;
    picker = { at, top: (el?.offsetTop ?? 0) + (el?.offsetHeight ?? 20) + 4 };
    pq = '';
    results = [];
    pi = 0;
  }
  $effect(() => {
    if (!picker) return;
    const v = pq;
    const h = setTimeout(() => api.search(v || ' ').then((r) => (results = r.tasks.slice(0, 7))).catch(() => {}), 100);
    return () => clearTimeout(h);
  });
  function pick(t: Task) {
    if (!picker) return;
    const prev = text;
    const token = `${S}${GLYPH[t.state] ?? '○'} ${t.title}${E}`;
    titles = { ...titles, [t.id]: { title: t.title, state: t.state } };
    const before = text.slice(0, picker.at);
    const n = (before.match(new RegExp(S, 'g')) ?? []).length;
    text = before + token + text.slice(picker.at + 1);
    ids = [...ids.slice(0, n), t.id, ...ids.slice(n)];
    const caret = picker.at + token.length;
    picker = null;
    requestAnimationFrame(() => {
      area.focus();
      area.setSelectionRange(caret, caret);
    });
    dirty = true;
    void prev;
    flush();
  }
  function pickerKey(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') pi = Math.min(results.length - 1, pi + 1);
    else if (e.key === 'ArrowUp') pi = Math.max(0, pi - 1);
    else if (e.key === 'Enter' && results[pi]) pick(results[pi]);
    else if (e.key === 'Escape') {
      picker = null;
      area.focus();
    } else return;
    e.preventDefault();
    e.stopPropagation();
  }

  const lines = $derived(text.split('\n'));
  const status = $derived(conflict ? '' : saving ? 'saving' : dirty ? 'edited' : savedAt ? `saved ${clock(savedAt)}` : '');
  export function focus() {
    area?.focus();
  }
</script>

{#if conflict}
  <div class="conflict" role="alert">
    <span>This file changed on disk since you opened it.</span>
    <button class="btn" onclick={reload}>Reload</button>
    <button class="btn danger" onclick={() => flush(conflict!)}>Overwrite</button>
  </div>
{/if}
<div class="editor" style="--min:{minLines}">
  <div class="mirror" aria-hidden="true">
    {#each lines as line, i (i)}
      <div class="line">{#each splitLine(line, ids, text, i) as part, j (j)}{#if part.kind === 'mention'}<span class="mention s-{titles[part.id]?.state ?? 'open'}">{part.text}</span>{:else}<span class={part.kind}>{part.text}</span>{/if}{/each}{'​'}</div>
    {/each}
  </div>
  <textarea
    bind:this={area}
    value={text}
    {oninput}
    {onkeydown}
    onblur={() => flush()}
    spellcheck="false"
    data-editor
    aria-label="Markdown text"
  ></textarea>
  {#if picker}
    <div class="picker" style="top:{picker.top}px">
      <!-- svelte-ignore a11y_autofocus -->
      <input autofocus bind:value={pq} placeholder="Mention a task" onkeydown={pickerKey} onblur={() => setTimeout(() => (picker = null), 150)} />
      {#each results as r, i (r.id)}
        <button class="opt" class:on={i === pi} onpointerdown={(e) => { e.preventDefault(); pick(r); }}>{GLYPH[r.state]} {r.title}<span class="dim">{r.project_name}</span></button>
      {/each}
    </div>
  {/if}
  <div class="status mono">{status}</div>
</div>

<style>
  .editor {
    position: relative;
    display: grid;
    font-family: var(--mono);
    font-size: 13px;
    line-height: 21px;
    min-height: calc(var(--min) * 21px + 16px);
  }
  .mirror,
  textarea {
    grid-area: 1 / 1;
    margin: 0;
    padding: 8px 12px 8px 52px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    font: inherit;
    letter-spacing: 0;
    tab-size: 4;
  }
  .mirror {
    counter-reset: ln;
    pointer-events: none;
    color: var(--text);
  }
  .line {
    position: relative;
    counter-increment: ln;
    min-height: 21px;
  }
  .line::before {
    content: counter(ln);
    position: absolute;
    left: -46px;
    width: 30px;
    text-align: right;
    color: var(--faint);
    font-size: 11.5px;
  }
  textarea {
    resize: none;
    border: 0;
    outline: 0;
    background: transparent;
    color: transparent;
    caret-color: var(--text);
    overflow: hidden;
    height: 100%;
  }
  .marker {
    color: var(--dim);
  }
  .heading {
    font-weight: 700;
  }
  .mention {
    border-radius: 5px;
    background: color-mix(in srgb, var(--blue) 16%, transparent);
    box-shadow: 0 0 0 2px color-mix(in srgb, var(--blue) 16%, transparent);
    color: var(--blue);
  }
  .s-done {
    color: var(--done);
    background: color-mix(in srgb, var(--done) 14%, transparent);
    box-shadow: 0 0 0 2px color-mix(in srgb, var(--done) 14%, transparent);
  }
  .s-red,
  .s-blocked {
    color: var(--red);
    background: color-mix(in srgb, var(--red) 14%, transparent);
    box-shadow: 0 0 0 2px color-mix(in srgb, var(--red) 14%, transparent);
  }
  .status {
    position: absolute;
    right: 10px;
    bottom: -18px;
    font-size: 11px;
    color: var(--dim);
  }
  .conflict {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 10px 8px 14px;
    margin-bottom: 8px;
    border-radius: 10px;
    background: color-mix(in srgb, var(--yellow) 18%, var(--sheet));
    color: var(--text);
    font-size: 13px;
    font-family: var(--font);
  }
  .conflict span {
    flex: 1;
  }
  .picker {
    position: absolute;
    left: 52px;
    z-index: 10;
    width: 340px;
    padding: 6px;
    border-radius: 12px;
    background: var(--sheet);
    box-shadow: var(--shadow-3);
    font-family: var(--font);
  }
  .picker input {
    width: 100%;
    height: 32px;
    border: 0;
    outline: 0;
    background: var(--hover);
    border-radius: 8px;
    padding: 0 10px;
    margin-bottom: 4px;
  }
  .opt {
    display: flex;
    gap: 8px;
    width: 100%;
    padding: 6px 8px;
    border-radius: 7px;
    text-align: left;
  }
  .opt .dim {
    margin-left: auto;
    font-size: 12px;
  }
  .opt.on {
    background: var(--select);
  }
</style>
