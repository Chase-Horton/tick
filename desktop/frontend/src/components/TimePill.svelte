<script lang="ts">
  import { Pause } from '@lucide/svelte';
  import type { Task } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { hm, hms, timePill } from '../lib/plan';

  /** logged: seconds for this context (the day, or today). at: when the data arrived. */
  let { t, logged, at }: { t: Task; logged: number; at: number } = $props();
  const running = $derived(t.state === 'running');
  const live = $derived(app.tick(t, logged, at));
  const text = $derived(running ? (t.estimate ? `${hms(live)} / ${hm(t.estimate * 60)}` : hms(live)) : timePill(logged, t.estimate));
</script>

{#if text}
  <button
    class="pill"
    class:running
    title={running ? 'Pause' : 'Logged / estimate'}
    onclick={(e) => {
      e.stopPropagation();
      if (running) app.toggleTimer(t);
    }}
  >
    {#if running}<Pause size={11} fill="currentColor" strokeWidth={0} />{/if}{text}
  </button>
{/if}
