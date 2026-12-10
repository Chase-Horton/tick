<script lang="ts">
  import type { Task } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { draggable } from '../lib/dnd';
  import { blockedFor, isRed } from '../lib/plan';
  import Circle from './Circle.svelte';
  import Chips from './Chips.svelte';

  /** A compact draggable task row for the backlog, panels, and planning sources. */
  let { t, project = true }: { t: Task; project?: boolean } = $props();
  $effect.pre(() => {
    app.known.set(t.id, t);
  });
</script>

<!-- svelte-ignore a11y_click_events_have_key_events (rows take keys from the global key table) -->
<div
  class="mini"
  class:selected={app.selected === t.id}
  class:waiting={t.state === 'waiting'}
  use:draggable={t}
  onclick={() => app.select(t.id)}
  ondblclick={() => app.openDetail(t)}
  onpointerenter={() => (app.hovered = t.id)}
  onpointerleave={() => app.hovered === t.id && (app.hovered = null)}
  role="row"
  tabindex="-1"
>
  <Circle {t} size={16} />
  <div class="body">
    <div class="name">{t.title}</div>
    {#if isRed(t)}<div class="red">{blockedFor(t, app.today)}{t.block_reason ? ` · ${t.block_reason}` : ''}</div>{/if}
    <div class="chips"><Chips {t} {project} step={false} /></div>
  </div>
</div>

<style>
  .mini {
    display: flex;
    gap: 10px;
    align-items: flex-start;
    padding: 9px 10px;
    border-radius: 10px;
    background: var(--s2);
    box-shadow: var(--shadow-1);
    transition: transform 160ms var(--spring), box-shadow 160ms;
  }
  .mini:hover {
    transform: translateY(-1px);
    box-shadow: var(--shadow-2);
  }
  .selected {
    box-shadow: 0 0 0 1.5px var(--blue), var(--shadow-1);
  }
  .body {
    flex: 1;
    min-width: 0;
  }
  .name {
    font-weight: 500;
    font-size: 13.5px;
    line-height: 1.3;
  }
  .waiting .name {
    color: var(--dim);
  }
  .red {
    color: var(--red);
    font-size: 11.5px;
    margin-top: 2px;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    margin-top: 5px;
  }
  .chips:empty {
    display: none;
  }
</style>
