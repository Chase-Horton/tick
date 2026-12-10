<script lang="ts">
  import { Search, NotebookPen } from '@lucide/svelte';
  import { api } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { useQuery } from '../lib/query.svelte';
  import MiniRow from './MiniRow.svelte';

  let input: HTMLInputElement;
  let text = $state(app.search);
  let debounced = $state(app.search);
  $effect(() => {
    const v = text;
    const id = setTimeout(() => (debounced = app.search = v), 150);
    return () => clearTimeout(id);
  });
  const q = useQuery(() => `search:${debounced}`, () => api.search(debounced));
  $effect(() => input?.focus());
</script>

<div class="sp">
  <label class="box"><Search size={15} /><input bind:this={input} bind:value={text} placeholder="Search tasks and notes" data-search /></label>
  <div class="results">
    {#each q.data?.tasks ?? [] as t (t.id)}<MiniRow {t} />{/each}
    {#each q.data?.notes ?? [] as n (n.id)}
      <button class="note" onclick={() => { app.note = n.id; app.go('notes'); }}><NotebookPen size={14} />{n.title}</button>
    {/each}
    {#if debounced && q.data && !q.data.tasks.length && !q.data.notes.length}<div class="dim empty">No matches.</div>{/if}
  </div>
</div>

<style>
  .sp {
    padding: 14px 12px;
    display: flex;
    flex-direction: column;
    gap: 12px;
    min-height: 0;
    flex: 1;
  }
  .box {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 34px;
    padding: 0 10px;
    border-radius: 9px;
    background: var(--s2);
    box-shadow: var(--shadow-1);
    color: var(--dim);
  }
  .box input {
    flex: 1;
    border: 0;
    outline: 0;
    background: none;
  }
  .results {
    overflow: auto;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .note {
    display: flex;
    gap: 8px;
    align-items: center;
    padding: 8px 10px;
    border-radius: 9px;
    text-align: left;
  }
  .note:hover {
    background: var(--hover);
  }
  .empty {
    padding: 8px;
    font-size: 13px;
  }
</style>
