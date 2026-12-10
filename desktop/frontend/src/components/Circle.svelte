<script lang="ts">
  import { Check, Hourglass, CircleAlert, Play, X } from '@lucide/svelte';
  import type { Task } from '../lib/api';
  import { app } from '../lib/app.svelte';

  let { t, size = 18 }: { t: Task; size?: number } = $props();
  const fading = $derived(app.fading.has(t.id));
  const state = $derived(fading ? 'done' : t.state);
  const label = $derived(state === 'done' ? 'Reopen' : 'Complete');
</script>

<button
  class="circle {state}"
  style="--size:{size}px"
  aria-label={label}
  title={label}
  onclick={(e) => {
    e.stopPropagation();
    app.complete(t);
  }}
>
  {#if state === 'done'}
    <Check size={size * 0.6} strokeWidth={3} />
  {:else if state === 'cancelled'}
    <X size={size * 0.6} strokeWidth={2.5} />
  {:else if state === 'waiting'}
    <Hourglass size={size * 0.62} strokeWidth={2} />
  {:else if state === 'red' || state === 'blocked'}
    <CircleAlert size={size} strokeWidth={1.8} />
  {:else if state === 'running'}
    <Play size={size * 0.5} strokeWidth={0} fill="currentColor" />
  {:else}
    <span class="hover-check"><Check size={size * 0.6} strokeWidth={2.5} /></span>
  {/if}
</button>

<style>
  .circle {
    flex: none;
    width: var(--size);
    height: var(--size);
    border-radius: 50%;
    display: grid;
    place-items: center;
    border: 1.6px solid var(--faint);
    color: var(--dim);
    transition: background 160ms var(--ease), border-color 160ms var(--ease), transform 200ms var(--spring);
  }
  .circle:hover {
    border-color: var(--done);
    color: var(--done);
    transform: scale(1.08);
  }
  .circle:active {
    transform: scale(0.9);
  }
  .hover-check {
    display: grid;
    opacity: 0;
    transition: opacity 120ms;
  }
  .circle:hover .hover-check {
    opacity: 1;
  }
  .done {
    background: var(--done);
    border-color: var(--done);
    color: var(--sheet);
    animation: pop 300ms var(--spring);
  }
  .done:hover {
    color: var(--sheet);
  }
  .running {
    border-color: var(--accent);
    color: var(--accent);
    box-shadow: 0 0 0 3px color-mix(in srgb, var(--accent) 22%, transparent);
  }
  .waiting {
    border-style: dashed;
    color: var(--dim);
  }
  .red,
  .blocked {
    border: 0;
    color: var(--red);
  }
  .cancelled {
    color: var(--dim);
  }
  @keyframes pop {
    0% { transform: scale(0.7); }
    100% { transform: scale(1); }
  }
</style>
