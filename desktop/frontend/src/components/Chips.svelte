<script lang="ts">
  import { AlignLeft, CalendarClock, CalendarDays } from '@lucide/svelte';
  import type { Task } from '../lib/api';
  import AzChip from './AzChip.svelte';
  import { app } from '../lib/app.svelte';
  import { dueChip, shortDay } from '../lib/plan';

  let { t, project = true, tags = true, step = true, planned = false, rollover = false, meta = true, az = true }: {
    t: Task; project?: boolean; tags?: boolean; step?: boolean; planned?: boolean; rollover?: boolean; meta?: boolean; az?: boolean;
  } = $props();
  const pri = { h: 'var(--red)', m: 'var(--yellow)', l: 'var(--blue)' };
  const tone = { red: 'var(--red)', yellow: 'var(--yellow)', dim: 'var(--dim)' };
  const due = $derived(t.due && t.state !== 'done' ? dueChip(t.due, app.today) : null);
</script>

{#if step && t.step}<span class="chip plain mono" style="--c:var(--dim)">{t.step.n}. of {t.step.of}</span>{/if}
{#if rollover && t.planned && t.planned < app.today}<span class="chip" style="--c:var(--dim)">from {shortDay(t.planned)}</span>{/if}
{#if meta && t.priority}<span class="chip mono" style="--c:{pri[t.priority]}">!{t.priority}</span>{/if}
{#if meta && due}<span class="chip" style="--c:{tone[due.tone]}"><CalendarClock size={12} />{due.text}</span>{/if}
{#if planned && t.planned}<span class="chip" style="--c:var(--dim)"><CalendarDays size={12} />{shortDay(t.planned)}</span>{/if}
{#if project}<span class="chip" style="--c:var(--h{t.hue})"><span class="hash">#</span>{t.project_name}</span>{/if}
{#if tags}{#each t.tags as tag (tag)}<span class="chip plain" style="--c:var(--dim)">#{tag}</span>{/each}{/if}
{#if az}<AzChip {t} />{/if}
{#if t.has_text}<span class="mark" title="Has notes"><AlignLeft size={13} /></span>{/if}

<style>
  .hash {
    opacity: 0.6;
    margin-right: -2px;
  }
  .mark {
    display: inline-grid;
    color: var(--dim);
  }
</style>
