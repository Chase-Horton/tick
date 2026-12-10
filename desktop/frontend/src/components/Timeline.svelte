<script lang="ts">
  import { api } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { useQuery } from '../lib/query.svelte';
  import { clock, monthDay, shortDay, parseDate } from '../lib/plan';

  const q = useQuery(() => `sessions:tl:${app.date}`, () => api.sessions(app.date));
  const HOUR = 48;
  const base = $derived(parseDate(app.date).getTime());
  const isToday = $derived(app.date === app.today);
  const startH = $derived.by(() => {
    let h = 8;
    for (const s of q.data ?? []) h = Math.min(h, new Date(s.start).getHours());
    return h;
  });
  const endH = $derived(Math.min(24, Math.max(startH + 9, isToday ? app.now.getHours() + 3 : 18)));
  const hours = $derived(Array.from({ length: endH - startH }, (_, i) => startH + i));
  const y = (t: number) => ((t - base) / 3600000 - startH) * HOUR;
  const blocks = $derived(
    (q.data ?? []).map((s) => {
      const a = new Date(s.start).getTime();
      const b = s.end ? new Date(s.end).getTime() : app.now.getTime();
      return { s, top: y(a), h: Math.max(14, y(b) - y(a)), running: !s.end, range: `${clock(s.start)} to ${s.end ? clock(s.end) : 'now'}` };
    }),
  );
</script>

<div class="tl">
  <div class="head"><span>Timeline</span><span class="dim">{shortDay(app.date)} {monthDay(app.date)}</span></div>
  <div class="scroll">
    <div class="grid" style="height:{hours.length * HOUR}px">
      {#each hours as h, i (h)}
        <div class="hour" style="top:{i * HOUR}px"><span class="mono">{h}:00</span></div>
      {/each}
      {#each blocks as b, i (i)}
        <button
          class="block"
          class:running={b.running}
          class:small={b.h < 34}
          style="top:{b.top}px;height:{b.h}px;--c:var(--h{b.s.hue})"
          onclick={() => app.select(b.s.task)}
          ondblclick={() => app.openDetail(b.s.task)}
          title="{b.s.title}, {b.range}"
        >
          <span class="bt">{b.s.title}</span>
          <span class="mono br">{b.range}</span>
        </button>
      {/each}
      {#if isToday}<div class="now" style="top:{y(app.now.getTime())}px"></div>{/if}
    </div>
  </div>
</div>

<style>
  .tl {
    display: flex;
    flex-direction: column;
    min-height: 0;
    flex: 1;
  }
  .head {
    display: flex;
    justify-content: space-between;
    padding: 16px 16px 10px;
    font-weight: 600;
    font-size: 13px;
    color: var(--sub);
  }
  .head .dim {
    font-weight: 500;
  }
  .scroll {
    overflow: auto;
    flex: 1;
    padding: 8px 12px 24px 0;
  }
  .grid {
    position: relative;
    margin-left: 48px;
  }
  .hour {
    position: absolute;
    left: 0;
    right: 0;
    border-top: 1px solid var(--line);
  }
  .hour span {
    position: absolute;
    left: -44px;
    top: -8px;
    font-size: 10.5px;
    color: var(--dim);
  }
  .block {
    position: absolute;
    left: 4px;
    right: 0;
    border-radius: 7px;
    padding: 3px 8px;
    text-align: left;
    overflow: hidden;
    background: color-mix(in srgb, var(--c) 22%, var(--s1));
    border-left: 3px solid var(--c);
    display: flex;
    flex-direction: column;
    transition: transform 160ms var(--spring), box-shadow 160ms;
  }
  .block:hover {
    transform: translateX(-2px);
    box-shadow: var(--shadow-2);
  }
  .block.small {
    flex-direction: row;
    gap: 6px;
    align-items: center;
    padding-top: 0;
    padding-bottom: 0;
  }
  .running {
    box-shadow: 0 0 0 1.5px var(--accent);
  }
  .bt {
    font-weight: 600;
    font-size: 12px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .br {
    font-size: 10.5px;
    color: var(--sub);
    white-space: nowrap;
  }
  .now {
    position: absolute;
    left: -6px;
    right: 0;
    height: 2px;
    background: var(--red);
    border-radius: 2px;
  }
  .now::before {
    content: '';
    position: absolute;
    left: -4px;
    top: -3px;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--red);
  }
</style>
