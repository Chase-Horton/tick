<script lang="ts">
  import { api } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { useQuery } from '../lib/query.svelte';
  import { dropzone } from '../lib/dnd';
  import { backlogZone } from '../lib/zones';
  import { backlogGroups } from '../lib/plan';
  import { visible } from '../lib/filter.svelte';
  import MiniRow from './MiniRow.svelte';

  /** all: include red and waiting tasks. Planning leaves them out, as `tk next` does. */
  let { all = true, dense = false, publish = false }: { all?: boolean; dense?: boolean; publish?: boolean } = $props();
  const q = useQuery(() => `backlog:${all}`, () => api.backlog(all));
  const groups = $derived(backlogGroups(visible(q.data ?? []), app.today));
  $effect(() => {
    if (publish) app.order = groups.flatMap((g) => g.tasks);
  });
</script>

<div class="backlog" class:dense use:dropzone={backlogZone} data-drop-backlog>
  {#each groups as g (g.name)}
    <div class="gh section-label" class:overdue={g.name === 'Overdue'}>{g.name}<span class="n">{g.tasks.length}</span></div>
    <div class="list">
      {#each g.tasks as t (t.id)}<MiniRow {t} />{/each}
    </div>
  {:else}
    <div class="empty">{q.data ? 'The backlog is empty.' : ''}</div>
  {/each}
</div>

<style>
  .backlog {
    min-height: 120px;
    border-radius: 12px;
  }
  .gh {
    display: flex;
    gap: 8px;
    padding: 14px 4px 8px;
  }
  .gh:first-child {
    padding-top: 2px;
  }
  .overdue {
    color: var(--red);
  }
  .n {
    color: var(--faint);
  }
  .list {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .empty {
    color: var(--dim);
    padding: 12px 4px;
    font-size: 13px;
  }
</style>
