export const pages = [
  'Overview',
  'Live Monitoring',
  'Failure Predictions',
  'Proactive Recovery',
  'Recovery History',
  'Research Results',
]
export const routes = ['overview', 'monitoring', 'predictions', 'recovery', 'history', 'research']
export function pageIndex(hash) {
  return Math.max(0, routes.indexOf(hash.slice(1)))
}
export const fmt = (v, n = 2) => (v == null || v === '' ? '—' : Number(v).toFixed(n))
export const mib = (v) => fmt(v / 1048576, 1)
export const clock = (t) => (t ? new Date(t).toLocaleTimeString('en-GB', { hour12: false }) : '—')
export const label = (s) => (s ? s.replaceAll('_', ' ').replace(/^./, (c) => c.toUpperCase()) : '—')
export const short = (s) => s?.split('-').at(-1)
export function duration(seconds) {
  if (seconds == null) return 'Unavailable'
  const n = Math.max(0, Math.ceil(seconds))
  const h = Math.floor(n / 3600)
  const m = Math.floor(n / 60) % 60
  return [h ? h + 'h' : '', h || m ? m + 'm' : '', (n % 60) + 's'].filter(Boolean).join(' ')
}
export const colors = ['#2dd4d4', '#9384ff', '#58a7ff', '#f5b749']
export function current(data, now) {
  return Boolean(
    data?.fresh &&
    data.workloads.length &&
    data.workloads.every((p) => now - Date.parse(p.observed_at) <= 1000 * data.policy.fresh_s),
  )
}
export function projection(p) {
  if (p.status !== 'predicted_failure' || !(p.eta_seconds > 0)) return null
  return Date.parse(p.observed_at) + p.eta_seconds * 1000
}
// Display the CLI forecast at its own scrape. Never attach it to a later
// observer sample or a different incarnation of the target.
export function controllerSeries(pods, event) {
  if (!event || !projection(event)) return []
  const target = pods.find(p => p.pod_uid === event.pod_uid &&
    p.container_id === event.container_id && p.limit_bytes === event.limit_bytes)
  if (!target) return []
  const points = target.points.filter(q => Date.parse(q.at) < Date.parse(event.observed_at))
  points.push({ at:event.observed_at, bytes:event.usage_bytes })
  return [{...event, color:target.color, points}]
}
export function timeline(events, detected) {
  const rows = []
  for (const e of events) {
    if (e.event === 'recovery_candidate')
      rows.push({ time: e.prediction.timestamp, event: 'Forecast', detail: e.prediction.pod })
    if (e.started_at && e.event === 'recovery_initiated')
      rows.push({ time: e.started_at, event: 'Eligible', detail: e.reason })
    if (e.replacement && detected)
      rows.push({ time: detected, event: 'Replacement detected', detail: e.replacement.pod })
    if (e.replacement_ready_at)
      rows.push({ time: e.replacement_ready_at, event: 'Replacement Ready', detail: e.replacement?.pod })
    rows.push({ time: e.timestamp, event: label(e.event), detail: label(e.reason) })
  }
  return rows.sort((a, b) => Date.parse(a.time) - Date.parse(b.time))
}
export async function get(path) {
  const r = await fetch('/api/v1/' + path, { signal: AbortSignal.timeout(3500) })
  if (!r.ok) throw Error('Unavailable')
  return r.json()
}
