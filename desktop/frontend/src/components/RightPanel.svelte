<script lang="ts">
  import { CalendarClock, Inbox, FolderTree, Search, PanelRight } from '@lucide/svelte';
  import { app, type Panel } from '../lib/app.svelte';
  import Timeline from './Timeline.svelte';
  import BacklogList from './BacklogList.svelte';
  import ProjectsPanel from './ProjectsPanel.svelte';
  import SearchPanel from './SearchPanel.svelte';

  const rail: { p: Panel; label: string; key: string; icon: typeof Inbox }[] = [
    { p: 'timeline', label: 'Timeline', key: 'Shift+C', icon: CalendarClock },
    { p: 'backlog', label: 'Backlog', key: 'Shift+B', icon: Inbox },
    { p: 'projects', label: 'Projects', key: 'Shift+P', icon: FolderTree },
    { p: 'search', label: 'Search', key: 'Ctrl+F', icon: Search },
  ];
  let { overlay = false }: { overlay?: boolean } = $props();
</script>

{#if app.panel}
  <aside class="panel" class:overlay>
    {#if app.panel === 'timeline'}<Timeline />
    {:else if app.panel === 'backlog'}<div class="pad"><div class="ph">Backlog</div><BacklogList dense /></div>
    {:else if app.panel === 'projects'}<ProjectsPanel />
    {:else}<SearchPanel />{/if}
  </aside>
{/if}
<div class="rail">
  {#each rail as r (r.p)}
    <button class="icon-btn" class:on={app.panel === r.p} title="{r.label}  {r.key}" aria-label={r.label} onclick={() => (app.panel = app.panel === r.p ? null : r.p)}>
      <r.icon size={17} strokeWidth={1.8} />
    </button>
  {/each}
  <div class="grow"></div>
  <button class="icon-btn" title="Hide panel  >" aria-label="Toggle panel" onclick={() => (app.panel = app.panel ? null : 'timeline')}><PanelRight size={16} /></button>
</div>

<style>
  .panel {
    width: var(--panel-w);
    flex: none;
    background: var(--s1);
    border-left: 1px solid var(--line);
    display: flex;
    flex-direction: column;
    min-height: 0;
    animation: slide 260ms var(--spring);
  }
  .panel.overlay {
    position: absolute;
    right: var(--rail-w);
    top: 0;
    bottom: 0;
    z-index: 20;
    box-shadow: var(--shadow-3);
  }
  .pad {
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
  .rail {
    width: var(--rail-w);
    flex: none;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    padding: 12px 0;
    background: var(--s1);
    border-left: 1px solid var(--line);
  }
  .rail .icon-btn {
    width: 32px;
    height: 32px;
    border-radius: 9px;
  }
  .rail .on {
    background: var(--s2);
    color: var(--text);
    box-shadow: var(--shadow-1);
  }
  .grow {
    flex: 1;
  }
  @keyframes slide {
    from { transform: translateX(16px); opacity: 0; }
  }
</style>
