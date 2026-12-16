<script>
  import { timeline, label, fmt, clock } from './data'
  export let events = [],
    archive = false,
    detections = {}, source = ''
  $: ids = [...new Set(events.map((e) => e.action_id))].reverse()
</script>

{#if !ids.length}<p>No recovery decisions in this session.</p>{/if}
{#each ids as id}
  {@const group = events.filter((e) => e.action_id === id)}
  {@const d = group.at(-1)}
  <div class="heading">
    <h3>{label(d.event)}</h3>
    <span class="pill" class:purple={archive}
      >{source || (archive ? 'Phase 3 · Historical' : 'Dashboard session')}</span
    >
  </div>
  <p class="mono">{new Date(d.timestamp).toLocaleString()} · {id}</p>
  <div class="two">
    <div>
      {#each [['Original pod', d.prediction.pod], ['Original UID', d.prediction.pod_uid], ['Replacement UID', d.replacement?.pod_uid], ['Replacement', d.replacement?.pod], ['Remaining ETA', d.remaining_seconds ? fmt(d.remaining_seconds) + ' s' : null], ['Memory', fmt(d.prediction.utilization_pct) + '%'], ['Eviction', d.http_status ? 'HTTP ' + d.http_status : null], ['Ready', d.replacement_ready_at ? fmt((Date.parse(d.replacement_ready_at) - Date.parse(d.started_at)) / 1000) + ' s' : null], ['Verification', d.duration_seconds ? fmt(d.duration_seconds) + ' s' : null]] as v}
        <div class="row">{v[0]}<b>{v[1] ?? '—'}</b></div>
      {/each}
    </div>
    <div class="timeline">
      {#each timeline(group, detections[id]) as t}<div>
          <small>{clock(t.time)}</small><b>{t.event}</b><small>{t.detail}</small>
        </div>{/each}
    </div>
  </div>
{/each}
