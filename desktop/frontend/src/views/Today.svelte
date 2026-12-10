<script lang="ts">
  import { Plus, ArrowUpDown } from '@lucide/svelte';
  import { api, type Task } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { useQuery } from '../lib/query.svelte';
  import { dropzone } from '../lib/dnd';
  import { dayZone } from '../lib/zones';
  import { addDays, clock, dayName, monthDay, progress, projectStarts, workloadPill, hm } from '../lib/plan';
  import { visible } from '../lib/filter.svelte';
  import { onAdd } from '../lib/keys';
  import Toolbar from '../components/Toolbar.svelte';
  import TaskRow from '../components/TaskRow.svelte';

  const q = useQuery(() => `days:${app.date}`, () => api.days(app.date));
  const firstSession = useQuery(() => `sessions:${app.date}`, () => api.sessions(app.date));
  const day = $derived(q.data?.days[0]);
  const tasks = $derived(visible(day?.tasks ?? []));
  const done = $derived(visible(day?.done ?? []));
  let title = $state('');
  let input: HTMLInputElement;

  $effect(() => {
    if (q.data) {
      app.syncClock(q.data.now, q.data.today);
      app.threshold = q.data.threshold;
    }
  });
  $effect(() => {
    app.order = [...tasks, ...done];
  });

  const isToday = $derived(app.date === app.today);
  const starts = $derived(isToday ? projectStarts(tasks, app.now, app.timer.data ?? null) : new Map());
  const firstStart = $derived.by(() => {
    const m = new Map<string, string>();
    for (const s of firstSession.data ?? []) if (!m.has(s.task)) m.set(s.task, s.start);
    return m;
  });
  const pill = $derived(day ? workloadPill(day, app.threshold, app.pillMode) : null);

  function gutter(t: Task): { text: string; projected: boolean } {
    if (t.state === 'running' && app.timer.data) return { text: clock(app.timer.data.started), projected: false };
    const s = firstStart.get(t.id);
    if (s && (t.state === 'done' || !starts.has(t.id))) return { text: clock(s), projected: false };
    const p = starts.get(t.id);
    return p ? { text: '~' + clock(p), projected: true } : { text: '', projected: false };
  }

  async function add(e: SubmitEvent) {
    e.preventDefault();
    const text = title.trim();
    if (!text) return;
    title = '';
    await app.write(() => api.create({ text, planned: app.date }));
  }

  async function sortDay() {
    const rank = (t: Task) => ({ h: 0, m: 1, l: 2 })[t.priority ?? 'l'] + (t.priority ? 0 : 1);
    const ids = [...(day?.tasks ?? [])].sort((a, b) => rank(a) - rank(b) || (a.due ?? '9').localeCompare(b.due ?? '9')).map((t) => t.id);
    await app.write(() => api.setOrder(app.date, ids));
    app.toast('Sorted by priority, then due date.');
  }

  const label = $derived(isToday ? 'Today' : app.date === addDays(app.today, 1) ? 'Tomorrow' : app.date === addDays(app.today, -1) ? 'Yesterday' : monthDay(app.date));
  $effect(() => {
    onAdd(() => input?.focus());
    return () => onAdd(null);
  });
</script>

<Toolbar title={label} prev={() => app.moveDate(-1)} next={() => app.moveDate(1)} switcher />

<div class="scroll">
  <div class="page">
    <header class="head">
      <h1>{dayName(app.date)}</h1>
      <div class="date">{monthDay(app.date)}</div>
      <div class="bar"><i style="width:{day ? progress(day) * 100 : 0}%"></i></div>
    </header>

    <form class="add" onsubmit={add}>
      <Plus size={18} />
      <input bind:this={input} bind:value={title} data-add-task placeholder="Add task" aria-label="Add task" />
      <button type="button" class="icon-btn" title="Sort" aria-label="Sort" onclick={sortDay}><ArrowUpDown size={15} /></button>
      {#if pill?.text}
        <button type="button" class="pill {pill.load}" title="Logged / estimated. Click to switch." onclick={() => (app.pillMode = app.pillMode === 'logged' ? 'remaining' : 'logged')}>{pill.text}</button>
      {/if}
    </form>

    <section class="group" use:dropzone={dayZone(() => app.date, () => day?.tasks ?? [])} data-day={app.date}>
      {#each tasks as t (t.id)}
        {@const g = gutter(t)}
        <TaskRow {t} gutter={g.text} projected={g.projected} logged={t.logged_day ?? 0} at={q.at} />
      {:else}
        <div class="empty">{q.data ? 'Nothing planned. Drag from the backlog or type above.' : ''}</div>
      {/each}
    </section>

    {#if day?.breadcrumbs.length}
      <div class="divider section-label">Worked on</div>
      <section class="group crumbs">
        {#each day.breadcrumbs as c (c.task.id)}
          <div class="crumb"><span>{c.task.title}</span><span class="pill">{hm(c.logged)}</span></div>
        {/each}
      </section>
    {/if}

    {#if done.length}
      <div class="divider section-label">Done</div>
      <section class="group">
        {#each done as t (t.id)}
          <TaskRow {t} gutter={gutter(t).text} logged={t.logged_day ?? 0} at={q.at} />
        {/each}
      </section>
    {/if}
  </div>
</div>

<style>
  .scroll {
    flex: 1;
    overflow: auto;
    container: main / inline-size;
  }
  .page {
    max-width: 860px;
    margin: 0 auto;
    padding: 12px 40px 80px 104px;
  }
  .head {
    padding: 12px 0 16px;
  }
  h1 {
    margin: 0;
    font-size: 26px;
    font-weight: 700;
    letter-spacing: -0.022em;
  }
  .date {
    color: var(--dim);
    font-size: 14px;
    margin-top: 1px;
  }
  .bar {
    height: 4px;
    border-radius: 4px;
    background: var(--hover);
    margin-top: 16px;
    overflow: hidden;
  }
  .bar i {
    display: block;
    height: 100%;
    background: var(--done);
    border-radius: 4px;
    transition: width 500ms var(--spring);
  }
  .add,
  .group {
    background: var(--s2);
    border-radius: 12px;
    box-shadow: var(--shadow-1);
  }
  .add {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 46px;
    padding: 0 10px 0 16px;
    color: var(--dim);
    margin-bottom: 12px;
  }
  .add input {
    flex: 1;
    border: 0;
    outline: 0;
    background: none;
    font-size: 14.5px;
  }
  .add input::placeholder {
    color: var(--dim);
  }
  .group {
    min-height: 52px;
  }
  .empty {
    padding: 16px;
    color: var(--dim);
    font-size: 13px;
  }
  .divider {
    margin: 22px 0 8px 2px;
  }
  .crumbs {
    opacity: 0.7;
  }
  .crumb {
    display: flex;
    justify-content: space-between;
    align-items: center;
    height: 40px;
    padding: 0 14px 0 16px;
    color: var(--dim);
    border-top: 1px solid var(--line);
  }
  .crumb:first-child {
    border: 0;
  }
</style>
