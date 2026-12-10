<script lang="ts">
  import { CalendarDays, CalendarClock, Flag, Tag, ListOrdered, Ellipsis, Maximize2, Minimize2, X, Play, Pause, Plus, ChevronRight, Terminal, Lock, Trash2, FolderInput, SquareKanban } from '@lucide/svelte';
  import { api } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { useQuery } from '../lib/query.svelte';
  import { blockedFor, dueChip, hm, hms, isRed, shortMonthDay, shortDay } from '../lib/plan';
  import Circle from '../components/Circle.svelte';
  import Editor from '../components/Editor.svelte';

  let { id, inline = false }: { id: string; inline?: boolean } = $props();
  const q = useQuery(() => `task:${id}`, () => api.task(id));
  const d = $derived(q.data);
  const t = $derived(d?.task);
  let menu = $state(false);
  let history = $state(false);
  let sub = $state('');
  let editingTitle = $state(false);
  let titleDraft = $state('');
  const running = $derived(t?.state === 'running' || (t && app.timer.data && t.children.includes(app.timer.data.task.id)));
  const logged = $derived(t ? app.tick(t, t.logged_total, q.at) : 0);
  const pri = { h: 'High', m: 'Medium', l: 'Low' };

  // Activity grouped by day, with logged time per day.
  const activity = $derived.by(() => {
    if (!d) return [];
    const byDay = new Map<string, { events: string[]; logged: number }>();
    const get = (k: string) => byDay.get(k) ?? byDay.set(k, { events: [], logged: 0 }).get(k)!;
    const words: Record<string, (x: string) => string> = {
      created: () => 'created', renamed: (x) => `renamed from "${x}"`, moved: () => 'moved to another project', block: (x) => `blocked${x ? `: ${x}` : ''}`,
      unblock: () => 'unblocked', done: () => 'completed', reopened: () => 'reopened',
    };
    for (const e of d.events) get(e.at.slice(0, 10)).events.push(words[e.kind]?.(e.detail) ?? e.kind);
    for (const x of d.days) get(x.date).logged = x.logged;
    return [...byDay.entries()].sort((a, b) => b[0].localeCompare(a[0]));
  });

  async function addSub(e: SubmitEvent) {
    e.preventDefault();
    const v = sub.trim();
    sub = '';
    if (v) await app.write(() => api.create({ text: v, parent: id }));
    q.load();
  }

  async function saveTitle() {
    editingTitle = false;
    if (t && titleDraft.trim() && titleDraft.trim() !== t.title) await app.patch(t, { title: titleDraft.trim() });
  }

  function close() {
    app.detail = null;
  }
  function autofocus(n: HTMLElement) {
    n.focus();
  }
</script>

{#if !inline}<div class="scrim" onpointerdown={close} role="presentation"></div>{/if}
<div class="sheet" class:wide={app.detailWide} class:inline role="dialog" aria-label="Task detail" tabindex="-1">
  {#if t && d}
    {#if !inline}
      <header class="fields">
        <button class="field" onclick={() => app.askProject(t)}><span class="dot" style="background:var(--h{t.hue})"></span>{t.project_name}</button>
        <button class="field" onclick={() => app.askDate(t, 'planned')}><CalendarDays size={14} />{t.planned ? `Planned ${shortDay(t.planned)} ${shortMonthDay(t.planned)}` : 'Plan'}</button>
        <button class="field" class:late={t.due && dueChip(t.due, app.today).tone === 'red'} onclick={() => app.askDate(t, 'due')}><CalendarClock size={14} />{t.due ? `Due ${dueChip(t.due, app.today).text}` : 'Due'}</button>
        <button class="field" onclick={() => app.askPriority(t)}><Flag size={14} />{t.priority ? pri[t.priority] : 'Priority'}</button>
        <button class="field" onclick={() => app.askTags(t)}><Tag size={14} />{t.tags.length ? t.tags.map((x) => '#' + x).join(' ') : 'Tags'}</button>
        {#if t.az}<button class="field" title="Open in Azure Boards" onclick={() => app.openCard(t)}><SquareKanban size={14} />#{t.az.card}</button>{/if}
        {#if t.children.length}<button class="field" class:on={t.sequential} onclick={() => app.toggleSequence(t)}><ListOrdered size={14} />{t.sequential ? 'In order' : 'Any order'}</button>{/if}
        <span class="grow"></span>
        <div class="menuwrap">
          <button class="icon-btn" aria-label="More" onclick={() => (menu = !menu)}><Ellipsis size={17} /></button>
          {#if menu}
            <div class="menu" role="menu">
              <button onclick={() => { menu = false; app.askProject(t); }}><FolderInput size={14} />Move to project<kbd>Q</kbd></button>
              <button onclick={() => { menu = false; app.block(t); }}><Lock size={14} />{t.status === 'blocked' ? 'Unblock' : 'Block'}<kbd>b</kbd></button>
              <button onclick={() => { menu = false; app.openInEditor(t); }}><Terminal size={14} />Open in nvim<kbd>e</kbd></button>
              <button class="danger" onclick={() => { menu = false; app.remove(t); }}><Trash2 size={14} />Delete<kbd>dd</kbd></button>
            </div>
          {/if}
        </div>
        <button class="icon-btn" aria-label="Expand" title="Expand  Ctrl+Shift+Enter" onclick={() => (app.detailWide = !app.detailWide)}>{#if app.detailWide}<Minimize2 size={15} />{:else}<Maximize2 size={15} />{/if}</button>
        <button class="icon-btn" aria-label="Close" title="Close  Esc" onclick={close}><X size={17} /></button>
      </header>
    {/if}

    <div class="body">
      <div class="titleline">
        <Circle {t} size={inline ? 26 : 22} />
        <div class="tt">
          {#if editingTitle}
            <input class="title-in" use:autofocus bind:value={titleDraft} onblur={saveTitle} onkeydown={(e) => { if (e.key === 'Enter') saveTitle(); if (e.key === 'Escape') { e.stopPropagation(); editingTitle = false; } }} />
          {:else}
            <h2 class:big={inline} ondblclick={() => ((titleDraft = t.title), (editingTitle = true))}>{t.title}</h2>
          {/if}
          {#if d.chain.length || inline}
            <div class="crumbs">
              {#if inline}<span class="hue" style="--hue:var(--h{t.hue})">{t.project_name}</span>{#if d.chain.length}<ChevronRight size={12} />{/if}{/if}
              {#each d.chain as c, i (c.id)}<button onclick={() => app.openDetail(c.id)}>{c.title}</button>{#if i < d.chain.length - 1}<ChevronRight size={12} />{/if}{/each}
              {#if inline && t.step}<span>&nbsp;· step {t.step.n} of {t.step.of}</span>{/if}
            </div>
          {/if}
        </div>
        {#if t.state !== 'done'}
          <button class="startbtn" class:running onclick={() => app.toggleTimer(t)}>{#if running}<Pause size={14} fill="currentColor" strokeWidth={0} />Stop{:else}<Play size={14} fill="currentColor" strokeWidth={0} />Start{/if}</button>
        {/if}
        <div class="nums">
          <button class="num" onclick={() => (history = !history)}><span class="cap">Logged</span><span class="mono v" class:accent={running}>{running ? hms(logged) : hm(logged)}</span></button>
          <button class="num" onclick={() => app.askEstimate(t)}><span class="cap">Est</span><span class="mono v">{t.estimate ? hm(t.estimate * 60) : '--:--'}</span></button>
          {#if history}
            <div class="history" role="dialog" aria-label="Logged time by day">
              <div class="section-label">Logged time</div>
              {#each d.days as x (x.date)}<div class="hrow"><span>{shortDay(x.date)} {shortMonthDay(x.date)}</span><span class="mono">{hm(x.logged)}</span></div>{:else}<div class="dim">No sessions yet.</div>{/each}
              <div class="hrow total"><span>Total</span><span class="mono">{hm(t.logged_total)}</span></div>
            </div>
          {/if}
        </div>
      </div>

      {#if isRed(t)}
        <div class="blockline">
          <span><b>{blockedFor(t, app.today)}</b>{t.block_reason ? ` · ${t.block_reason}` : ''}</span>
          {#if t.status === 'blocked'}<button class="btn" onclick={() => app.block(t)}>Unblock</button>{/if}
        </div>
      {/if}

      {#if true}
        <section class="subs">
          <div class="sh">
            <span class="section-label">Subtasks</span>
            {#if t.children.length}<button class="seqtoggle" onclick={() => app.toggleSequence(t)}>{t.sequential ? 'in order' : 'any order'}</button>{/if}
          </div>
          {#each d.children as c, i (c.id)}
            <div class="srow" class:sdone={c.state === 'done'} class:swait={c.state === 'waiting'}>
              {#if t.sequential}<span class="mono n">{i + 1}.</span>{/if}
              <Circle t={c} size={16} />
              <button class="st" onclick={() => app.openDetail(c.id)}>{c.title}</button>
              {#if c.state !== 'done'}<button class="icon-btn sm" aria-label="Start {c.title}" onclick={() => app.toggleTimer(c)}>{#if c.state === 'running'}<Pause size={12} />{:else}<Play size={12} />{/if}</button>{/if}
              <span class="mono stime">{c.logged_total ? hm(c.logged_total) : '--:--'}</span>
              <span class="mono stime dim">{c.estimate ? hm(c.estimate * 60) : ''}</span>
            </div>
          {/each}
          <form class="addsub" onsubmit={addSub}><Plus size={14} /><input bind:value={sub} placeholder="Add subtask" data-add-subtask /></form>
        </section>
      {/if}

      <section class="notes">
        {#key id}<Editor kind="task" {id} minLines={inline ? 10 : 8} />{/key}
      </section>

      {#if !inline}
        <section class="activity">
          <div class="section-label">Activity</div>
          {#each activity as [date, a] (date)}
            <div class="arow"><span class="ad">{shortDay(date)} {shortMonthDay(date)}</span><span class="ae">{a.events.join(' · ')}</span>{#if a.logged}<span class="mono dim">{hm(a.logged)}</span>{/if}</div>
          {/each}
        </section>
      {/if}
    </div>
  {:else if q.error}
    <div class="body dim">This task is gone. <button class="btn" onclick={close}>Close</button></div>
  {/if}
</div>

<style>
  .scrim {
    position: absolute;
    inset: 0;
    background: var(--scrim);
    z-index: 40;
    animation: fade 200ms var(--ease);
  }
  .sheet {
    position: absolute;
    top: 0;
    right: 0;
    bottom: 0;
    width: min(640px, 100%);
    z-index: 41;
    background: var(--sheet);
    box-shadow: var(--shadow-3);
    display: flex;
    flex-direction: column;
    border-radius: 14px 0 0 14px;
    animation: sheet 340ms var(--spring);
    transition: width 320ms var(--spring);
  }
  .sheet.wide {
    width: 100%;
    border-radius: 0;
  }
  .sheet.inline {
    position: static;
    width: auto;
    box-shadow: none;
    background: none;
    animation: none;
  }
  .fields {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 2px;
    padding: 12px 12px 10px 18px;
    border-bottom: 1px solid var(--line);
  }
  .field {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 28px;
    padding: 0 9px;
    border-radius: 8px;
    font-size: 12.5px;
    font-weight: 500;
    color: var(--sub);
  }
  .field:hover {
    background: var(--hover);
    color: var(--text);
  }
  .field.on {
    color: var(--blue);
  }
  .field.late {
    color: var(--red);
  }
  .dot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
  }
  .grow {
    flex: 1;
  }
  .menuwrap {
    position: relative;
  }
  .menu {
    position: absolute;
    right: 0;
    top: 32px;
    z-index: 5;
    width: 220px;
    padding: 6px;
    border-radius: 12px;
    background: var(--sheet);
    box-shadow: var(--shadow-3);
    animation: pop 200ms var(--spring);
  }
  .menu button {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    height: 32px;
    padding: 0 10px;
    border-radius: 7px;
    font-size: 13px;
  }
  .menu button:hover {
    background: var(--hover);
  }
  .menu kbd {
    margin-left: auto;
    font: 11px var(--mono);
    color: var(--dim);
  }
  .menu .danger {
    color: var(--red);
  }
  .body {
    flex: 1;
    overflow: auto;
    padding: 22px 26px 40px;
  }
  .inline .body {
    overflow: visible;
    padding: 0;
  }
  .titleline {
    display: flex;
    align-items: flex-start;
    gap: 14px;
  }
  .titleline > :global(.circle) {
    margin-top: 6px;
  }
  .tt {
    flex: 1;
    min-width: 0;
  }
  h2 {
    margin: 0;
    font-size: 26px;
    font-weight: 650;
    letter-spacing: -0.022em;
    line-height: 1.2;
    user-select: text;
  }
  h2.big {
    font-size: 30px;
  }
  .title-in {
    width: 100%;
    font-size: 26px;
    font-weight: 650;
    border: 0;
    outline: 0;
    background: var(--hover);
    border-radius: 8px;
    padding: 0 6px;
  }
  .crumbs {
    display: flex;
    align-items: center;
    gap: 2px;
    margin-top: 4px;
    color: var(--dim);
    font-size: 13px;
  }
  .crumbs button:hover {
    color: var(--text);
  }
  .startbtn {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 32px;
    padding: 0 14px;
    border-radius: 16px;
    font-weight: 600;
    font-size: 13px;
    background: var(--hover);
    margin-top: 4px;
    transition: transform 160ms var(--spring);
  }
  .startbtn:hover {
    transform: scale(1.04);
  }
  .startbtn.running {
    background: var(--accent);
    color: var(--accent-ink);
    box-shadow: 0 4px 14px color-mix(in srgb, var(--accent) 40%, transparent);
  }
  .nums {
    display: flex;
    gap: 18px;
    position: relative;
  }
  .num {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
  }
  .cap {
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: var(--dim);
  }
  .v {
    font-size: 19px;
    font-weight: 500;
  }
  .accent {
    color: var(--accent);
  }
  .history {
    position: absolute;
    top: 48px;
    right: 0;
    z-index: 5;
    width: 220px;
    padding: 12px;
    border-radius: 12px;
    background: var(--sheet);
    box-shadow: var(--shadow-3);
    animation: pop 200ms var(--spring);
  }
  .hrow {
    display: flex;
    justify-content: space-between;
    padding: 5px 0;
    font-size: 13px;
    border-bottom: 1px solid var(--line);
  }
  .hrow.total {
    border: 0;
    font-weight: 600;
  }
  .blockline {
    display: flex;
    align-items: center;
    gap: 12px;
    margin: 14px 0 0 36px;
    padding: 8px 8px 8px 14px;
    border-radius: 10px;
    background: color-mix(in srgb, var(--red) 10%, transparent);
    color: var(--red);
    font-size: 13px;
  }
  .blockline span {
    flex: 1;
  }
  .subs {
    margin: 22px 0 0 36px;
  }
  .sh {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 6px;
  }
  .seqtoggle {
    font-size: 12px;
    color: var(--blue);
  }
  .srow {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 34px;
    border-bottom: 1px solid var(--line);
  }
  .n {
    color: var(--dim);
    width: 18px;
  }
  .st {
    flex: 1;
    text-align: left;
    font-size: 13.5px;
  }
  .sdone .st,
  .swait .st {
    color: var(--dim);
  }
  .icon-btn.sm {
    width: 24px;
    height: 24px;
  }
  .stime {
    width: 44px;
    text-align: right;
  }
  .addsub {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 34px;
    color: var(--dim);
  }
  .addsub input {
    flex: 1;
    border: 0;
    outline: 0;
    background: none;
  }
  .notes {
    margin: 22px 0 0 -14px;
    padding: 8px 0 18px;
    border-top: 1px solid var(--line);
    border-bottom: 1px solid var(--line);
  }
  .activity {
    margin-top: 22px;
  }
  .arow {
    display: flex;
    gap: 12px;
    font-size: 13px;
    padding: 6px 0;
  }
  .ad {
    width: 90px;
    color: var(--dim);
    flex: none;
  }
  .ae {
    flex: 1;
    color: var(--sub);
  }
  @keyframes sheet {
    from { transform: translateX(60px); opacity: 0; }
  }
  @keyframes fade {
    from { opacity: 0; }
  }
  @keyframes pop {
    from { opacity: 0; transform: scale(0.97) translateY(-4px); }
  }
</style>
