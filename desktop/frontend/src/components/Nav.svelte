<script lang="ts">
  import { Sun, Columns3, FolderTree, ChartGantt, NotebookPen, Focus, Sunrise, Moon, Inbox, Check, Pause, Play, PanelLeft } from '@lucide/svelte';
  import { app, type View } from '../lib/app.svelte';
  import { dropzone } from '../lib/dnd';
  import { backlogZone, projectZone } from '../lib/zones';
  import { hms } from '../lib/plan';
  import { api } from '../lib/api';
  import { useQuery } from '../lib/query.svelte';
  import Logo from './Logo.svelte';

  const views: { v: View; label: string; key: string; icon: typeof Sun }[] = [
    { v: 'today', label: 'Today', key: 'T', icon: Sun },
    { v: 'board', label: 'Board', key: 'H', icon: Columns3 },
    { v: 'projects', label: 'Projects', key: 'L', icon: FolderTree },
    { v: 'time', label: 'Time', key: 'R', icon: ChartGantt },
    { v: 'notes', label: 'Notes', key: 'N', icon: NotebookPen },
    { v: 'focus', label: 'Focus', key: 'F', icon: Focus },
  ];
  const day = useQuery(() => `days:nav:${app.today}`, () => api.days(app.today));
  $effect(() => {
    if (day.data) app.syncClock(day.data.now, day.data.today);
  });
  const planned = $derived(day.data?.days[0]?.planned ?? false);
  const shut = $derived(day.data?.days[0]?.shutdown ?? false);
  const timer = $derived(app.timer.data);
  const live = $derived(timer ? app.tick(timer.task, timer.task.logged_today, app.timer.at) : 0);
</script>

<nav class="nav">
  <div class="brand">
    <Logo size={22} />
    <span>tk</span>
    <button class="icon-btn hide" title="Hide sidebar  <" aria-label="Hide sidebar" onclick={() => (app.navHidden = true)}><PanelLeft size={15} /></button>
  </div>

  {#each views as item (item.v)}
    <button class="item" class:on={app.view === item.v} aria-label={item.label} title="{item.label}  {item.key}" onclick={() => (item.v === 'focus' ? app.openFocus() : app.go(item.v))}>
      <item.icon size={16} strokeWidth={1.9} /><span class="label">{item.label}</span><kbd>{item.key}</kbd>
    </button>
  {/each}

  <div class="section-label sec">Daily</div>
  <button class="item" class:on={app.view === 'plan'} aria-label="Plan" title="Plan the day  P" onclick={() => app.go('plan')}>
    <Sunrise size={16} strokeWidth={1.9} /><span class="label">Plan</span>
    {#if planned}<span class="ok"><Check size={13} strokeWidth={2.6} /></span>{:else}<span class="badge">START</span>{/if}
  </button>
  <button class="item" class:on={app.view === 'shutdown'} aria-label="Shutdown" title="Shutdown  O" onclick={() => app.go('shutdown')}>
    <Moon size={16} strokeWidth={1.9} /><span class="label">Shutdown</span>
    {#if shut}<span class="ok"><Check size={13} strokeWidth={2.6} /></span>{:else}<kbd>O</kbd>{/if}
  </button>
  <button class="item" class:on={app.view === 'backlog'} aria-label="Backlog" title="Backlog" onclick={() => app.go('backlog')} use:dropzone={backlogZone} data-nav="backlog">
    <Inbox size={16} strokeWidth={1.9} /><span class="label">Backlog</span>
  </button>

  <div class="section-label sec">Projects</div>
  <div class="projects">
    {#each app.projects.data ?? [] as p (p.id)}
      <button
        class="item project"
        class:on={app.filter.project === p.id}
        class:red={p.red}
        use:dropzone={projectZone(() => p.id)}
        onclick={() => (app.filter = app.filter.project === p.id ? {} : { project: p.id })}
        title="Show only {p.name}"
      >
        <span class="dot" style="background:var(--h{p.hue})"></span><span class="label">{p.name}</span><span class="count mono">{p.open}</span>
      </button>
    {/each}
  </div>

  {#if timer}
    <div class="timer" role="status">
      <span class="pulse"></span>
      <button class="tt" onclick={() => app.openFocus(timer.task.id)}>
        <div class="tname">{timer.task.title}</div>
        <div class="mono tclock">{hms(live)}</div>
      </button>
      <button class="icon-btn" title="Pause  Space" aria-label="Pause" onclick={() => app.toggleTimer()}><Pause size={15} /></button>
      <button class="icon-btn" title="Complete" aria-label="Complete running task" onclick={() => app.complete(timer.task)}><Check size={15} /></button>
    </div>
  {:else}
    <div class="timer idle"><Play size={14} /><span>No timer running</span></div>
  {/if}
</nav>

<style>
  .nav {
    width: var(--nav-w);
    flex: none;
    display: flex;
    flex-direction: column;
    gap: 1px;
    padding: 12px 10px 10px;
    background: var(--nav-bg);
    backdrop-filter: blur(40px) saturate(1.4);
    overflow: hidden;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 9px;
    padding: 4px 8px 14px;
    font-weight: 700;
    font-size: 15px;
    letter-spacing: -0.01em;
    --wails-draggable: drag;
  }
  .brand .hide {
    margin-left: auto;
    opacity: 0;
    transition: opacity 120ms;
  }
  .nav:hover .hide {
    opacity: 1;
  }
  .item {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 32px;
    padding: 0 10px;
    border-radius: 8px;
    color: var(--sub);
    font-weight: 500;
    text-align: left;
    transition: background 120ms var(--ease), color 120ms var(--ease);
  }
  .item:hover {
    background: var(--hover);
    color: var(--text);
  }
  .item.on {
    background: var(--press);
    color: var(--text);
  }
  .label {
    flex: 1;
    min-width: 0;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  kbd {
    font-family: var(--font);
    font-size: 11px;
    color: var(--faint);
  }
  .sec {
    padding: 18px 10px 6px;
  }
  .badge {
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.04em;
    padding: 2px 6px;
    border-radius: 6px;
    background: var(--accent);
    color: var(--accent-ink);
  }
  .ok {
    color: var(--done);
    display: grid;
  }
  .projects {
    overflow: auto;
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    gap: 1px;
  }
  .dot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    flex: none;
    margin: 0 3px;
  }
  .count {
    color: var(--dim);
  }
  .red .count {
    color: var(--red);
  }
  .red .dot {
    background: var(--red) !important;
  }
  .timer {
    margin-top: 8px;
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 9px 6px 9px 12px;
    border-radius: 12px;
    background: var(--s2);
    box-shadow: var(--shadow-2);
  }
  .timer.idle {
    color: var(--dim);
    gap: 8px;
    font-size: 12.5px;
    background: transparent;
    box-shadow: none;
    border: 1px dashed var(--line-strong);
  }
  .pulse {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--accent);
    flex: none;
    box-shadow: 0 0 0 0 color-mix(in srgb, var(--accent) 50%, transparent);
    animation: pulse 2s infinite;
    margin-right: 6px;
  }
  .tt {
    flex: 1;
    min-width: 0;
    text-align: left;
  }
  .tname {
    font-weight: 600;
    font-size: 13px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .tclock {
    color: var(--accent);
    font-size: 11.5px;
  }
  @keyframes pulse {
    0% { box-shadow: 0 0 0 0 color-mix(in srgb, var(--accent) 50%, transparent); }
    70% { box-shadow: 0 0 0 7px transparent; }
    100% { box-shadow: 0 0 0 0 transparent; }
  }
</style>
