<script lang="ts">
  import { ChevronsLeft, Timer } from '@lucide/svelte';
  import { api } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { useQuery } from '../lib/query.svelte';
  import TaskDetail from './TaskDetail.svelte';
  import Timeline from '../components/Timeline.svelte';

  const q = useQuery(() => `days:focus:${app.today}`, () => api.days(app.today));
  const list = $derived((q.data?.days[0]?.tasks ?? []).filter((t) => !t.children.length));
  $effect(() => {
    app.order = list;
  });
  $effect(() => {
    if (!app.focusTask && list[0]) app.focusTask = list[0].id;
  });
  const i = $derived(list.findIndex((t) => t.id === app.focusTask));
  const next = $derived(list.slice(i + 1).find((t) => t.state !== 'done' && t.state !== 'waiting' && t.state !== 'red' && t.state !== 'blocked'));
  let peek = $state(false);
</script>

<svelte:window onpointermove={(e) => (peek = e.clientX > innerWidth - 12 ? true : peek && e.clientX > innerWidth - 320)} />

<div class="focus">
  <header class="bar">
    <button class="icon-btn" aria-label="Leave focus" title="Leave  Esc" onclick={() => app.leave()}><ChevronsLeft size={18} /></button>
    <span class="tab"><Timer size={14} />Focus</span>
    <span class="grow"></span>
    {#if next}<button class="next" onclick={() => (app.focusTask = next.id)}>up next: <b>{next.title}</b></button>{/if}
  </header>
  <div class="scroll">
    <div class="col">
      {#if app.focusTask}
        {#key app.focusTask}<TaskDetail id={app.focusTask} inline />{/key}
      {:else}
        <div class="empty">Nothing planned for today. Press Esc to go back.</div>
      {/if}
      {#if list.length > 1}<div class="hint dim">↑ ↓ move through today · Space starts or stops · C completes · Esc leaves</div>{/if}
    </div>
  </div>
  {#if peek}<aside class="peek"><Timeline /></aside>{/if}
</div>

<style>
  .focus {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-height: 0;
    position: relative;
    background: radial-gradient(ellipse 80% 60% at 50% 0%, color-mix(in srgb, var(--accent) 6%, transparent), transparent 70%);
  }
  .bar {
    height: 52px;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 0 18px;
    flex: none;
    --wails-draggable: drag;
  }
  .tab {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 28px;
    padding: 0 12px;
    border-radius: 14px;
    background: var(--s2);
    box-shadow: var(--shadow-1);
    font-weight: 600;
    font-size: 13px;
  }
  .grow {
    flex: 1;
  }
  .next {
    color: var(--dim);
    font-size: 13px;
  }
  .next b {
    font-weight: 500;
    color: var(--sub);
  }
  .scroll {
    flex: 1;
    overflow: auto;
  }
  .col {
    width: min(760px, 100% - 48px);
    margin: 0 auto;
    padding: 48px 0 80px;
  }
  .empty {
    color: var(--dim);
    text-align: center;
    margin-top: 20vh;
  }
  .hint {
    margin-top: 40px;
    font-size: 12px;
    text-align: center;
  }
  .peek {
    position: absolute;
    right: 0;
    top: 0;
    bottom: 0;
    width: 300px;
    display: flex;
    background: var(--s1);
    box-shadow: var(--shadow-3);
    animation: slide 260ms var(--spring);
  }
  @keyframes slide {
    from { transform: translateX(40px); opacity: 0; }
  }
</style>
