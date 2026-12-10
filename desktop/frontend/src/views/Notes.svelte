<script lang="ts">
  import { NotebookPen, Plus, ChevronDown, Trash2 } from '@lucide/svelte';
  import { api, type Note } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { useQuery } from '../lib/query.svelte';
  import { shortMonthDay, toDate } from '../lib/plan';
  import Toolbar from '../components/Toolbar.svelte';
  import Editor from '../components/Editor.svelte';

  let project = $state<string>('');
  const q = useQuery(() => `notes:${project}`, () => api.notes(project || undefined));
  const notes = $derived(q.data ?? []);
  $effect(() => {
    if (!app.note && notes[0]) app.note = notes[0].id;
  });
  const cur = $derived(notes.find((n) => n.id === app.note));
  /** A note created here and left without text is deleted, as `tk note` does. */
  let fresh = $state<string | null>(null);

  async function pickProject() {
    const v = await app.choose('Show notes for', [{ label: 'All projects', value: '*' }, ...(app.projects.data ?? []).map((p) => ({ label: p.name, value: p.id, hue: p.hue }))]);
    if (v !== null) {
      project = v === '*' ? '' : v;
      app.note = null;
    }
  }

  async function create() {
    const pid = project || app.projects.data?.[0]?.id;
    if (!pid) return;
    await leave();
    const n = await app.write(() => api.createNote(pid, ''));
    if (n) {
      fresh = n.id;
      app.note = n.id;
      requestAnimationFrame(() => (document.querySelector('[data-editor]') as HTMLTextAreaElement | null)?.focus());
    }
  }

  async function leave() {
    const id = fresh;
    fresh = null;
    if (!id) return;
    const f = await api.noteFile(id).catch(() => null);
    if (f && f.text.replace(/^#\s*/, '').trim() === '') await app.write(() => api.deleteNote(id));
  }

  async function open(n: Note) {
    if (n.id === app.note) return;
    await leave();
    app.note = n.id;
  }

  async function remove(n: Note) {
    if (await app.confirm(`Delete "${n.title || 'Untitled'}"?`, 'Delete note')) {
      await app.write(() => api.deleteNote(n.id));
      app.note = null;
    }
  }
  $effect(() => () => void leave());
  const pname = (id: string) => app.project(id);
</script>

<Toolbar title="Notes">
  <button class="btn" onclick={pickProject}>{#if project}<span class="dot" style="background:var(--h{pname(project)?.hue ?? 0})"></span>{pname(project)?.name}{:else}All projects{/if}<ChevronDown size={14} /></button>
  <button class="btn" onclick={create}><Plus size={14} />Note</button>
</Toolbar>

<div class="notes">
  <aside class="list">
    {#each notes as n (n.id)}
      <button class="item" class:on={n.id === app.note} onclick={() => open(n)}>
        <NotebookPen size={15} />
        <span class="nt">{n.title || 'Untitled'}</span>
        <span class="nd">{shortMonthDay(toDate(new Date(n.updated)))}</span>
      </button>
    {:else}
      <div class="dim empty">{q.data ? 'No notes yet.' : ''}</div>
    {/each}
  </aside>
  <section class="pane">
    {#if cur}
      <div class="ph">
        <span class="dot" style="background:var(--h{pname(cur.project)?.hue ?? 0})"></span><span class="dim">{pname(cur.project)?.name}</span>
        <span class="grow"></span>
        <button class="icon-btn" aria-label="Delete note" onclick={() => remove(cur)}><Trash2 size={15} /></button>
      </div>
      {#key cur.id}<Editor kind="note" id={cur.id} minLines={20} />{/key}
    {:else}
      <div class="dim empty">Pick a note, or make one with + Note.</div>
    {/if}
  </section>
</div>

<style>
  .notes {
    flex: 1;
    display: flex;
    min-height: 0;
    padding: 0 20px 20px;
    gap: 16px;
  }
  .list {
    width: 280px;
    flex: none;
    overflow: auto;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .item {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 38px;
    padding: 0 12px;
    border-radius: 9px;
    color: var(--sub);
    text-align: left;
  }
  .item:hover {
    background: var(--hover);
  }
  .item.on {
    background: var(--s2);
    color: var(--text);
    box-shadow: var(--shadow-1);
  }
  .nt {
    flex: 1;
    font-weight: 500;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .nd {
    font-size: 12px;
    color: var(--dim);
  }
  .pane {
    flex: 1;
    min-width: 0;
    overflow: auto;
    background: var(--s2);
    border-radius: 14px;
    box-shadow: var(--shadow-1);
    padding: 12px 18px 30px 4px;
  }
  .ph {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 0 0 8px 18px;
    font-size: 13px;
  }
  .grow {
    flex: 1;
  }
  .dot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
  }
  .empty {
    padding: 16px;
    font-size: 13px;
  }
</style>
