<script lang="ts">
  import { ChevronRight } from '@lucide/svelte';
  import { api, type Session } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { useQuery } from '../lib/query.svelte';
  import { addDays, clock, daysBetween, hm, long, parseDate, shortDay, shortMonthDay, toDate } from '../lib/plan';
  import Toolbar from '../components/Toolbar.svelte';

  type Preset = 'week' | 'month' | 'custom';
  let preset = $state<Preset>('week');
  let offset = $state(0);
  let custom = $state<{ from: string; to: string }>({ from: addDays(app.today, -13), to: app.today });

  const range = $derived.by(() => {
    if (preset === 'custom') return custom;
    const d = parseDate(app.today);
    if (preset === 'week') {
      const monday = addDays(app.today, -((d.getDay() + 6) % 7) + offset * 7);
      return { from: monday, to: addDays(monday, 6) };
    }
    const first = new Date(d.getFullYear(), d.getMonth() + offset, 1);
    return { from: toDate(first), to: toDate(new Date(first.getFullYear(), first.getMonth() + 1, 0)) };
  });
  const label = $derived(
    preset === 'week' ? (offset === 0 ? 'This week' : offset === -1 ? 'Last week' : `Week of ${shortMonthDay(range.from)}`)
      : preset === 'month' ? (offset === 0 ? 'This month' : offset === -1 ? 'Last month' : parseDate(range.from).toLocaleString('en', { month: 'long', year: 'numeric' }))
      : 'Custom',
  );

  const rep = useQuery(() => `time:${range.from}:${range.to}`, () => api.time(range.from, range.to));
  const ses = useQuery(() => `sessions:${range.from}:${range.to}`, () => api.sessions(range.from, range.to));
  const days = $derived(Array.from({ length: daysBetween(range.from, range.to) + 1 }, (_, i) => addDays(range.from, i)));
  let only = $state<string | null>(null);
  let folded = $state<Set<string>>(new Set());

  async function pickCustom() {
    const v = await app.prompt('Custom range', `${custom.from} ${custom.to}`, 'YYYY-MM-DD YYYY-MM-DD', 'Up to 93 days.');
    const m = v?.match(/(\d{4}-\d{2}-\d{2})\D+(\d{4}-\d{2}-\d{2})/);
    if (!m) return;
    const span = daysBetween(m[1], m[2]);
    if (span < 0 || span > 92) return app.toast('Pick a range of 1 to 93 days.', { tone: 'error' });
    custom = { from: m[1], to: m[2] };
    preset = 'custom';
  }

  // ---- daily chart
  const projects = $derived(app.projects.data ?? []);
  const maxDay = $derived(Math.max(3600, ...(rep.data?.days ?? []).map((d) => Math.max(d.estimate, Object.values(d.by_project).reduce((a, b) => a + b, 0)))));
  const chartH = 168;
  const ticks = $derived.by(() => {
    const top = Math.ceil(maxDay / 3600);
    const step = top > 8 ? 4 : top > 4 ? 2 : 1;
    return Array.from({ length: Math.ceil(top / step) + 1 }, (_, i) => i * step);
  });
  const scaleMax = $derived(Math.max(...ticks) * 3600 || 3600);

  // ---- gantt: one row per task with sessions, grouped under its project
  const HOUR0 = 6;
  const HOURS = 18;
  type GRow = { task: string; title: string; project: string; hue: number; bars: { s: Session; day: number; a: number; b: number }[] };
  const groups = $derived.by(() => {
    const byTask = new Map<string, GRow>();
    for (const s of ses.data ?? []) {
      if (only && s.project !== only) continue;
      const row = byTask.get(s.task) ?? byTask.set(s.task, { task: s.task, title: s.title, project: s.project, hue: s.hue, bars: [] }).get(s.task)!;
      const start = new Date(s.start);
      const end = s.end ? new Date(s.end) : app.now;
      const day = daysBetween(range.from, toDate(start));
      const h = (d: Date) => Math.max(0, Math.min(HOURS, d.getHours() + d.getMinutes() / 60 - HOUR0));
      const bar = { s, day, a: h(start), b: Math.max(h(end), h(start) + 0.05) };
      // In the month range, sessions of one task on one day merge into one block.
      const prev = row.bars.find((x) => x.day === day);
      if (preset !== 'week' && days.length > 14 && prev) {
        prev.a = Math.min(prev.a, bar.a);
        prev.b = Math.max(prev.b, bar.b);
      } else row.bars.push(bar);
    }
    const out: { p: (typeof projects)[number] | undefined; id: string; rows: GRow[] }[] = [];
    for (const r of byTask.values()) {
      let g = out.find((x) => x.id === r.project);
      if (!g) out.push((g = { id: r.project, p: projects.find((p) => p.id === r.project), rows: [] }));
      g.rows.push(r);
    }
    return out.sort((a, b) => (a.p?.position ?? 0) - (b.p?.position ?? 0));
  });
  let tip = $state<{ x: number; y: number; text: string; sub: string } | null>(null);
  const share = (n: number) => (rep.data?.total ? Math.round((n / rep.data.total) * 100) : 0);
  const maxProject = $derived(Math.max(1, ...(rep.data?.projects ?? []).map((p) => p.logged)));
</script>

<Toolbar title="{label}  ·  {shortMonthDay(range.from)} to {shortMonthDay(range.to)}" prev={preset === 'custom' ? undefined : () => offset--} next={preset === 'custom' ? undefined : () => offset++}>
  <div class="seg">
    <button class="btn" class:on={preset === 'week'} onclick={() => ((preset = 'week'), (offset = 0))}>Week</button>
    <button class="btn" class:on={preset === 'month'} onclick={() => ((preset = 'month'), (offset = 0))}>Month</button>
    <button class="btn" class:on={preset === 'custom'} onclick={pickCustom}>Custom</button>
  </div>
  <span class="grp dim">Group: project</span>
</Toolbar>

<div class="scroll">
  <div class="tiles">
    <div class="tile"><div class="tv">{long(rep.data?.total ?? 0)}</div><div class="tl">logged</div></div>
    <div class="tile"><div class="tv">{long(rep.data?.daily_avg ?? 0)}</div><div class="tl">daily average</div></div>
    <div class="tile"><div class="tv">{rep.data?.done ?? 0}</div><div class="tl">done</div></div>
    <div class="tile"><div class="tv">{long(rep.data?.estimated ?? 0)}</div><div class="tl">estimated</div></div>
  </div>

  <div class="two">
    <section class="card chart">
      <div class="ch">Daily</div>
      <div class="plot" style="height:{chartH}px">
        {#each ticks as t (t)}<div class="tick" style="bottom:{(t * 3600 / scaleMax) * chartH}px"><span class="mono">{t}h</span></div>{/each}
        <div class="bars">
          {#each rep.data?.days ?? [] as d (d.date)}
            <div class="day" title="{shortDay(d.date)} {shortMonthDay(d.date)}: {hm(Object.values(d.by_project).reduce((a, b) => a + b, 0))} logged, {hm(d.estimate)} estimated">
              <div class="est" style="height:{(d.estimate / scaleMax) * chartH}px"></div>
              <div class="stack">
                {#each projects as p (p.id)}{#if d.by_project[p.id]}<i style="height:{(d.by_project[p.id] / scaleMax) * chartH}px;background:var(--h{p.hue})"></i>{/if}{/each}
              </div>
            </div>
          {/each}
        </div>
      </div>
      <div class="xl">{#each rep.data?.days ?? [] as d (d.date)}<span class:today={d.date === app.today}>{days.length > 14 ? parseDate(d.date).getDate() : shortDay(d.date).slice(0, 2)}</span>{/each}</div>
    </section>

    <section class="card byp">
      <div class="ch">By project {#if only}<button class="clear" onclick={() => (only = null)}>show all</button>{/if}</div>
      {#each rep.data?.projects ?? [] as p (p.project)}
        <button class="prow" class:dim={only && only !== p.project} onclick={() => (only = only === p.project ? null : p.project)} style="--c:var(--h{p.hue})">
          <span class="dot"></span><span class="pn">{p.name}</span>
          <span class="track"><i style="width:{(p.logged / maxProject) * 100}%"></i></span>
          <span class="mono pv">{hm(p.logged)}</span><span class="mono pc">{share(p.logged)}%</span>
        </button>
        {#each p.groups.slice(0, 4) as g (g.task)}
          <div class="grow-row" class:dim={only && only !== p.project} style="--c:var(--h{p.hue})">
            <span class="pn sub">{g.title}</span>
            <span class="track thin"><i style="width:{(g.logged / maxProject) * 100}%"></i></span>
            <span class="mono pv">{hm(g.logged)}</span><span class="pc"></span>
          </div>
        {/each}
      {/each}
    </section>
  </div>

  <section class="card gantt">
    <div class="ch">Sessions <span class="dim">{HOUR0}:00 to 24:00 each day</span></div>
    <div class="gh">
      <div class="glabel"></div>
      <div class="gdays" style="--n:{days.length}">{#each days as d (d)}<span class:today={d === app.today}>{days.length > 14 ? parseDate(d).getDate() : `${shortDay(d)} ${parseDate(d).getDate()}`}</span>{/each}</div>
    </div>
    {#each groups as g (g.id)}
      <button class="gproj" onclick={() => { const n = new Set(folded); n.has(g.id) ? n.delete(g.id) : n.add(g.id); folded = n; }} style="--c:var(--h{g.p?.hue ?? 0})">
        <span class="fold" class:open={!folded.has(g.id)}><ChevronRight size={13} /></span><span class="dot"></span>{g.p?.name ?? 'project'}
      </button>
      {#if !folded.has(g.id)}
        {#each g.rows as r (r.task)}
          <div class="grow2">
            <button class="glabel task" onclick={() => app.openDetail(r.task)}>{r.title}</button>
            <div class="gtrack" style="--n:{days.length}">
              {#each days as d, i (d)}<span class="gcol" class:today={d === app.today} style="left:{(i / days.length) * 100}%;width:{100 / days.length}%"></span>{/each}
              {#each r.bars as b, i (i)}
                <button
                  class="gbar"
                  class:running={!b.s.end}
                  style="left:{((b.day + b.a / HOURS) / days.length) * 100}%;width:max(3px, {((b.b - b.a) / HOURS / days.length) * 100}%);--c:var(--h{r.hue})"
                  onclick={() => app.openDetail(r.task)}
                  onpointerenter={(e) => (tip = { x: e.clientX, y: e.clientY, text: r.title, sub: `${shortDay(toDate(new Date(b.s.start)))} ${clock(b.s.start)} to ${b.s.end ? clock(b.s.end) : 'now'} · ${hm(((b.s.end ? new Date(b.s.end) : app.now).getTime() - new Date(b.s.start).getTime()) / 1000)}` })}
                  onpointerleave={() => (tip = null)}
                  aria-label="{r.title} session"
                ></button>
              {/each}
            </div>
          </div>
        {/each}
      {/if}
    {:else}
      <div class="dim empty">No sessions in this range.</div>
    {/each}
  </section>
</div>

{#if tip}<div class="tip" style="left:{tip.x + 12}px;top:{tip.y + 14}px"><b>{tip.text}</b><span class="mono">{tip.sub}</span></div>{/if}

<style>
  .scroll {
    flex: 1;
    overflow: auto;
    padding: 8px 28px 60px;
  }
  .grp {
    font-size: 12.5px;
    padding: 0 8px;
  }
  .tiles {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 12px;
  }
  .tile,
  .card {
    background: var(--s2);
    border-radius: 14px;
    box-shadow: var(--shadow-1);
  }
  .tile {
    padding: 16px 18px;
  }
  .tv {
    font-size: 24px;
    font-weight: 700;
    letter-spacing: -0.02em;
    font-variant-numeric: tabular-nums;
  }
  .tl {
    color: var(--dim);
    font-size: 12.5px;
    margin-top: 2px;
  }
  .two {
    display: grid;
    grid-template-columns: 1.15fr 1fr;
    gap: 12px;
    margin-top: 12px;
  }
  .card {
    padding: 16px 18px;
  }
  .ch {
    font-weight: 650;
    font-size: 13.5px;
    margin-bottom: 14px;
    display: flex;
    gap: 10px;
    align-items: baseline;
  }
  .ch .dim {
    font-weight: 400;
    font-size: 12px;
  }
  .plot {
    position: relative;
    margin-left: 28px;
  }
  .tick {
    position: absolute;
    left: 0;
    right: 0;
    border-top: 1px solid var(--line);
  }
  .tick span {
    position: absolute;
    left: -28px;
    top: -8px;
    font-size: 10.5px;
    color: var(--dim);
  }
  .bars {
    position: absolute;
    inset: 0;
    display: flex;
    gap: 6px;
    align-items: flex-end;
  }
  .day {
    flex: 1;
    position: relative;
    height: 100%;
    display: flex;
    align-items: flex-end;
    justify-content: center;
  }
  .est {
    position: absolute;
    bottom: 0;
    width: 78%;
    border: 1.5px dashed var(--faint);
    border-bottom: 0;
    border-radius: 6px 6px 0 0;
  }
  .stack {
    width: 62%;
    display: flex;
    flex-direction: column-reverse;
    border-radius: 5px 5px 2px 2px;
    overflow: hidden;
    position: relative;
    animation: grow 600ms var(--spring);
    transform-origin: bottom;
  }
  .stack i {
    display: block;
    border-top: 1px solid var(--s2);
  }
  .xl {
    display: flex;
    gap: 6px;
    margin: 8px 0 0 28px;
  }
  .xl span {
    flex: 1;
    text-align: center;
    font-size: 11px;
    color: var(--dim);
  }
  .today {
    color: var(--accent) !important;
    font-weight: 600;
  }
  .byp {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .prow,
  .grow-row {
    display: grid;
    grid-template-columns: 14px 150px 1fr 48px 40px;
    align-items: center;
    gap: 8px;
    height: 28px;
    text-align: left;
    border-radius: 7px;
  }
  .prow {
    font-weight: 600;
    margin-top: 4px;
  }
  .prow:hover {
    background: var(--hover);
  }
  .grow-row {
    grid-template-columns: 14px 150px 1fr 48px 40px;
  }
  .grow-row .pn {
    grid-column: 2;
  }
  .sub {
    color: var(--sub);
    font-weight: 400;
    font-size: 12.5px;
    padding-left: 12px;
  }
  .pn {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .dot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    background: var(--c);
  }
  .track {
    height: 8px;
    border-radius: 4px;
    background: var(--hover);
    overflow: hidden;
  }
  .track.thin {
    height: 5px;
  }
  .track i {
    display: block;
    height: 100%;
    background: var(--c);
    border-radius: 4px;
  }
  .thin i {
    opacity: 0.6;
  }
  .pv {
    text-align: right;
  }
  .pc {
    color: var(--dim);
    text-align: right;
  }
  .clear {
    font-size: 12px;
    color: var(--blue);
    font-weight: 500;
  }
  .gantt {
    margin-top: 12px;
  }
  .gh,
  .grow2 {
    display: flex;
    align-items: center;
  }
  .glabel {
    width: 210px;
    flex: none;
    padding-right: 12px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    text-align: left;
  }
  .glabel.task {
    padding-left: 28px;
    font-size: 13px;
    color: var(--sub);
  }
  .glabel.task:hover {
    color: var(--text);
  }
  .gdays {
    flex: 1;
    display: grid;
    grid-template-columns: repeat(var(--n), 1fr);
  }
  .gdays span {
    font-size: 11px;
    color: var(--dim);
    padding-left: 4px;
    border-left: 1px solid var(--line);
  }
  .gproj {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 30px;
    margin-top: 6px;
    font-weight: 600;
    font-size: 13px;
  }
  .fold {
    display: grid;
    color: var(--dim);
    transition: transform 200ms var(--spring);
  }
  .fold.open {
    transform: rotate(90deg);
  }
  .grow2 {
    height: 26px;
  }
  .gtrack {
    flex: 1;
    position: relative;
    height: 100%;
  }
  .gcol {
    position: absolute;
    top: 0;
    bottom: 0;
    border-left: 1px solid var(--line);
  }
  .gcol.today {
    background: color-mix(in srgb, var(--accent) 6%, transparent);
  }
  .gbar {
    position: absolute;
    top: 6px;
    bottom: 6px;
    border-radius: 4px;
    background: var(--c);
    transition: transform 140ms var(--spring);
  }
  .gbar:hover {
    transform: scaleY(1.35);
  }
  .gbar.running {
    box-shadow: 0 0 0 1.5px var(--accent);
  }
  .empty {
    padding: 12px 0;
    font-size: 13px;
  }
  .tip {
    position: fixed;
    z-index: 90;
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: 8px 10px;
    border-radius: 9px;
    background: var(--sheet);
    box-shadow: var(--shadow-3);
    font-size: 12.5px;
    pointer-events: none;
  }
  @keyframes grow {
    from { transform: scaleY(0); }
  }
</style>
