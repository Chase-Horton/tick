<script lang="ts">
  import { ArrowLeft, Plus, CalendarArrowUp, Inbox, Sun } from '@lucide/svelte';
  import { api, type Task } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { useQuery } from '../lib/query.svelte';
  import { dropzone } from '../lib/dnd';
  import { dayZone } from '../lib/zones';
  import { addDays, clock, dayName, hm, monthDay, nextWorkday, shortDay, workloadPill } from '../lib/plan';
  import TaskRow from '../components/TaskRow.svelte';
  import BacklogList from '../components/BacklogList.svelte';
  import ProjectsPanel from '../components/ProjectsPanel.svelte';

  const date = app.date >= app.today ? app.date : app.today;
  const q = useQuery(() => `days:plan:${date}`, () => api.days(date));
  const yq = useQuery(() => `days:plan-y:${date}`, () => api.days(addDays(date, -1)));
  const shutdownTime = useQuery(() => 'ui:shutdown_time', () => api.getUI('shutdown_time'));
  const day = $derived(q.data?.days[0]);
  const tasks = $derived(day?.tasks ?? []);
  const leftover = $derived(tasks.filter((t) => t.planned && t.planned < date));
  const skipYesterday = $derived(Boolean(yq.data && (yq.data.days[0]?.shutdown || !leftover.length)));
  let step = $state(1);
  let source = $state<'backlog' | 'projects'>('backlog');
  let text = $state('');
  $effect(() => {
    if (step === 1 && q.data && yq.data && skipYesterday) step = 2;
  });
  $effect(() => {
    app.order = step === 1 ? leftover : tasks;
  });

  const steps = [
    { title: 'Yesterday', lead: "These didn't get done. Choose where each one goes.", help: 'S keeps it today. D picks a later day. Z sends it to the backlog.' },
    { title: 'What do you want to get done today?', lead: 'Drag from your backlog or projects, or type a new task.', help: 'Directives work in the title: !h due:fri ~45m #tag -p project.' },
    { title: 'Does it fit?', lead: 'Check the plan against your workload.', help: 'D sends the selected task to the next workday. Z sends it to the backlog.' },
    { title: 'In what order?', lead: 'Drag to set the order you will work in.', help: 'Start day saves the order and opens Today.' },
  ];
  const s = $derived(steps[step - 1]);

  // Fit: running total against the threshold, and a projected finish.
  const limit = $derived(app.threshold * 60);
  const cumulative = $derived.by(() => {
    let sum = 0;
    return new Map(tasks.map((t) => [t.id, (sum += (t.estimate ?? 0) * 60)]));
  });
  const remaining = $derived(tasks.reduce((a, t) => a + Math.max(0, (t.estimate ?? 0) * 60 - t.logged_total), 0));
  const finish = $derived(new Date(app.now.getTime() + remaining * 1000));
  const shutdownAt = $derived.by(() => {
    const [h, m] = (shutdownTime.data ?? '17:30').split(':').map(Number);
    const d = new Date(app.now);
    d.setHours(h, m, 0, 0);
    return d;
  });
  const pill = $derived(day ? workloadPill(day, app.threshold, 'logged') : null);
  const total = $derived(day?.workload.estimate ?? 0);

  async function later(t: Task) {
    const v = await app.prompt(`Move "${t.title}" to`, shortDay(nextWorkday(date)).toLowerCase(), 'tomorrow, fri, +3d, 2026-12-24');
    if (v?.trim()) await app.patch(t, { planned: v.trim() });
  }

  function onkeydown(e: KeyboardEvent) {
    if ((e.target as HTMLElement).closest('input, textarea') || e.ctrlKey || e.metaKey || app.dialog) return;
    const t = app.target();
    if (step === 1 && t) {
      const act: Record<string, () => unknown> = { s: () => app.plan(t, date), S: () => app.plan(t, date), d: () => later(t), z: () => app.toBacklog(t) };
      if (act[e.key]) {
        e.preventDefault();
        e.stopPropagation();
        act[e.key]();
      }
    } else if (step === 3 && t) {
      if (e.key === 'd' || e.key === 'z') {
        e.preventDefault();
        e.stopPropagation();
        e.key === 'd' ? app.plan(t, nextWorkday(date)) : app.toBacklog(t);
      }
    }
  }

  async function add(e: SubmitEvent) {
    e.preventDefault();
    const v = text.trim();
    text = '';
    if (v) await app.write(() => api.create({ text: v, planned: date }));
  }

  async function next() {
    if (step < 4) return void (step += 1);
    await app.write(async () => {
      await api.setOrder(date, tasks.map((t) => t.id));
      await api.setDayState(date, { planned: true });
    });
    app.date = date;
    app.go('today');
    app.toast('Day planned. Have a good one.');
  }
  function back() {
    if (step > (skipYesterday ? 2 : 1)) step -= 1;
    else app.leave();
  }
</script>

<svelte:window onkeydowncapture={onkeydown} />

<div class="flow">
  <aside class="left">
    <div class="stepn">Step {step} of 4</div>
    <h1>{s.title}</h1>
    <p class="lead">{s.lead}</p>
    <p class="help">{s.help}</p>
    {#if step === 3}
      <div class="fit">
        <div class="fitrow"><span>Planned</span><span class="mono">{hm(total)} of {hm(limit)}</span></div>
        <div class="meter"><i class:over={total > limit} class:near={total > 0.9 * limit && total <= limit} style="width:{Math.min(100, (total / limit) * 100)}%"></i></div>
        <div class="fitrow"><span>Projected finish</span><span class="mono" class:late={finish > shutdownAt}>{clock(finish)}</span></div>
        <div class="fitrow dim"><span>Shutdown at</span><span class="mono">{clock(shutdownAt)}</span></div>
      </div>
    {/if}
    <div class="grow"></div>
    <div class="nav">
      <button class="btn round" aria-label="Back" onclick={back}><ArrowLeft size={16} /></button>
      <button class="btn primary next" onclick={next}>{step === 4 ? 'Start day' : 'Next'}</button>
    </div>
  </aside>

  <section class="day">
    <div class="dh">
      <div class="dname">{date === app.today ? 'Today' : dayName(date)}</div>
      <div class="ddate">{dayName(date)}, {monthDay(date)}</div>
    </div>
    {#if step === 1}
      <div class="list">
        {#each leftover as t (t.id)}
          <div class="yrow" class:sel={app.selected === t.id}>
            <TaskRow {t} logged={0} at={q.at} compact />
            <div class="choices">
              <button class="btn" onclick={() => app.plan(t, date)}><Sun size={14} />Today<kbd>S</kbd></button>
              <button class="btn" onclick={() => later(t)}><CalendarArrowUp size={14} />Later<kbd>D</kbd></button>
              <button class="btn" onclick={() => app.toBacklog(t)}><Inbox size={14} />Backlog<kbd>Z</kbd></button>
            </div>
          </div>
        {:else}
          <div class="dim empty">Nothing left over. On to today.</div>
        {/each}
      </div>
    {:else}
      <form class="add" onsubmit={add}>
        <Plus size={17} /><input bind:value={text} placeholder="Add task" data-add-task />
        {#if pill?.text}<span class="pill {pill.load}">{pill.text}</span>{/if}
      </form>
      <div class="list group" use:dropzone={dayZone(() => date, () => tasks)}>
        {#each tasks as t (t.id)}
          <div class="fitwrap" class:past={step === 3 && (cumulative.get(t.id) ?? 0) > limit}>
            <TaskRow {t} logged={t.logged_day ?? 0} at={q.at} compact />
          </div>
        {:else}
          <div class="dim empty">Drag tasks here.</div>
        {/each}
      </div>
    {/if}
  </section>

  {#if step === 2}
    <aside class="source">
      <div class="seg tabs">
        <button class="btn" class:on={source === 'backlog'} onclick={() => (source = 'backlog')}>Backlog</button>
        <button class="btn" class:on={source === 'projects'} onclick={() => (source = 'projects')}>Projects</button>
      </div>
      <div class="sbody">
        {#if source === 'backlog'}<BacklogList all={false} />{:else}<ProjectsPanel />{/if}
      </div>
    </aside>
  {/if}
</div>

<style>
  .flow {
    flex: 1;
    display: flex;
    min-height: 0;
  }
  .left {
    width: 400px;
    flex: none;
    display: flex;
    flex-direction: column;
    padding: 56px 40px 32px;
    background: var(--s1);
    border-right: 1px solid var(--line);
  }
  .stepn {
    font-size: 12px;
    font-weight: 600;
    color: var(--accent);
    letter-spacing: 0.04em;
    text-transform: uppercase;
  }
  h1 {
    font-size: 28px;
    letter-spacing: -0.025em;
    line-height: 1.15;
    margin: 12px 0 14px;
  }
  .lead {
    font-size: 15px;
    color: var(--sub);
    margin: 0 0 10px;
  }
  .help {
    font-size: 13px;
    color: var(--dim);
    margin: 0;
  }
  .grow {
    flex: 1;
  }
  .nav {
    display: flex;
    gap: 10px;
  }
  .round {
    width: 40px;
    height: 40px;
    justify-content: center;
    padding: 0;
    border-radius: 12px;
    background: var(--hover);
  }
  .next {
    flex: 1;
    height: 40px;
    justify-content: center;
    border-radius: 12px;
    font-size: 14px;
    font-weight: 600;
  }
  .fit {
    margin-top: 28px;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .fitrow {
    display: flex;
    justify-content: space-between;
    font-size: 13.5px;
  }
  .meter {
    height: 8px;
    border-radius: 4px;
    background: var(--hover);
    overflow: hidden;
  }
  .meter i {
    display: block;
    height: 100%;
    background: var(--done);
    border-radius: 4px;
    transition: width 500ms var(--spring);
  }
  .meter i.near {
    background: var(--yellow);
  }
  .meter i.over {
    background: var(--red);
  }
  .late {
    color: var(--red);
  }
  .day {
    flex: 1;
    min-width: 0;
    overflow: auto;
    padding: 56px 40px 40px;
  }
  .dh {
    margin-bottom: 18px;
  }
  .dname {
    font-size: 26px;
    font-weight: 700;
    letter-spacing: -0.02em;
  }
  .ddate {
    color: var(--dim);
  }
  .add {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 44px;
    padding: 0 10px 0 14px;
    border-radius: 12px;
    background: var(--s2);
    box-shadow: var(--shadow-1);
    color: var(--dim);
    margin-bottom: 12px;
  }
  .add input {
    flex: 1;
    border: 0;
    outline: 0;
    background: none;
  }
  .group {
    background: var(--s2);
    border-radius: 12px;
    box-shadow: var(--shadow-1);
    min-height: 60px;
  }
  .fitwrap.past :global(.cell) {
    box-shadow: inset 3px 0 0 var(--yellow) !important;
  }
  .yrow {
    background: var(--s2);
    border-radius: 12px;
    box-shadow: var(--shadow-1);
    margin-bottom: 10px;
    overflow: hidden;
  }
  .yrow.sel {
    box-shadow: 0 0 0 1.5px var(--blue);
  }
  .choices {
    display: flex;
    gap: 6px;
    padding: 0 12px 10px 44px;
  }
  .choices kbd {
    font: 10.5px var(--mono);
    color: var(--dim);
    margin-left: 2px;
  }
  .empty {
    padding: 18px;
    font-size: 13px;
  }
  .source {
    width: 340px;
    flex: none;
    border-left: 1px solid var(--line);
    background: var(--s1);
    display: flex;
    flex-direction: column;
    padding: 56px 16px 16px;
    min-height: 0;
  }
  .tabs {
    align-self: flex-start;
    margin-bottom: 14px;
  }
  .sbody {
    flex: 1;
    overflow: auto;
    display: flex;
    flex-direction: column;
  }
  .sbody :global(.pp) {
    padding: 0;
  }
  .sbody :global(.ph) {
    display: none;
  }
</style>
