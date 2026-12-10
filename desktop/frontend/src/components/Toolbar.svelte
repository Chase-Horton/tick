<script lang="ts">
  import type { Snippet } from 'svelte';
  import { ChevronLeft, ChevronRight, ListFilter, List, Columns3, PanelLeft } from '@lucide/svelte';
  import { app } from '../lib/app.svelte';

  let { title, prev, next, switcher = false, children }: {
    title: string; prev?: () => void; next?: () => void; switcher?: boolean; children?: Snippet;
  } = $props();
  const filtered = $derived(Boolean(app.filter.project || app.filter.tag));
</script>

<header class="toolbar">
  {#if app.navHidden}<button class="icon-btn" title="Show sidebar  >" aria-label="Show sidebar" onclick={() => (app.navHidden = false)}><PanelLeft size={16} /></button>{/if}
  {#if prev}<button class="icon-btn" aria-label="Previous" title="Previous  Shift+Left" onclick={prev}><ChevronLeft size={17} /></button>{/if}
  <div class="title">{title}</div>
  {#if next}<button class="icon-btn" aria-label="Next" title="Next  Shift+Right" onclick={next}><ChevronRight size={17} /></button>{/if}
  <div class="spacer"></div>
  {@render children?.()}
  <button class="btn" class:on={filtered} onclick={() => (app.filterOpen = !app.filterOpen)} title="Filter  Shift+F">
    <ListFilter size={15} />{filtered ? (app.filter.tag ? `#${app.filter.tag}` : app.project(app.filter.project ?? '')?.name) : 'Filter'}
  </button>
  {#if switcher}
    <div class="seg">
      <button class="btn" class:on={app.view === 'today'} onclick={() => app.go('today')} title="List  T"><List size={14} />List</button>
      <button class="btn" class:on={app.view === 'board'} onclick={() => app.go('board')} title="Board  H"><Columns3 size={14} />Board</button>
    </div>
  {/if}
</header>

<style>
  .toolbar {
    height: 52px;
    flex: none;
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 0 16px 0 20px;
    --wails-draggable: drag;
  }
  .toolbar :global(button) {
    --wails-draggable: no-drag;
  }
  .title {
    font-weight: 600;
    font-size: 14px;
    padding: 0 6px;
    min-width: 0;
    white-space: nowrap;
  }
  .spacer {
    flex: 1;
  }
</style>
