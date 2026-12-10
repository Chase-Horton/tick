<script lang="ts">
  import { ArrowLeft, Sun, CalendarArrowUp, Inbox } from '@lucide/svelte';
  import { api, type Task } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { useQuery } from '../lib/query.svelte';
  import { hm, long, nextWorkday } from '../lib/plan';
  import Chips from '../components/Chips.svelte';
  import Circle from '../components/Circle.svelte';

  const date = app.today;
  const q = useQuery(() => `review:${date}`, () => api.review(date));
  const r = $derived(q.data);
  $effect(() => {
    app.order = r?.missed ?? [];
  });

  // Donut of time by project.
  const R = 54;
  const C = 2 * Math.PI * R;
  const arcs = $derived.by(() => {
    let acc = 0;
    return (r?.by_project ?? []).map((p) => {
      const frac = r!.total ? p.logged / r!.total : 0;
      const a = { ...p, dash: frac * C, offset: -acc * C };
      acc += frac;
      return a;
    });
  });

  async function later(t: Task) {
    const v = await app.prompt(`Move "${t.title}" to`, 'mon', 'tomorrow, fri, +3d, 2026-12-24');
    if (v?.trim()) await app.patch(t, { planned: v.trim() });
  }

  async function done() {
    const total = r?.total ?? 0;
    const ok = await app.write(() => api.setDayState(date, { shutdown: true }).then(() => true));
    if (ok) {
      app.go(app.back === 'shutdown' ? 'today' : app.back);
      app.closing = total;
    }
  }
</script>

<div class="flow">
  <aside class="left">
    <div class="stepn">Shutdown</div>
    <h1>Today in review</h1>
    <div class="big">{long(r?.total ?? 0)} <span>logged</span></div>
    <div class="meter"><i style="width:{r?.estimate ? Math.min(100, (r.total / r.estimate) * 100) : 0}%"></i></div>
    <div class="dim small">{hm(r?.estimate ?? 0)} planned</div>

    <div class="section-label by">By project</div>
    <div class="donut">
      <svg viewBox="0 0 140 140" width="140" height="140" aria-hidden="true">
        <circle cx="70" cy="70" r={R} fill="none" stroke="var(--hover)" stroke-width="16" />
        {#each arcs as a (a.project)}
          <circle cx="70" cy="70" r={R} fill="none" stroke="var(--h{a.hue})" stroke-width="16" stroke-dasharray="{a.dash} {C}" stroke-dashoffset={a.offset} transform="rotate(-90 70 70)" />
        {/each}
      </svg>
      <div class="legend">
        {#each arcs as a (a.project)}<div class="lg"><span class="dot" style="background:var(--h{a.hue})"></span>{a.name}<span class="mono">{hm(a.logged)}</span></div>{/each}
      </div>
    </div>
    <div class="grow"></div>
    <div class="nav">
      <button class="btn round" aria-label="Back" onclick={() => app.leave()}><ArrowLeft size={16} /></button>
      <button class="btn primary next" onclick={done}>Done for today</button>
    </div>
  </aside>

  <section class="col">
    <h2>Worked on</h2>
    {#each r?.worked ?? [] as w (w.task.id)}
      <div class="card">
        <div class="ct"><span class="title">{w.task.title}</span><span class="pill">{hm(w.logged)}{w.task.estimate ? ` / ${hm(w.task.estimate * 60)}` : ''}</span></div>
        <div class="cf"><Circle t={w.task} size={16} /><span class="chips"><Chips t={w.task} step={false} /></span></div>
      </div>
    {:else}<div class="dim empty">No sessions today.</div>{/each}
  </section>

  <section class="col">
    <h2>Didn't get to</h2>
    {#each r?.missed ?? [] as t (t.id)}
      <div class="card" class:sel={app.selected === t.id} onclick={() => app.select(t.id)} onkeydown={() => {}} role="row" tabindex="-1">
        <div class="ct"><span class="title">{t.title}</span>{#if t.estimate}<span class="pill">{hm(t.estimate * 60)}</span>{/if}</div>
        <div class="cf"><Circle {t} size={16} /><span class="chips"><Chips {t} step={false} /></span></div>
        <div class="choices">
          <button class="btn" onclick={() => app.plan(t, nextWorkday(date))}><Sun size={14} />Tomorrow</button>
          <button class="btn" onclick={() => later(t)}><CalendarArrowUp size={14} />Later</button>
          <button class="btn" onclick={() => app.toBacklog(t)}><Inbox size={14} />Backlog</button>
        </div>
      </div>
    {:else}<div class="dim empty">You got to everything.</div>{/each}
  </section>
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
    margin: 12px 0 22px;
  }
  .big {
    font-size: 34px;
    font-weight: 700;
    letter-spacing: -0.03em;
  }
  .big span {
    font-size: 15px;
    font-weight: 500;
    color: var(--dim);
    letter-spacing: 0;
  }
  .meter {
    height: 8px;
    border-radius: 4px;
    background: var(--hover);
    overflow: hidden;
    margin: 12px 0 6px;
  }
  .meter i {
    display: block;
    height: 100%;
    background: var(--done);
    border-radius: 4px;
  }
  .small {
    font-size: 12.5px;
  }
  .by {
    margin: 30px 0 12px;
  }
  .donut {
    display: flex;
    gap: 20px;
    align-items: center;
  }
  .donut circle {
    transition: stroke-dasharray 700ms var(--spring);
  }
  .legend {
    display: flex;
    flex-direction: column;
    gap: 8px;
    font-size: 13px;
    flex: 1;
  }
  .lg {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .lg .mono {
    margin-left: auto;
    color: var(--sub);
  }
  .dot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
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
  .col {
    flex: 1;
    min-width: 0;
    overflow: auto;
    padding: 56px 24px 40px;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .col + .col {
    border-left: 1px solid var(--line);
  }
  h2 {
    font-size: 15px;
    margin: 0 0 6px;
    color: var(--sub);
  }
  .card {
    background: var(--s2);
    border-radius: 12px;
    box-shadow: var(--shadow-1);
    padding: 12px 14px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .card.sel {
    box-shadow: 0 0 0 1.5px var(--blue);
  }
  .ct {
    display: flex;
    justify-content: space-between;
    gap: 10px;
  }
  .title {
    font-weight: 500;
  }
  .cf {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .chips {
    display: flex;
    gap: 4px;
    flex-wrap: wrap;
    justify-content: flex-end;
    flex: 1;
  }
  .choices {
    display: flex;
    gap: 4px;
    margin: 2px -6px -4px;
  }
  .choices .btn {
    background: var(--hover);
    height: 28px;
  }
  .empty {
    font-size: 13px;
  }
</style>
