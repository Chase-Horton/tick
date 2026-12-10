<script lang="ts">
  import { Search, CornerDownLeft, Plus, ListFilter, X } from '@lucide/svelte';
  import { api, type Task } from '../lib/api';
  import { app, type View } from '../lib/app.svelte';
  import { bindings } from '../lib/keys';
  import { long } from '../lib/plan';

  // ---- dialog
  let value = $state('');
  let picked = $state(0);
  $effect(() => {
    const d = app.dialog;
    if (d?.kind === 'prompt') value = d.value;
    picked = 0;
  });
  function autofocus(node: HTMLElement) {
    requestAnimationFrame(() => node.focus());
  }

  // ---- palette: views, commands, and tasks by title
  let pq = $state('');
  let pIndex = $state(0);
  let found = $state<Task[]>([]);
  $effect(() => {
    if (!app.palette) return;
    const text = pq;
    if (!text.trim()) return void (found = []);
    const id = setTimeout(() => api.search(text).then((r) => (found = r.tasks.slice(0, 6))).catch(() => {}), 120);
    return () => clearTimeout(id);
  });
  const views: [View, string][] = [['today', 'Today'], ['board', 'Board'], ['projects', 'Projects'], ['time', 'Time'], ['notes', 'Notes'], ['backlog', 'Backlog'], ['plan', 'Plan the day'], ['shutdown', 'Shutdown']];
  type Item = { label: string; hint: string; run: () => void };
  const items = $derived.by<Item[]>(() => {
    const ql = pq.toLowerCase();
    const cmds: Item[] = [
      ...views.map(([v, l]) => ({ label: `Go to ${l}`, hint: 'View', run: () => app.go(v) })),
      ...bindings.filter((b) => !b.task).map((b) => ({ label: b.label, hint: b.keys[0].replace(' ', 'Space'), run: () => b.run(undefined) })),
      ...(app.target() ? bindings.filter((b) => b.task).map((b) => ({ label: `${b.label}: ${app.target()!.title}`, hint: b.keys[0], run: () => b.run(app.target()) })) : []),
    ].filter((c) => c.label.toLowerCase().includes(ql));
    const tasks: Item[] = found.map((t) => ({ label: t.title, hint: t.project_name, run: () => app.openDetail(t) }));
    return [...tasks, ...cmds].slice(0, 12);
  });
  function runPalette(i: number) {
    const it = items[i];
    app.palette = false;
    pq = '';
    it?.run();
  }

  // ---- quick add
  let qa = $state('');
  async function quickAdd(e: SubmitEvent) {
    e.preventDefault();
    if (!qa.trim()) return;
    const text = qa;
    qa = '';
    app.quickAdd = false;
    const t = await app.write(() => api.create({ text, planned: app.today }));
    if (t) app.toast(`Added "${t.title}" to today.`);
  }

  // ---- filter
  const tags = $derived([...new Set(app.order.flatMap((t) => t.tags))].sort());

  function keyList(e: KeyboardEvent, n: number, get: () => number, set: (i: number) => void, enter: () => void, close: () => void) {
    if (e.key === 'ArrowDown') set(Math.min(n - 1, get() + 1));
    else if (e.key === 'ArrowUp') set(Math.max(0, get() - 1));
    else if (e.key === 'Enter') enter();
    else if (e.key === 'Escape') close();
    else return;
    e.preventDefault();
    e.stopPropagation();
  }
</script>

<svelte:window onkeydown={(e) => {
  const d = app.dialog;
  if (d?.kind !== 'choose' || (e.target as HTMLElement).closest('.opts')) return;
  keyList(e, d.options.length, () => picked, (i) => (picked = i), () => d.resolve(d.options[picked].value), () => d.resolve(null));
}} />

{#if app.dialog}
  {@const d = app.dialog}
  <div class="scrim" onpointerdown={(e) => e.target === e.currentTarget && (d.kind === 'confirm' ? d.resolve(false) : d.resolve(null))} role="presentation">
    <div class="card dialog" role="dialog" aria-label={d.title}>
      <div class="dt">{d.title}</div>
      {#if d.kind === 'prompt'}
        <form onsubmit={(e) => { e.preventDefault(); d.resolve(value); }}>
          <input use:autofocus bind:value placeholder={d.placeholder} data-dialog-input onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), d.resolve(null))} />
          {#if d.hint}<div class="hint">{d.hint}</div>{/if}
          <div class="row"><button type="button" class="btn" onclick={() => d.resolve(null)}>Cancel</button><button class="btn primary" type="submit">Save</button></div>
        </form>
      {:else if d.kind === 'choose'}
        <div class="opts" use:autofocus tabindex="-1" onkeydown={(e) => keyList(e, d.options.length, () => picked, (i) => (picked = i), () => d.resolve(d.options[picked].value), () => d.resolve(null))} role="listbox">
          {#each d.options as o, i (o.value)}
            <button class="opt" class:on={i === picked} onpointerenter={() => (picked = i)} onclick={() => d.resolve(o.value)} role="option" aria-selected={i === picked}>
              {#if o.hue !== undefined}<span class="dot" style="background:var(--h{o.hue})"></span>{/if}{o.label}{#if o.hint}<span class="hk mono">{o.hint}</span>{/if}
            </button>
          {/each}
        </div>
      {:else}
        {#if d.body}<p class="body">{d.body}</p>{/if}
        <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
        <div class="row" use:autofocus tabindex="-1" onkeydown={(e) => { if (e.key === 'Enter') d.resolve(true); if (e.key === 'Escape') { e.stopPropagation(); d.resolve(false); } }} role="group">
          <button class="btn" onclick={() => d.resolve(false)}>Cancel</button><button class="btn primary" onclick={() => d.resolve(true)}>{d.ok}</button>
        </div>
      {/if}
    </div>
  </div>
{/if}

{#if app.palette}
  <div class="scrim top" onpointerdown={(e) => e.target === e.currentTarget && (app.palette = false)} role="presentation">
    <div class="card palette" role="dialog" aria-label="Command palette">
      <label class="pin"><Search size={17} /><input use:autofocus bind:value={pq} placeholder="Type a command or a task" oninput={() => (pIndex = 0)} onkeydown={(e) => keyList(e, items.length, () => pIndex, (i) => (pIndex = i), () => runPalette(pIndex), () => (app.palette = false))} /></label>
      <div class="plist">
        {#each items as it, i (it.label + i)}
          <button class="opt" class:on={i === pIndex} onpointerenter={() => (pIndex = i)} onclick={() => runPalette(i)}>{it.label}<span class="hk">{it.hint}</span></button>
        {/each}
      </div>
    </div>
  </div>
{/if}

{#if app.quickAdd}
  <div class="scrim top" onpointerdown={(e) => e.target === e.currentTarget && (app.quickAdd = false)} role="presentation">
    <form class="card palette" onsubmit={quickAdd} aria-label="Quick add">
      <label class="pin"><Plus size={18} /><input use:autofocus bind:value={qa} placeholder="Add a task for today: title !h due:fri ~45m #tag -p project" onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), (app.quickAdd = false))} /><CornerDownLeft size={15} /></label>
    </form>
  </div>
{/if}

{#if app.filterOpen}
  <div class="scrim clear" onpointerdown={(e) => e.target === e.currentTarget && (app.filterOpen = false)} role="presentation">
    <div class="card filter" role="dialog" aria-label="Filter" use:autofocus tabindex="-1" onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), (app.filterOpen = false))}>
      <div class="fh"><ListFilter size={14} />Filter<button class="icon-btn" aria-label="Clear filter" onclick={() => { app.filter = {}; app.filterOpen = false; }}><X size={14} /></button></div>
      <div class="section-label">Project</div>
      {#each app.projects.data ?? [] as p (p.id)}
        <button class="opt" class:on={app.filter.project === p.id} onclick={() => { app.filter = { ...app.filter, project: app.filter.project === p.id ? undefined : p.id }; app.filterOpen = false; }}><span class="dot" style="background:var(--h{p.hue})"></span>{p.name}</button>
      {/each}
      {#if tags.length}
        <div class="section-label">Tag</div>
        <div class="tags">
          {#each tags as tag (tag)}<button class="chip" class:sel={app.filter.tag === tag} onclick={() => { app.filter = { ...app.filter, tag: app.filter.tag === tag ? undefined : tag }; app.filterOpen = false; }}>#{tag}</button>{/each}
        </div>
      {/if}
    </div>
  </div>
{/if}

{#if app.help}
  <div class="scrim" onpointerdown={(e) => e.target === e.currentTarget && (app.help = false)} role="presentation">
    <div class="card help" role="dialog" aria-label="Keyboard shortcuts" use:autofocus tabindex="-1" onkeydown={(e) => (e.key === 'Escape' || e.key === '?') && (e.stopPropagation(), (app.help = false))}>
      <div class="dt">Keyboard</div>
      <div class="cols">
        {#each bindings as b (b.label)}
          <div class="kb"><span>{b.label}</span><span class="keys">{#each b.keys as k (k)}<kbd>{k === ' ' ? 'Space' : k.replace('Shift+ ', 'Shift+Space').replace('Arrow', '')}</kbd>{/each}</span></div>
        {/each}
      </div>
    </div>
  </div>
{/if}

{#if app.closing !== null}
  <div class="closing" role="dialog" aria-label="Done for today">
    <div class="moon"></div>
    <h1>That's a wrap.</h1>
    <p>{long(app.closing)} logged today.</p>
    <span class="dim">Press any key</span>
  </div>
{/if}

<div class="toasts" aria-live="polite">
  {#each app.toasts as t (t.id)}
    <div class="toast {t.tone ?? ''}" role="status">
      <span>{t.text}</span>
      {#if t.action}<button class="btn" onclick={() => { t.action!.run(); app.toasts = app.toasts.filter((x) => x.id !== t.id); }}>{t.action.label}</button>{/if}
    </div>
  {/each}
</div>

<style>
  .scrim {
    position: fixed;
    inset: 0;
    z-index: 100;
    background: var(--scrim);
    display: grid;
    place-items: center;
    animation: fade 160ms var(--ease);
  }
  .scrim.top {
    align-items: start;
    padding-top: 16vh;
  }
  .scrim.clear {
    background: transparent;
    place-items: start end;
    padding: 52px 320px 0 0;
  }
  .card {
    background: var(--sheet);
    border-radius: 14px;
    box-shadow: var(--shadow-3);
    animation: pop 240ms var(--spring);
    outline: none;
  }
  .dialog {
    width: 420px;
    padding: 18px;
  }
  .dt {
    font-weight: 650;
    font-size: 15px;
    margin-bottom: 12px;
  }
  .dialog input {
    width: 100%;
    height: 36px;
    border-radius: 9px;
    border: 1px solid var(--line-strong);
    background: var(--s2);
    padding: 0 12px;
    outline: none;
  }
  .dialog input:focus {
    border-color: var(--blue);
    box-shadow: 0 0 0 3px color-mix(in srgb, var(--blue) 20%, transparent);
  }
  .hint {
    color: var(--dim);
    font-size: 12px;
    margin-top: 6px;
  }
  .body {
    color: var(--sub);
    margin: 0 0 14px;
  }
  .row {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 16px;
    outline: none;
  }
  .opts {
    display: flex;
    flex-direction: column;
    gap: 2px;
    outline: none;
    max-height: 50vh;
    overflow: auto;
  }
  .opt {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 34px;
    padding: 0 10px;
    border-radius: 8px;
    text-align: left;
    width: 100%;
  }
  .opt.on {
    background: var(--select);
  }
  .hk {
    margin-left: auto;
    color: var(--dim);
    font-size: 12px;
  }
  .dot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
  }
  .palette {
    width: 600px;
    overflow: hidden;
  }
  .pin {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 0 18px;
    height: 54px;
    color: var(--dim);
    border-bottom: 1px solid var(--line);
  }
  .pin input {
    flex: 1;
    border: 0;
    outline: 0;
    background: none;
    font-size: 16px;
    color: var(--text);
  }
  .plist {
    padding: 6px;
    max-height: 420px;
    overflow: auto;
  }
  .plist:empty {
    display: none;
  }
  .filter {
    width: 260px;
    padding: 12px;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .filter .section-label {
    padding: 10px 10px 4px;
  }
  .fh {
    display: flex;
    align-items: center;
    gap: 8px;
    font-weight: 600;
    padding: 0 0 0 10px;
  }
  .fh .icon-btn {
    margin-left: auto;
  }
  .tags {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    padding: 4px 10px;
  }
  .chip.sel {
    --c: var(--blue);
  }
  .help {
    width: 760px;
    padding: 20px 22px;
    max-height: 80vh;
    overflow: auto;
  }
  .cols {
    columns: 2;
    column-gap: 28px;
  }
  .kb {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    padding: 5px 0;
    border-bottom: 1px solid var(--line);
    break-inside: avoid;
    font-size: 13px;
  }
  .keys {
    display: flex;
    gap: 4px;
    flex: none;
  }
  kbd {
    font-family: var(--mono);
    font-size: 11px;
    padding: 1px 6px;
    border-radius: 5px;
    background: var(--s3);
    color: var(--sub);
  }
  .toasts {
    position: fixed;
    bottom: 20px;
    left: 50%;
    transform: translateX(-50%);
    display: flex;
    flex-direction: column;
    gap: 8px;
    z-index: 200;
    align-items: center;
  }
  .toast {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 9px 10px 9px 16px;
    min-height: 40px;
    border-radius: 12px;
    background: color-mix(in srgb, var(--text) 92%, transparent);
    color: var(--sheet);
    box-shadow: var(--shadow-3);
    font-size: 13px;
    font-weight: 500;
    backdrop-filter: blur(20px);
    animation: rise 300ms var(--spring);
  }
  .toast .btn {
    color: var(--sheet);
    height: 26px;
    background: color-mix(in srgb, var(--sheet) 16%, transparent);
  }
  .toast.error {
    background: var(--red);
    color: #fff;
  }
  .toast.warn {
    background: var(--yellow);
    color: #1e1e2e;
  }
  .closing {
    position: fixed;
    inset: 0;
    z-index: 300;
    display: grid;
    place-content: center;
    justify-items: center;
    text-align: center;
    background: radial-gradient(ellipse at 50% 30%, #2a2340, #11111b 70%);
    color: #e6e9f5;
    animation: fade 600ms var(--ease);
  }
  .closing h1 {
    font-size: 44px;
    letter-spacing: -0.03em;
    margin: 28px 0 8px;
  }
  .closing p {
    font-size: 18px;
    color: #bac2de;
    margin: 0 0 40px;
  }
  .moon {
    width: 96px;
    height: 96px;
    border-radius: 50%;
    box-shadow: inset -22px -8px 0 0 #f9e2af;
    filter: drop-shadow(0 0 30px rgba(249, 226, 175, 0.35));
    animation: pop 900ms var(--spring);
  }
  @keyframes fade {
    from { opacity: 0; }
  }
  @keyframes pop {
    from { opacity: 0; transform: scale(0.96) translateY(6px); }
  }
  @keyframes rise {
    from { opacity: 0; transform: translateY(12px) scale(0.98); }
  }
</style>
