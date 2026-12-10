<script lang="ts">
  import { Check, Play, Pause, ArrowRight } from '@lucide/svelte';
  import type { Task } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { draggable } from '../lib/dnd';
  import { blockedFor, isRed } from '../lib/plan';
  import Circle from './Circle.svelte';
  import AzChip from './AzChip.svelte';
  import Chips from './Chips.svelte';
  import TimePill from './TimePill.svelte';

  let { t, gutter = '', projected = false, logged, at, compact = false }: {
    t: Task; gutter?: string; projected?: boolean; logged: number; at: number; compact?: boolean;
  } = $props();
  const running = $derived(t.state === 'running');
  const red = $derived(isRed(t));
  const done = $derived(t.state === 'done' || t.state === 'cancelled');
  $effect.pre(() => {
    app.known.set(t.id, t);
  });
</script>

<!-- svelte-ignore a11y_click_events_have_key_events (rows take keys from the global key table) -->
<div
  class="row"
  class:running
  class:red
  class:done
  class:waiting={t.state === 'waiting'}
  class:selected={app.selected === t.id}
  class:fading={app.fading.has(t.id)}
  class:compact
  use:draggable={t}
  onclick={() => app.select(t.id)}
  ondblclick={() => app.openDetail(t)}
  onpointerenter={() => (app.hovered = t.id)}
  onpointerleave={() => app.hovered === t.id && (app.hovered = null)}
  role="row"
  tabindex="-1"
>
  {#if !compact}<div class="gutter mono" class:projected>{gutter}</div>{/if}
  <div class="cell">
    <Circle {t} />
    <div class="title">
      <div class="nameline"><div class="name">{t.title}</div><AzChip {t} /></div>
      {#if red}
        <div class="sub red-text">{blockedFor(t, app.today)}{t.block_reason ? ` · ${t.block_reason}` : ''}</div>
      {:else if t.parent_title}
        <div class="sub">└ {t.parent_title}</div>
      {/if}
    </div>
    <!-- The card chip sits by the title: the hover actions cover the end of the chips. -->
    <div class="meta"><Chips {t} rollover az={false} /></div>
    <div class="actions">
      {#if !done}
        <button class="act" title="Complete" aria-label="Complete" onclick={(e) => { e.stopPropagation(); app.complete(t); }}><Check size={14} /></button>
        <button class="act" title={running ? 'Pause' : 'Start'} aria-label={running ? 'Pause' : 'Start'} onclick={(e) => { e.stopPropagation(); app.toggleTimer(t); }}>
          {#if running}<Pause size={13} />{:else}<Play size={13} />{/if}
        </button>
      {/if}
      <button class="act" title="Open" aria-label="Open" onclick={(e) => { e.stopPropagation(); app.openDetail(t); }}><ArrowRight size={14} /></button>
    </div>
    <div class="time"><TimePill {t} {logged} {at} /></div>
  </div>
</div>

<style>
  .row {
    position: relative;
    display: flex;
    align-items: stretch;
    height: 52px;
    transition: opacity 300ms var(--ease), transform 300ms var(--ease);
  }
  .compact {
    height: 46px;
  }
  .gutter {
    position: absolute;
    left: -64px;
    width: 64px;
    padding-right: 14px;
    text-align: right;
    top: 50%;
    transform: translateY(-50%);
    color: var(--dim);
    font-size: 11.5px;
  }
  .projected {
    color: var(--faint);
  }
  .running .gutter {
    color: var(--accent);
    font-weight: 600;
  }
  .cell {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 0 14px 0 16px;
    border-top: 1px solid var(--line);
    transition: background 120ms var(--ease);
    position: relative;
  }
  .row:first-child .cell {
    border-top-color: transparent;
    border-radius: 12px 12px 0 0;
  }
  .row:last-child .cell {
    border-radius: 0 0 12px 12px;
  }
  .row:only-child .cell {
    border-radius: 12px;
  }
  .cell {
    --rowbg: var(--s2);
    background: var(--rowbg);
  }
  .row:hover .cell {
    --rowbg: color-mix(in srgb, var(--text) 4%, var(--s2));
  }
  .running .cell {
    box-shadow: inset 3px 0 0 var(--accent);
    --rowbg: color-mix(in srgb, var(--accent) 7%, var(--s2));
  }
  .selected .cell {
    --rowbg: color-mix(in srgb, var(--blue) 10%, var(--s2)) !important;
  }
  .red .cell {
    box-shadow: inset 3px 0 0 var(--red);
  }
  .title {
    flex: 1;
    min-width: 0;
  }
  .nameline {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }
  .name {
    min-width: 0;
    font-size: 14.5px;
    font-weight: 500;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    letter-spacing: -0.005em;
  }
  .sub {
    font-size: 12px;
    color: var(--dim);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    margin-top: 1px;
  }
  .red-text {
    color: var(--red);
  }
  .waiting .name,
  .done .name {
    color: var(--dim);
  }
  .done {
    opacity: 0.6;
  }
  .fading {
    opacity: 0.35;
    transform: translateX(6px);
  }
  .meta {
    display: flex;
    align-items: center;
    gap: 6px;
    flex: none;
  }
  .time {
    flex: none;
    min-width: 92px;
    display: flex;
    justify-content: flex-end;
  }
  .actions {
    position: absolute;
    right: 118px;
    top: 50%;
    margin-top: -13px;
    padding-left: 28px;
    background: linear-gradient(to right, transparent, var(--rowbg) 24px);
    display: flex;
    gap: 6px;
    opacity: 0;
    pointer-events: none;
    transform: translateX(4px);
    transition: opacity 120ms var(--ease), transform 160ms var(--spring);
  }
  .row:hover .actions {
    opacity: 1;
    transform: none;
    pointer-events: auto;
  }
  .act {
    width: 26px;
    height: 26px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    color: var(--sub);
    background: var(--s2);
    box-shadow: var(--shadow-1);
    transition: transform 160ms var(--spring), color 120ms;
  }
  .act:hover {
    color: var(--text);
    transform: scale(1.08);
  }
  /* Narrow main view: chips drop to a second line, then only the project stays. */
  @container main (max-width: 720px) {
    .row { height: auto; min-height: 52px; }
    .cell { flex-wrap: wrap; padding-top: 8px; padding-bottom: 8px; row-gap: 4px; }
    .title { flex-basis: calc(100% - 140px); }
    .meta { order: 5; flex-basis: 100%; padding-left: 30px; }
  }
</style>
