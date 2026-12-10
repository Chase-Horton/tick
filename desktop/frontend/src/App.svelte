<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from './lib/api';
  import { app, wails } from './lib/app.svelte';
  import { handleKey } from './lib/keys';
  import Nav from './components/Nav.svelte';
  import RightPanel from './components/RightPanel.svelte';
  import Overlays from './components/Overlays.svelte';
  import TaskDetail from './views/TaskDetail.svelte';
  import Today from './views/Today.svelte';
  import Board from './views/Board.svelte';
  import Projects from './views/Projects.svelte';
  import Time from './views/Time.svelte';
  import Notes from './views/Notes.svelte';
  import Focus from './views/Focus.svelte';
  import Planning from './views/Planning.svelte';
  import Shutdown from './views/Shutdown.svelte';
  import Backlog from './views/Backlog.svelte';

  let width = $state(window.innerWidth);
  let edge = $state(false);
  const narrowNav = $derived(width < 1100);
  const overlayPanel = $derived(width < 1280);
  const full = $derived(app.view === 'focus' || app.view === 'plan' || app.view === 'shutdown');

  onMount(() => {
    if (wails) document.documentElement.classList.add('native');
    const media = matchMedia('(prefers-color-scheme: dark)');
    const params = new URLSearchParams(location.search);
    app.setTheme((params.get('theme') as 'light' | 'dark') ?? (media.matches ? 'dark' : 'light'), false);
    media.addEventListener('change', (e) => app.setTheme(e.matches ? 'dark' : 'light', false));
    if (!params.get('theme')) api.getUI('theme').then((v) => (v === 'light' || v === 'dark') && app.setTheme(v, false)).catch(() => {});
    api.getUI('focus_on_start').then((v) => (app.focusOnStart = v !== '0')).catch(() => {});
    if (width < 1280) app.panel = null;
    const v = params.get('view');
    if (v) app.go(v as never);
    app.timer.load();
    app.projects.load();
    app.connect();
  });

  function onkeydown(e: KeyboardEvent) {
    const el = e.target as HTMLElement;
    const typing = el.closest('input, textarea, [contenteditable]');
    if (e.key === 'Escape') {
      if (app.dialog || app.palette || app.help || app.quickAdd || app.filterOpen) return; // overlays close themselves
      if (app.closing !== null) return (app.closing = null);
      if (app.detail) return (app.detail = null);
      if (typing) return el.blur();
      if (full) return app.leave();
      app.select(null);
      return;
    }
    if (app.closing !== null) return (app.closing = null);
    if (app.dialog || app.palette || app.quickAdd) return;
    const ctrl = e.ctrlKey || e.metaKey;
    if (typing && !(ctrl && ['k', 'K', 'A'].includes(e.key))) return;
    if (e.defaultPrevented) return;
    if (handleKey(e)) e.preventDefault();
  }
</script>

<svelte:window bind:innerWidth={width} {onkeydown} onpointermove={(e) => (edge = app.navHidden && e.clientX < 6 ? true : edge && e.clientX < 250)} />

<div class="window" class:full>
  {#if !full && (!app.navHidden || edge)}
    <div class="navwrap" class:floating={app.navHidden} class:narrow={narrowNav && !app.navHidden}><Nav /></div>
  {/if}
  <main class="sheet" class:flush={full}>
    {#if !app.online}<div class="offline" role="alert"><span class="blip"></span>tk serve is offline. Showing the last data, read-only. Retrying every 2 seconds.</div>{/if}
    {#key app.view}
      <div class="view">
        {#if app.view === 'today'}<Today />
        {:else if app.view === 'board'}<Board />
        {:else if app.view === 'projects'}<Projects />
        {:else if app.view === 'time'}<Time />
        {:else if app.view === 'notes'}<Notes />
        {:else if app.view === 'focus'}<Focus />
        {:else if app.view === 'plan'}<Planning />
        {:else if app.view === 'shutdown'}<Shutdown />
        {:else if app.view === 'backlog'}<Backlog />{/if}
      </div>
    {/key}
    {#if app.detail}<TaskDetail id={app.detail} />{/if}
  </main>
  {#if !full}<RightPanel overlay={overlayPanel} />{/if}
</div>
<Overlays />

<style>
  .window {
    display: flex;
    height: 100vh;
    position: relative;
  }
  .navwrap {
    display: flex;
    flex: none;
  }
  .navwrap.floating {
    position: absolute;
    z-index: 30;
    top: 8px;
    bottom: 8px;
    left: 8px;
    border-radius: 14px;
    overflow: hidden;
    box-shadow: var(--shadow-3);
    animation: in 240ms var(--spring);
    background: var(--sheet);
  }
  /* Below 1100 px the nav keeps icons only. */
  .navwrap.narrow :global(.nav) {
    --nav-w: 60px;
  }
  .navwrap.narrow :global(:is(.label, kbd, .sec, .badge, .ok, .count, .brand > span, .brand .hide, .tt, .timer .icon-btn:last-child, .timer.idle span)) {
    display: none;
  }
  .navwrap.narrow :global(.timer) {
    flex-direction: column;
    padding: 8px 0;
    gap: 6px;
  }
  .navwrap.narrow :global(.item) {
    justify-content: center;
    padding: 0;
  }
  .sheet {
    flex: 1;
    min-width: 0;
    position: relative;
    display: flex;
    flex-direction: column;
    background: var(--sheet);
    margin: 8px 0 8px 0;
    border-radius: 14px 0 0 14px;
    box-shadow: var(--shadow-2);
    overflow: hidden;
  }
  .navwrap.floating + .sheet,
  .window > .sheet:first-child {
    border-radius: 0;
    margin: 0;
  }
  .sheet.flush {
    margin: 0;
    border-radius: 0;
    box-shadow: none;
  }
  .view {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    animation: viewin 260ms var(--spring);
  }
  .offline {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 7px 16px;
    font-size: 12.5px;
    font-weight: 500;
    background: color-mix(in srgb, var(--red) 14%, var(--sheet));
    color: var(--red);
    border-bottom: 1px solid var(--line);
  }
  .blip {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--red);
    animation: blink 1.2s infinite;
  }
  @keyframes viewin {
    from { opacity: 0; transform: translateY(6px) scale(0.995); }
  }
  @keyframes in {
    from { transform: translateX(-24px); opacity: 0; }
  }
  @keyframes blink {
    50% { opacity: 0.3; }
  }
</style>
