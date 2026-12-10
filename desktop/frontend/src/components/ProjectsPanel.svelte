<script lang="ts">
  import { ChevronRight } from '@lucide/svelte';
  import { api, type Task } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { Query } from '../lib/query.svelte';
  import MiniRow from './MiniRow.svelte';

  let open = $state<Record<string, boolean>>({});
  const trees = new Map<string, Query<{ tasks: Task[] }>>();
  function tree(id: string) {
    if (!trees.has(id)) {
      const q = new Query(() => api.tree(id));
      q.load();
      trees.set(id, q);
    }
    return trees.get(id)!;
  }
  // Refresh open trees whenever project counts change.
  $effect(() => {
    app.projects.data;
    for (const [id, q] of trees) if (open[id]) q.load();
  });
</script>

<div class="pp">
  <div class="ph">Projects</div>
  {#each app.projects.data ?? [] as p (p.id)}
    <button class="proj" onclick={() => (open[p.id] = !open[p.id])} style="--c:var(--h{p.hue})">
      <span class="chev" class:open={open[p.id]}><ChevronRight size={14} /></span>
      <span class="dot"></span>{p.name}<span class="mono n">{p.open}</span>
    </button>
    {#if open[p.id]}
      <div class="tasks">
        {#each (tree(p.id).data?.tasks ?? []).filter((t) => !t.children.length && t.state !== 'done') as t (t.id)}
          <MiniRow {t} project={false} />
        {/each}
      </div>
    {/if}
  {/each}
</div>

<style>
  .pp {
    padding: 14px 12px;
    overflow: auto;
    flex: 1;
  }
  .ph {
    font-weight: 600;
    font-size: 13px;
    color: var(--sub);
    padding: 2px 4px 10px;
  }
  .proj {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    height: 34px;
    padding: 0 6px;
    border-radius: 8px;
    font-weight: 600;
    font-size: 13px;
  }
  .proj:hover {
    background: var(--hover);
  }
  .chev {
    display: grid;
    color: var(--dim);
    transition: transform 200ms var(--spring);
  }
  .chev.open {
    transform: rotate(90deg);
  }
  .dot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    background: var(--c);
  }
  .n {
    margin-left: auto;
    color: var(--dim);
  }
  .tasks {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: 4px 0 10px 8px;
  }
</style>
