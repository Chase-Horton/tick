<script lang="ts">
  import { SquareKanban } from '@lucide/svelte';
  import type { Task } from '../lib/api';
  import { app } from '../lib/app.svelte';

  let { t }: { t: Task } = $props();
</script>

{#if t.az}
  <button class="chip az mono" style="--c:var(--dim)" title="Open in Azure Boards" onclick={(e) => { e.stopPropagation(); app.openCard(t); }} onpointerdown={(e) => e.stopPropagation()}>
    <SquareKanban size={12} />#{t.az.card}
  </button>
{/if}

<style>
  .az {
    border: none;
    cursor: pointer;
    font: inherit;
    font-size: 12px;
  }
  .az:hover {
    color: var(--text);
  }
</style>
