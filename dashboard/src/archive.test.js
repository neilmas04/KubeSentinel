// Exercise the projection branch offline with the existing Phase 3 measurement.
import { readFileSync } from 'node:fs'
import { render } from 'svelte/server'
import { expect, it } from 'vitest'
import Chart from './Chart.svelte'
import History from './History.svelte'
import { timeline, projection, controllerSeries } from './data'

const events = readFileSync('../experiments/results/phase3/recovery.jsonl', 'utf8')
  .trim()
  .split(/\r?\n/)
  .map((row) => JSON.parse(row))
it('uses the CLI decision sample only for the matching incarnation',()=>{
 const p=events.at(-1).prediction
 const observer={...p,status:'healthy',points:[{at:p.timestamp,bytes:p.usage_bytes}]}
 expect(controllerSeries([observer],null)).toEqual([])
 expect(controllerSeries([{...observer,container_id:'different'}],p)).toEqual([])
 const [series]=controllerSeries([observer],p)
 expect(series.points).toEqual([{at:p.observed_at,bytes:p.usage_bytes}])
 expect(series.eta_seconds).toBe(p.eta_seconds)
 expect(observer.status).toBe('healthy')
})
it('renders the measured ETA as a dashed guide only for a qualifying forecast', () => {
  const p = events.at(-1).prediction
  const points = [{ at: p.observed_at, bytes: p.usage_bytes }]
  expect(projection(p)).toBeCloseTo(Date.parse(p.observed_at) + p.eta_seconds * 1000, 1)
  const chart = (forecast) => render(Chart, { props: { pods: [{ ...p, points }], forecast } }).body
  expect(chart(true)).toContain('projected to ETA')
  expect(chart(true)).toContain('stroke-dasharray="6 4"')
  expect(chart(false)).not.toContain('projected to ETA')
})
it('keeps the verified archival action separate from session decisions', () => {
  const final = events.at(-1)
  const rows = timeline(events)
  expect(rows.at(-1).event).toBe('Recovery verified')
  const html = render(History, { props: { events, archive: true } }).body
  expect(html).toContain('Historical')
  expect(html).toContain(final.action_id)
  expect(html).toContain(final.replacement.pod)
  expect(html).toContain(final.prediction.pod_uid)
  expect(html).toContain(final.replacement.pod_uid)
  expect(html).not.toContain('Current session')
})
