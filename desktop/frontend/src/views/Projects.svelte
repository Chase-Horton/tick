<script lang="ts">
  import { ChevronRight, Folder, ListOrdered, Plus, AlignLeft, CalendarDays, CalendarClock, Eye, EyeOff, Clock } from '@lucide/svelte';
  import { api, type Project, type Task } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { useQuery } from '../lib/query.svelte';
  import { draggable, dropzone, type Zone } from '../lib/dnd';
  import { blockedFor, dueChip, hm, isRed, shortDay } from '../lib/plan';
  import Toolbar from '../components/Toolbar.svelte';
  import Circle from '../components/Circle.svelte';

  // The tree as one flat list of rows: a header per project, then its tasks in depth-first order.
  type Row = { kind: 'project'; key: string; p: Project } | { kind: 'task'; key: string; t: Task; p: Project; depth: number };

  let showDone = $state(false);
  let folded = $state<Set<string>>(new Set());
  let sel = $state<string | null>(null);
  let editing = $state<{ key: string; value: string; mode: 'rename' | 'sibling' | 'child' | 'project' } | null>(null);
  let menu = $state<{ x: number; y: number; row: Row } | null>(null);
  let tree: HTMLElement;

  const projects = $derived(app.projects.data ?? []);
  const q = useQuery(
    () => `trees:${showDone}:${projects.map((p) => p.id).join(',')}`,
    () => Promise.all(projects.map((p) => api.tree(p.id, showDone))),
  );

  const rows = $derived.by<Row[]>(() => {
    const out: Row[] = [];
    for (const [i, p] of projects.entries()) {
      out.push({ kind: 'project', key: 'p:' + p.id, p });
      if (folded.has('p:' + p.id)) continue;
      let hideBelow = Infinity;
      for (const t of q.data?.[i]?.tasks ?? []) {
        const depth = t.depth ?? 0;
        if (depth > hideBelow) continue;
        hideBelow = folded.has(t.id) ? depth : Infinity;
        out.push({ kind: 'task', key: t.id, t, p, depth });
      }
    }
    return out;
  });
  const tasks = $derived(rows.flatMap((r) => (r.kind === 'task' ? [r.t] : [])));
  $effect(() => {
    app.order = tasks;
  });
  $effect(() => {
    if (sel && !sel.startsWith('p:')) app.select(sel);
  });

  /** done/total of leaf descendants, for parent rows and headers. */
  function counts(list: Task[], from: number, depth: number) {
    let done = 0;
    let total = 0;
    for (let i = from; i < list.length && (list[i].depth ?? 0) > depth; i++) {
      if (list[i].children.length) continue;
      total++;
      if (list[i].state === 'done') done++;
    }
    return { done, total };
  }
  function rowCounts(r: Row) {
    const list = q.data?.[projects.indexOf(r.p)]?.tasks ?? [];
    if (r.kind === 'project') return counts(list, 0, -1);
    return counts(list, list.indexOf(r.t) + 1, r.depth);
  }

  const cur = $derived(rows.find((r) => r.key === sel));

  function siblings(t: Task): Task[] {
    const list = q.data?.[projects.findIndex((p) => p.id === t.project)]?.tasks ?? [];
    return list.filter((x) => x.parent === t.parent);
  }

  async function commitEdit() {
    const e = editing;
    if (!e) return;
    editing = null;
    const v = e.value.trim();
    const r = rows.find((x) => x.key === e.key);
    if (!v) return;
    if (e.mode === 'project') {
      const p = await app.write(() => api.createProject(v));
      if (p) sel = 'p:' + p.id;
      return;
    }
    if (!r) return;
    if (e.mode === 'rename') {
      if (r.kind === 'project') await app.write(() => api.renameProject(r.p.id, v));
      else await app.patch(r.t, { title: v });
    } else if (r.kind === 'project') {
      const t = await app.write(() => api.create({ text: v, project: r.p.id, position: 0 }));
      if (t) sel = t.id;
    } else if (e.mode === 'child') {
      const t = await app.write(() => api.create({ text: v, parent: r.t.id }));
      folded.delete(r.t.id);
      if (t) sel = t.id;
    } else {
      const pos = siblings(r.t).indexOf(r.t) + 1;
      const t = await app.write(() => api.create({ text: v, project: r.p.id, parent: r.t.parent ?? undefined, position: pos }));
      if (t) sel = t.id;
    }
  }

  async function moveBy(r: Row, dir: 1 | -1) {
    if (r.kind === 'project') return app.write(() => api.moveProject(r.p.id, Math.max(0, r.p.position + dir)));
    const sib = siblings(r.t);
    const i = sib.indexOf(r.t);
    if (i + dir < 0 || i + dir >= sib.length) return;
    await app.write(() => api.move(r.t.id, { parent: r.t.parent, position: i + dir }));
  }

  async function indent(r: Row) {
    if (r.kind !== 'task') return;
    const sib = siblings(r.t);
    const prev = sib[sib.indexOf(r.t) - 1];
    if (!prev) return;
    await app.write(() => api.move(r.t.id, { parent: prev.id, position: prev.children.length }));
    folded.delete(prev.id);
  }

  async function outdent(r: Row) {
    if (r.kind !== 'task' || !r.t.parent) return;
    const parent = tasks.find((x) => x.id === r.t.parent);
    if (!parent) return;
    const pos = siblings(parent).indexOf(parent) + 1;
    await app.write(() => api.move(r.t.id, { parent: parent.parent, position: pos }));
  }

  async function removeRow(r: Row) {
    if (r.kind === 'task') return app.remove(r.t);
    const open = r.p.open;
    if (open && !(await app.confirm(`Delete "${r.p.name}"?`, 'Delete project', `It has ${open} open task${open > 1 ? 's' : ''}. They are deleted with it.`))) return;
    await app.write(() => api.deleteProject(r.p.id, true));
  }

  function toggle(key: string) {
    const n = new Set(folded);
    n.has(key) ? n.delete(key) : n.add(key);
    folded = n;
  }

  // Keys while the tree has focus, following `tk ui`.
  let pendingD = false;
  function onkeydown(e: KeyboardEvent) {
    if (editing || e.ctrlKey || e.metaKey || e.altKey || (e.target as HTMLElement).closest('input')) return;
    const i = rows.findIndex((r) => r.key === sel);
    const r = rows[i];
    const k = e.key;
    const go = (n: number) => (sel = rows[Math.max(0, Math.min(rows.length - 1, n))]?.key ?? null);
    const act: Record<string, () => unknown> = {
      j: () => go(i + 1), ArrowDown: () => go(i + 1), k: () => go(i - 1), ArrowUp: () => go(i - 1),
      G: () => go(rows.length - 1),
      o: () => r && (editing = { key: r.key, value: '', mode: r.kind === 'project' ? 'project' : 'sibling' }),
      a: () => r && (editing = { key: r.key, value: '', mode: r.kind === 'project' ? 'sibling' : 'child' }),
      c: () => r && (editing = { key: r.key, value: r.kind === 'project' ? r.p.name : r.t.title, mode: 'rename' }),
      i: () => r?.kind === 'task' && app.openDetail(r.t),
      Enter: () => r?.kind === 'task' && app.openDetail(r.t),
      x: () => r?.kind === 'task' && app.complete(r.t),
      J: () => r && moveBy(r, 1),
      K: () => r && moveBy(r, -1),
      '>': () => r && indent(r),
      '<': () => r && outdent(r),
      h: () => r && !folded.has(r.key) && toggle(r.key),
      l: () => r && folded.has(r.key) && toggle(r.key),
      ArrowLeft: () => r && !folded.has(r.key) && toggle(r.key),
      ArrowRight: () => r && folded.has(r.key) && toggle(r.key),
    };
    if (k === 'd') {
      if (pendingD && r) {
        pendingD = false;
        removeRow(r);
      } else {
        pendingD = true;
        setTimeout(() => (pendingD = false), 400);
      }
      e.preventDefault();
      e.stopPropagation();
      return;
    }
    const fn = act[k];
    if (!fn) return;
    e.preventDefault();
    e.stopPropagation();
    fn();
  }
  $effect(() => {
    if (sel) tree?.querySelector(`[data-key="${CSS.escape(sel)}"]`)?.scrollIntoView({ block: 'nearest' });
  });

  // Drag: before or after a row; right of the title by 24 px makes a child; onto a header moves to that project.
  type Drop = { kind: 'project'; p: Project } | { kind: 'task'; parent: string | null; position: number; project: string };
  const zone: Zone<Drop> = {
    hover(id, x, y) {
      const el = (document.elementFromPoint(x, y) as HTMLElement | null)?.closest<HTMLElement>('[data-key]');
      const r = el && rows.find((row) => row.key === el.dataset.key);
      if (!el || !r) return null;
      const box = el.getBoundingClientRect();
      if (r.kind === 'project') return { target: { kind: 'project', p: r.p }, outline: el };
      if (r.t.id === id) return null;
      const titleX = box.left + 56 + r.depth * 24;
      const after = y > box.top + box.height / 2;
      const sib = siblings(r.t).filter((s) => s.id !== id);
      if (after && x > titleX + 24) {
        return { target: { kind: 'task', parent: r.t.id, position: 0, project: r.p.id }, line: { x: titleX + 24, y: box.bottom, w: box.right - titleX - 24 } };
      }
      const idx = sib.indexOf(r.t) + (after ? 1 : 0);
      return { target: { kind: 'task', parent: r.t.parent, position: Math.max(0, idx), project: r.p.id }, line: { x: titleX, y: after ? box.bottom : box.top, w: box.right - titleX } };
    },
    drop(item, d) {
      if (d.kind === 'project') return app.write(() => api.move(item.id, { project: d.p.id, parent: null }));
      return app.write(() => api.move(item.id, { project: d.project, parent: d.parent, position: d.position }));
    },
  };

  function autofocus(n: HTMLInputElement) {
    n.focus();
    n.select();
  }
  const pri = { h: 'var(--red)', m: 'var(--yellow)', l: 'var(--blue)' };
  const tone = { red: 'var(--red)', yellow: 'var(--yellow)', dim: 'var(--dim)' };
  const menuItems = (r: Row): [string, string, () => unknown][] =>
    r.kind === 'project'
      ? [['Add project', 'o', () => (editing = { key: r.key, value: '', mode: 'project' })], ['Add task', 'a', () => (editing = { key: r.key, value: '', mode: 'sibling' })], ['Rename', 'c', () => (editing = { key: r.key, value: r.p.name, mode: 'rename' })], ['Move up', 'K', () => moveBy(r, -1)], ['Move down', 'J', () => moveBy(r, 1)], ['Delete', 'dd', () => removeRow(r)]]
      : [['Open', 'Enter', () => app.openDetail(r.t)], ['Add sibling below', 'o', () => (editing = { key: r.key, value: '', mode: 'sibling' })], ['Add child', 'a', () => (editing = { key: r.key, value: '', mode: 'child' })], ['Rename', 'c', () => (editing = { key: r.key, value: r.t.title, mode: 'rename' })], ['Complete', 'x', () => app.complete(r.t)], ['Start timer', 's', () => app.toggleTimer(r.t)], ['Indent', '>', () => indent(r)], ['Outdent', '<', () => outdent(r)], ['Move up', 'K', () => moveBy(r, -1)], ['Move down', 'J', () => moveBy(r, 1)], ['Sequence order', '=', () => app.toggleSequence(r.t)], ['Block or unblock', 'b', () => app.block(r.t)], ['Plan for today', 'S', () => app.planToday(r.t)], ['Move to project', 'Q', () => app.askProject(r.t)], ['Open in nvim', 'e', () => app.openInEditor(r.t)], ['Delete', 'dd', () => removeRow(r)]];
</script>

<Toolbar title="Projects">
  <button class="btn" class:on={showDone} onclick={() => (showDone = !showDone)}>{#if showDone}<Eye size={14} />{:else}<EyeOff size={14} />{/if}Show done</button>
  <button class="btn" onclick={() => { sel = rows[0]?.key ?? null; editing = { key: sel ?? '', value: '', mode: 'project' }; }}><Plus size={14} />Project</button>
</Toolbar>

<div class="scroll" onpointerdown={() => (menu = null)} role="presentation">
  <div class="tree" bind:this={tree} tabindex="0" role="tree" {onkeydown} use:dropzone={zone} data-tree>
    {#if editing?.mode === 'project'}
      <div class="row head editrow"><span class="dot" style="background:var(--dim)"></span><input use:autofocus bind:value={editing.value} placeholder="Project name" onkeydown={(e) => { if (e.key === 'Enter') commitEdit(); if (e.key === 'Escape') { e.stopPropagation(); editing = null; } }} onblur={commitEdit} /></div>
    {/if}
    {#each rows as r (r.key)}
      {@const c = r.kind === 'project' || r.t.children.length ? rowCounts(r) : null}
      {#if r.kind === 'project'}
        <div class="row head" class:sel={sel === r.key} class:red={r.p.red} style="--c:var(--h{r.p.hue})" data-key={r.key} role="treeitem" aria-selected={sel === r.key} tabindex="-1"
          onclick={() => (sel = r.key)} ondblclick={() => toggle(r.key)} oncontextmenu={(e) => { e.preventDefault(); sel = r.key; menu = { x: e.clientX, y: e.clientY, row: r }; }} onkeydown={() => {}}>
          <button class="fold" class:open={!folded.has(r.key)} onclick={(e) => { e.stopPropagation(); toggle(r.key); }} aria-label="Fold"><ChevronRight size={14} /></button>
          <span class="dot"></span>
          {#if editing?.key === r.key && editing.mode === 'rename'}
            <input class="rename" use:autofocus bind:value={editing.value} onkeydown={(e) => { if (e.key === 'Enter') commitEdit(); if (e.key === 'Escape') { e.stopPropagation(); editing = null; } }} onblur={commitEdit} />
          {:else}<span class="pname">{r.p.name}</span>{/if}
          {#if r.p.red}<span class="redl">blocked</span>{/if}
          <span class="grow"></span>
          {#if c}<span class="mono cnt">{c.done}/{c.total}</span>{/if}
          <span class="mono time"><Clock size={12} />{hm(r.p.logged)}</span>
        </div>
      {:else}
        {@const t = r.t}
        <div class="row" class:sel={sel === r.key} class:done={t.state === 'done'} class:waiting={t.state === 'waiting'} class:parent={t.children.length > 0}
          style="--c:var(--h{r.p.hue});--d:{r.depth}" data-key={r.key} role="treeitem" aria-selected={sel === r.key} tabindex="-1" use:draggable={t}
          onclick={() => (sel = r.key)} ondblclick={() => app.openDetail(t)} oncontextmenu={(e) => { e.preventDefault(); sel = r.key; menu = { x: e.clientX, y: e.clientY, row: r }; }} onkeydown={() => {}}>
          {#each Array(r.depth) as _, g (g)}<span class="guide" style="left:{40 + g * 24}px"></span>{/each}
          <span class="indent"></span>
          {#if t.children.length}
            <button class="fold" class:open={!folded.has(t.id)} onclick={(e) => { e.stopPropagation(); toggle(t.id); }} aria-label="Fold"><ChevronRight size={14} /></button>
            <span class="hue">{#if t.sequential}<ListOrdered size={15} />{:else}<Folder size={15} />{/if}</span>
          {:else}
            {#if t.step}<span class="mono stepn">{t.step.n}.</span>{/if}
            <Circle {t} size={16} />
          {/if}
          {#if editing?.key === r.key && editing.mode === 'rename'}
            <input class="rename" use:autofocus bind:value={editing.value} onkeydown={(e) => { if (e.key === 'Enter') commitEdit(); if (e.key === 'Escape') { e.stopPropagation(); editing = null; } }} onblur={commitEdit} />
          {:else}
            <span class="tt">{t.title}</span>
          {/if}
          {#if t.sequential && t.children.length}<span class="chip plain" style="--c:var(--dim)">in order</span>{/if}
          {#if t.priority}<span class="chip mono" style="--c:{pri[t.priority]}">!{t.priority}</span>{/if}
          {#each t.tags as tag (tag)}<span class="chip plain" style="--c:var(--dim)">#{tag}</span>{/each}
          {#if t.has_text}<span class="dim mark"><AlignLeft size={13} /></span>{/if}
          {#if isRed(t)}<span class="redl">{blockedFor(t, app.today)}</span>{#if t.block_reason}<span class="reason">{t.block_reason}</span>{/if}{/if}
          <span class="grow"></span>
          {#if t.due && t.state !== 'done'}{@const dc = dueChip(t.due, app.today)}<span class="chip" style="--c:{tone[dc.tone]}"><CalendarClock size={12} />{dc.text}</span>{/if}
          {#if t.planned && t.state !== 'done'}<span class="chip" style="--c:var(--dim)"><CalendarDays size={12} />{t.planned === app.today ? 'today' : shortDay(t.planned)}</span>{/if}
          {#if t.state === 'done' && t.completed === app.today}<span class="dim small">done today</span>{/if}
          {#if c}<span class="mono cnt">{c.done}/{c.total}</span>{/if}
          <span class="mono time" class:accent={t.state === 'running'}>{t.logged_total ? hm(app.tick(t, t.logged_total, q.at)) : ''}</span>
        </div>
      {/if}
      {#if editing?.key === r.key && (editing.mode === 'sibling' || editing.mode === 'child')}
        <div class="row editrow" style="--d:{r.kind === 'project' ? 0 : r.depth + (editing.mode === 'child' ? 1 : 0)}">
          <span class="indent"></span><span class="ghostc"></span>
          <input use:autofocus bind:value={editing.value} placeholder={editing.mode === 'child' ? 'New subtask' : 'New task'} onkeydown={(e) => { if (e.key === 'Enter') commitEdit(); if (e.key === 'Escape') { e.stopPropagation(); editing = null; } }} onblur={commitEdit} />
        </div>
      {/if}
    {/each}
  </div>
</div>

{#if menu}
  {@const m = menu}
  <div class="ctx" style="left:{Math.min(m.x, innerWidth - 250)}px;top:{Math.min(m.y, innerHeight - 40 - menuItems(m.row).length * 30)}px" role="menu">
    {#each menuItems(m.row) as [label, key, run] (label)}
      <button onclick={() => { menu = null; run(); }}>{label}<kbd>{key}</kbd></button>
    {/each}
  </div>
{/if}

<style>
  .scroll {
    flex: 1;
    overflow: auto;
    padding: 6px 28px 60px;
  }
  .tree {
    outline: none;
    max-width: 1000px;
    margin: 0 auto;
  }
  .row {
    position: relative;
    display: flex;
    align-items: center;
    gap: 8px;
    height: 36px;
    padding: 0 12px 0 10px;
    border-radius: 8px;
    font-size: 13.5px;
  }
  .row:hover {
    background: var(--hover);
  }
  .row.sel {
    background: var(--select);
  }
  .tree:focus .row.sel {
    box-shadow: inset 0 0 0 1.5px color-mix(in srgb, var(--blue) 50%, transparent);
  }
  .head {
    height: 40px;
    margin-top: 10px;
    background: color-mix(in srgb, var(--c) 12%, transparent);
    font-weight: 650;
    font-size: 14px;
  }
  .head:hover {
    background: color-mix(in srgb, var(--c) 17%, transparent);
  }
  .head .dot {
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: var(--c);
  }
  .head.red .dot {
    background: var(--red);
  }
  .pname {
    color: var(--text);
  }
  .indent {
    width: calc(var(--d, 0) * 24px);
    flex: none;
  }
  .guide {
    position: absolute;
    top: 0;
    bottom: 0;
    width: 1px;
    background: color-mix(in srgb, var(--c) 35%, transparent);
  }
  .fold {
    display: grid;
    place-items: center;
    width: 18px;
    height: 18px;
    color: var(--dim);
    transition: transform 200ms var(--spring);
  }
  .fold.open {
    transform: rotate(90deg);
  }
  .hue {
    color: var(--c);
    display: grid;
  }
  .parent .tt {
    font-weight: 600;
    color: var(--c);
  }
  .row:not(.parent):not(.head) {
    padding-left: 36px;
  }
  .stepn {
    color: var(--c);
    margin-left: -18px;
    width: 14px;
  }
  .tt {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    min-width: 60px;
  }
  .done .tt,
  .waiting .tt {
    color: var(--dim);
  }
  .grow {
    flex: 1;
  }
  .redl {
    color: var(--red);
    font-size: 12px;
    font-weight: 600;
    white-space: nowrap;
  }
  .reason {
    color: var(--dim);
    font-size: 12px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .mark {
    display: grid;
  }
  .small {
    font-size: 12px;
  }
  .cnt {
    color: var(--c);
    width: 40px;
    text-align: right;
  }
  .time {
    display: inline-flex;
    align-items: center;
    justify-content: flex-end;
    gap: 4px;
    width: 64px;
    color: var(--dim);
  }
  .time.accent {
    color: var(--accent);
  }
  .rename,
  .editrow input {
    flex: 1;
    height: 26px;
    border: 0;
    outline: 0;
    border-radius: 6px;
    background: var(--s2);
    box-shadow: 0 0 0 1.5px var(--blue);
    padding: 0 8px;
    font-size: 13.5px;
  }
  .ghostc {
    width: 16px;
    height: 16px;
    border-radius: 50%;
    border: 1.6px dashed var(--faint);
  }
  .ctx {
    position: fixed;
    z-index: 60;
    width: 240px;
    padding: 6px;
    border-radius: 12px;
    background: var(--sheet);
    box-shadow: var(--shadow-3);
    animation: pop 180ms var(--spring);
  }
  .ctx button {
    display: flex;
    width: 100%;
    height: 30px;
    align-items: center;
    padding: 0 10px;
    border-radius: 7px;
    font-size: 13px;
  }
  .ctx button:hover {
    background: var(--select);
  }
  .ctx kbd {
    margin-left: auto;
    font: 11px var(--mono);
    color: var(--dim);
  }
  @keyframes pop {
    from { opacity: 0; transform: scale(0.97); }
  }
</style>
