<script lang="ts">
  import { Check, Play, Pause, ArrowRight, Hourglass } from '@lucide/svelte';
  import { api, type Task } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { draggable } from '../lib/dnd';
  import { useQuery } from '../lib/query.svelte';
  import { blockedFor, dueChip, hm, isRed } from '../lib/plan';
  import Circle from './Circle.svelte';
  import Chips from './Chips.svelte';
  import TimePill from './TimePill.svelte';

  let { t, logged, at, crumb = false }: { t: Task; logged: number; at: number; crumb?: boolean } = $props();
  const running = $derived(t.state === 'running');
  const red = $derived(isRed(t));
  const done = $derived(t.state === 'done' || t.state === 'cancelled');
  const pri = { h: 'var(--red)', m: 'var(--yellow)', l: 'var(--blue)' };
  const tone = { red: 'var(--red)', yellow: 'var(--yellow)', dim: 'var(--dim)' };
  const due = $derived(t.due && !done ? dueChip(t.due, app.today) : null);
  // Children show as a checklist, so a parent card reads its subtasks.
  const kids = useQuery(() => `task:${t.id}:${t.children.length}`, () => (t.children.length ? api.task(t.id) : Promise.resolve(null)));
  const open = $derived((kids.data?.children ?? []).filter((c) => c.state !== 'done' && c.state !== 'cancelled'));
  const shown = $derived((kids.data?.children ?? []).slice(0, 5));
  $effect.pre(() => {
    app.known.set(t.id, t);
  });
</script>

<!-- svelte-ignore a11y_click_events_have_key_events (cards take keys from the global key table) -->
<div
  class="card"
  class:running
  class:red
  class:done
  class:crumb
  class:selected={app.selected === t.id}
  class:fading={app.fading.has(t.id)}
  use:draggable={t}
  onclick={() => app.select(t.id)}
  ondblclick={() => app.openDetail(t)}
  onpointerenter={() => (app.hovered = t.id)}
  onpointerleave={() => app.hovered === t.id && (app.hovered = null)}
  role="row"
  tabindex="-1"
>
  {#if crumb}
    <div class="title">{t.title}</div>
    <div class="foot"><span class="dim small">worked on</span><span class="pill">{hm(logged)}</span></div>
  {:else}
    {#if due || t.priority || logged || t.estimate}
      <div class="top">
        {#if due}<span class="chip" style="--c:{tone[due.tone]}">{due.text}</span>{/if}
        {#if t.priority}<span class="chip mono" style="--c:{pri[t.priority]}">!{t.priority}</span>{/if}
        <span class="grow"></span>
        <TimePill {t} {logged} {at} />
      </div>
    {/if}
    <div class="title">{t.title}</div>
    {#if red}<div class="blk"><span class="r">{blockedFor(t, app.today)}</span> {t.block_reason ?? ''}</div>{/if}
    {#if t.step}<div class="dim small">step {t.step.n} of {t.step.of}{t.parent_title ? ` · ${t.parent_title}` : ''}</div>{/if}
    {#if shown.length}
      <ul class="kids">
        {#each shown as c, i (c.id)}
          <li class:cdone={c.state === 'done'} class:cwait={c.state === 'waiting'}>
            {#if t.sequential}<span class="mono n">{i + 1}.</span>{/if}
            {#if c.state === 'waiting'}<Hourglass size={12} />{:else}<Circle t={c} size={14} />{/if}
            <button class="kt" onclick={(e) => { e.stopPropagation(); app.openDetail(c); }}>{c.title}</button>
            {#if c.state !== 'done' && c.state !== 'waiting'}<button class="kplay" aria-label="Start {c.title}" onclick={(e) => { e.stopPropagation(); app.toggleTimer(c); }}><Play size={11} /></button>{/if}
          </li>
        {/each}
        {#if open.length > 5}<li class="dim small">+{open.length - 5} more</li>{/if}
      </ul>
    {/if}
    <div class="foot">
      <Circle {t} size={18} />
      <div class="chips"><Chips {t} step={false} meta={false} /></div>
    </div>
    <div class="actions">
      {#if !done}
        <button class="act" title="Complete" aria-label="Complete" onclick={(e) => { e.stopPropagation(); app.complete(t); }}><Check size={13} /></button>
        <button class="act" title={running ? 'Pause' : 'Start'} aria-label={running ? 'Pause' : 'Start'} onclick={(e) => { e.stopPropagation(); app.toggleTimer(t); }}>{#if running}<Pause size={12} />{:else}<Play size={12} />{/if}</button>
      {/if}
      <button class="act" title="Open" aria-label="Open" onclick={(e) => { e.stopPropagation(); app.openDetail(t); }}><ArrowRight size={13} /></button>
    </div>
  {/if}
</div>

<style>
  .card {
    position: relative;
    background: var(--s2);
    border-radius: 11px;
    padding: 11px 12px 10px;
    box-shadow: var(--shadow-1);
    display: flex;
    flex-direction: column;
    gap: 6px;
    transition: transform 180ms var(--spring), box-shadow 180ms var(--ease), opacity 300ms var(--ease);
  }
  .card:hover {
    transform: translateY(-1px);
    box-shadow: var(--shadow-2);
  }
  .selected {
    box-shadow: 0 0 0 1.5px var(--blue), var(--shadow-1);
  }
  .running {
    box-shadow: inset 3px 0 0 var(--accent), 0 0 0 1px color-mix(in srgb, var(--accent) 35%, transparent), 0 6px 20px color-mix(in srgb, var(--accent) 14%, transparent);
    background: color-mix(in srgb, var(--accent) 7%, var(--s2));
  }
  .red {
    box-shadow: inset 3px 0 0 var(--red), var(--shadow-1);
  }
  .done {
    opacity: 0.55;
  }
  .done .title {
    color: var(--dim);
  }
  .fading {
    opacity: 0.3;
    transform: scale(0.98);
  }
  .crumb {
    opacity: 0.6;
    background: transparent;
    box-shadow: inset 0 0 0 1px var(--line-strong);
  }
  .top {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  .grow {
    flex: 1;
  }
  .title {
    font-size: 14.5px;
    font-weight: 500;
    line-height: 1.32;
    letter-spacing: -0.005em;
    display: -webkit-box;
    -webkit-line-clamp: 3;
    line-clamp: 3;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }
  .small {
    font-size: 12px;
  }
  .blk {
    font-size: 12px;
    color: var(--dim);
  }
  .blk .r {
    color: var(--red);
    font-weight: 500;
  }
  .kids {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 3px;
  }
  .kids li {
    display: flex;
    align-items: center;
    gap: 7px;
    font-size: 13px;
    min-height: 22px;
  }
  .kids .n {
    color: var(--dim);
    width: 14px;
  }
  .kt {
    flex: 1;
    text-align: left;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .kt:hover {
    text-decoration: underline;
    text-decoration-color: var(--faint);
  }
  .cdone .kt,
  .cwait {
    color: var(--dim);
  }
  .kplay {
    opacity: 0;
    color: var(--dim);
    display: grid;
  }
  li:hover .kplay {
    opacity: 1;
  }
  .foot {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-top: 2px;
  }
  .chips {
    flex: 1;
    display: flex;
    gap: 4px;
    justify-content: flex-end;
    flex-wrap: wrap;
  }
  .actions {
    position: absolute;
    left: 10px;
    bottom: 8px;
    display: flex;
    gap: 5px;
    padding-right: 10px;
    background: var(--s2);
    opacity: 0;
    transform: translateY(3px);
    transition: opacity 120ms, transform 180ms var(--spring);
    pointer-events: none;
  }
  .running .actions {
    background: color-mix(in srgb, var(--accent) 7%, var(--s2));
  }
  .card:hover .actions {
    opacity: 1;
    transform: none;
    pointer-events: auto;
  }
  .act {
    width: 24px;
    height: 24px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    color: var(--sub);
    background: var(--s2);
    box-shadow: var(--shadow-1), 0 0 0 1px var(--line);
    transition: transform 160ms var(--spring);
  }
  .act:hover {
    transform: scale(1.1);
    color: var(--text);
  }
</style>
