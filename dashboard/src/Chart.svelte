<script>
  import { clock, colors, projection, short, fmt } from './data'
  export let pods = [],
    forecast = false
  let width = 0,
    minutes = 10,
    cursor = null
  const top = 24,
    bottom = 204
  $: end = Math.max(...pods.map((p) => Date.parse(p.observed_at)))
  $: right = forecast ? Math.max(end, ...pods.map((p) => projection(p) || 0)) : end
  $: start = Math.max(
    end - minutes * 60000,
    Math.min(...pods.map((p) => Date.parse(p.points[0].at)), end - 60000),
  )
  $: w = Math.max(width, 240)
  $: split = right > end
  $: x = (t) =>
    43 +
    (w - 65) *
      (split && t > end
        ? 0.55 + (0.45 * (t - end)) / (right - end)
        : ((split ? 0.55 : 1) * (t - start)) / (end - start))
  const y = (v) => bottom - ((bottom - top) * v) / 100
  $: series = pods.map((p, i) => ({
    p,
    color: p.color || colors[i],
    points: p.points
      .filter((q) => Date.parse(q.at) >= start)
      .map((q) => ({ t: Date.parse(q.at), v: (q.bytes * 100) / p.limit_bytes })),
  }))
  $: ticks = w < 430 ? 3 : 5
  $: times = split
    ? ticks === 3
      ? [start, end, right]
      : [start, (start + end) / 2, end, (end + right) / 2, right]
    : Array.from({ length: ticks }, (_, i) => start + ((end - start) * i) / (ticks - 1))
  function offset(ms) {
    if (ms >= 3600000) return '+' + fmt(ms / 3600000, 1) + 'h'
    if (ms >= 60000) return '+' + fmt(ms / 60000, 1) + 'm'
    return '+' + fmt(ms / 1000, 0) + 's'
  }
</script>

<div class="heading">
  <h2>{forecast ? 'Forecast projection' : 'Memory utilization'}</h2>
  <select aria-label="Chart history" bind:value={minutes}
    >{#each [5, 10, 15, 30] as m}<option value={m}>Last {m} min</option>{/each}</select
  >
</div>
<div bind:clientWidth={width} class="plot">
  {#if pods.length}
    <svg
      role="img"
      aria-label="Memory working set as a percentage of each container limit"
      width="100%"
      height="240"
      on:pointermove={(e) => (cursor = e.offsetX)}
      on:pointerleave={() => (cursor = null)}
    >
      {#each [0, 25, 50, 75, 100] as v}
        <text x="0" y={y(v) + 4}>{v}%</text><line
          x1="43"
          x2={w - 22}
          y1={y(v)}
          y2={y(v)}
          stroke={v === 100 ? '#a47848' : '#273447'}
          stroke-dasharray={v === 100 ? '6 5' : '3 4'}
        />
      {/each}
      <text x={w - 22} y="14" text-anchor="end" style="fill:#dfab72"
        >Limit {pods.every((p) => p.limit_bytes === pods[0].limit_bytes)
          ? pods[0].limit_bytes / 1048576 + ' MiB'
          : ''}</text
      >
      {#if split}
        <line x1={x(end)} x2={x(end)} y1={top} y2={bottom} stroke="#8294b0" />
      {/if}
      {#each times as t}
        <text x={x(t)} y="227" text-anchor="middle">{t > end ? offset(t - end) : clock(t)}</text>
      {/each}
      {#each series as s, i}
        {@const line = s.points.map((q) => x(q.t) + ',' + y(q.v)).join(' ')}
        {@const last = s.points.at(-1)}
        <defs
          ><linearGradient id={'fill' + i} x2="0" y2="1"
            ><stop stop-color={s.color} stop-opacity=".24" /><stop
              offset="1"
              stop-color={s.color}
              stop-opacity=".01"
            /></linearGradient
          ></defs
        >
        <polygon
          points={x(s.points[0].t) + ',' + bottom + ' ' + line + ' ' + x(last.t) + ',' + bottom}
          fill={'url(#fill' + i + ')'}
        />
        <polyline
          points={line}
          fill="none"
          stroke={s.color}
          stroke-width="2.3"
          stroke-linejoin="round"
        />
        <circle cx={x(last.t)} cy={y(last.v)} r="4" fill={s.color} />
        {#if forecast && projection(s.p)}<line
            x1={x(last.t)}
            y1={y(last.v)}
            x2={x(projection(s.p))}
            y2={top}
            stroke={s.color}
            stroke-width="2"
            stroke-dasharray="6 4"
          />{/if}
      {/each}
      {#if cursor != null}<line x1={cursor} x2={cursor} y1={top} y2={bottom} stroke="#8798ae" />{/if}
    </svg>
    {#if cursor != null && cursor <= x(end)}<div
        class="tip"
        style:left={Math.max(0, Math.min(w - 205, cursor + 8)) + 'px'}
      >
        {#each series as s}
          {@const q = s.points.reduce((a, b) =>
            Math.abs(x(a.t) - cursor) < Math.abs(x(b.t) - cursor) ? a : b,
          )}
          <div style:color={s.color}>{short(s.p.pod)} · {clock(q.t)} · {fmt(q.v, 1)}%</div>{/each}
      </div>{/if}
    <div class="legend">
      {#each series as s}<span><i style:background={s.color}></i>{s.p.pod}</span>{/each}{#if split}<span
          >Dashed line · projected to ETA · separate time scale after divider</span
        >{/if}
    </div>
  {:else}<p class="empty">Waiting for fresh container observations</p>{/if}
</div>
