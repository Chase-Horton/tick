<script lang="ts">
  import { Plus } from '@lucide/svelte';
  import { api, type Day } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { useQuery } from '../lib/query.svelte';
  import { dropzone } from '../lib/dnd';
  import { dayZone } from '../lib/zones';
  import { addDays, dayName, monthDay, progress, shortMonthDay, workloadPill } from '../lib/plan';
  import { visible } from '../lib/filter.svelte';
  import { onAdd } from '../lib/keys';
  import Toolbar from '../components/Toolbar.svelte';
  import TaskCard from '../components/TaskCard.svelte';

  const COLS = 7;
  // Yesterday sits at the left edge and the focused day second, as Sunsama opens.
  const start = $derived(addDays(app.date, -1));
  const q = useQuery(() => `days:${start}:${COLS}`, () => api.days(start, addDays(start, COLS - 1)));
  const days = $derived(q.data?.days ?? []);
  let adding = $state<string | null>(null);
  let text = $state('');
  let scroller: HTMLElement;

  $effect(() => {
    if (q.data) {
      app.syncClock(q.data.now, q.data.today);
      app.threshold = q.data.threshold;
    }
  });
  $effect(() => {
    app.order = days.flatMap((d) => [...visible(d.tasks), ...visible(d.done)]);
  });

  function link(d: Day): { label: string; run: () => void } | null {
    if (d.date < app.today) return { label: 'Review', run: () => ((app.date = d.date), app.go('today')) };
    if (!d.planned) return { label: 'Plan', run: () => ((app.date = d.date), app.go('plan')) };
    if (d.date === app.today) return { label: 'Shutdown', run: () => app.go('shutdown') };
    return null;
  }

  async function add(date: string, e: SubmitEvent) {
    e.preventDefault();
    const v = text.trim();
    text = '';
    if (v) await app.write(() => api.create({ text: v, planned: date }));
  }

  $effect(() => {
    onAdd(() => (adding = app.date));
    return () => onAdd(null);
  });

  function autofocus(n: HTMLElement) {
    n.focus();
  }

  // Drag on empty column space scrolls the board sideways.
  function pan(e: PointerEvent) {
    if (e.button !== 0 || (e.target as Element).closest('[data-drag-id], button, input, form')) return;
    const x0 = e.clientX;
    const s0 = scroller.scrollLeft;
    const move = (m: PointerEvent) => (scroller.scrollLeft = s0 - (m.clientX - x0));
    const up = () => {
      window.removeEventListener('pointermove', move);
      window.removeEventListener('pointerup', up);
    };
    window.addEventListener('pointermove', move);
    window.addEventListener('pointerup', up);
  }
</script>

<Toolbar title="{shortMonthDay(start)} to {shortMonthDay(addDays(start, COLS - 1))}" prev={() => app.moveDate(-1)} next={() => app.moveDate(1)} switcher />

<div class="board" bind:this={scroller} onpointerdown={pan} role="grid" tabindex="-1">
  {#each days as d (d.date)}
    {@const pill = workloadPill(d, app.threshold, app.pillMode)}
    {@const l = link(d)}
    <section class="col" class:focused={d.date === app.date} class:past={d.date < app.today}>
      <button class="head" onclick={() => (app.date = d.date)}>
        <div class="hl">
          <div class="dn">{dayName(d.date)}</div>
          {#if l}<span class="link" role="link" tabindex="-1" onclick={(e) => { e.stopPropagation(); l.run(); }} onkeydown={() => {}}>{l.label}</span>{/if}
        </div>
        <div class="dd">{monthDay(d.date)}</div>
        <div class="bar"><i style="width:{progress(d) * 100}%"></i></div>
      </button>

      {#if adding === d.date}
        <form class="addc active" onsubmit={(e) => add(d.date, e)}>
          <Plus size={15} />
          <input use:autofocus bind:value={text} placeholder="Task title" onblur={() => !text && (adding = null)} onkeydown={(e) => e.key === 'Escape' && (adding = null)} />
        </form>
      {:else}
        <button class="addc" onclick={() => (adding = d.date)} aria-label="Add task on {dayName(d.date)}">
          <Plus size={15} /><span class="at">Add task</span>
          {#if pill.text}<span class="pill {pill.load}">{pill.text}</span>{/if}
        </button>
      {/if}

      <div class="cards" use:dropzone={dayZone(() => d.date, () => d.tasks)} data-day={d.date}>
        {#each visible(d.tasks) as t (t.id)}
          <TaskCard {t} logged={t.logged_day ?? 0} at={q.at} />
        {/each}
        {#each visible(d.done) as t (t.id)}
          <div data-drag-skip><TaskCard {t} logged={t.logged_day ?? 0} at={q.at} /></div>
        {/each}
        {#each d.breadcrumbs as c (c.task.id)}
          <div data-drag-skip><TaskCard t={c.task} logged={c.logged} at={q.at} crumb /></div>
        {/each}
      </div>
    </section>
  {/each}
</div>

<style>
  .board {
    flex: 1;
    display: flex;
    gap: 12px;
    overflow-x: auto;
    overflow-y: hidden;
    padding: 4px 20px 0;
  }
  .col {
    width: 272px;
    flex: none;
    display: flex;
    flex-direction: column;
    min-height: 0;
  }
  .head {
    text-align: left;
    padding: 10px 6px 12px;
    border-radius: 10px;
  }
  .hl {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
  }
  .dn {
    font-size: 22px;
    font-weight: 700;
    letter-spacing: -0.02em;
  }
  .past .dn {
    color: var(--sub);
  }
  .focused .dn {
    color: var(--text);
  }
  .focused .dd {
    color: var(--accent);
  }
  .link {
    font-size: 12px;
    font-weight: 600;
    color: var(--dim);
    padding: 2px 8px;
    border-radius: 6px;
  }
  .link:hover {
    background: var(--hover);
    color: var(--text);
  }
  .dd {
    font-size: 13px;
    color: var(--dim);
    margin-top: 1px;
  }
  .bar {
    height: 4px;
    border-radius: 4px;
    margin-top: 12px;
    background: var(--hover);
    overflow: hidden;
  }
  .bar i {
    display: block;
    height: 100%;
    background: var(--done);
    transition: width 500ms var(--spring);
  }
  .addc {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 40px;
    padding: 0 8px 0 12px;
    border-radius: 11px;
    background: var(--s2);
    box-shadow: var(--shadow-1);
    color: var(--dim);
    margin-bottom: 10px;
    flex: none;
  }
  .addc .at {
    flex: 1;
    text-align: left;
    opacity: 0;
    transition: opacity 120ms;
  }
  .addc:hover .at,
  .focused .addc .at {
    opacity: 1;
  }
  .addc.active {
    box-shadow: 0 0 0 1.5px var(--blue), var(--shadow-1);
  }
  .addc input {
    flex: 1;
    border: 0;
    outline: 0;
    background: none;
    min-width: 0;
  }
  .cards {
    flex: 1;
    display: flex;
    flex-direction: column;
    gap: 8px;
    overflow-y: auto;
    padding: 2px 2px 40px;
    margin: 0 -2px;
  }
</style>
