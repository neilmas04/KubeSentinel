import { it, expect, vi } from 'vitest'
import { pageIndex, routes, current, projection, duration, timeline, get } from './data'
it('routes all six pages and falls back to Overview', () => {
  routes.forEach((r, i) => expect(pageIndex('#' + r)).toBe(i))
  expect(pageIndex('#unknown')).toBe(0)
})
it('hides disconnected, empty and stale snapshots', () => {
  const d = { fresh: true, workloads: [], policy: { fresh_s: 30 } }
  expect(current(null, 0)).toBe(false)
  expect(current(d, 0)).toBe(false)
  d.workloads.push({ observed_at: new Date(0).toISOString() })
  expect(current(d, 30000)).toBe(true)
  expect(current(d, 30001)).toBe(false)
})
it('does not invent a projection during collection or healthy operation', () => {
  const p = { observed_at: new Date(0).toISOString(), eta_seconds: 12 }
  for (const status of ['warming_up', 'healthy', 'invalid_data', 'stale_data'])
    expect(projection({ ...p, status })).toBeNull()
  expect(projection({ ...p, status: 'predicted_failure' })).toBe(12000)
})
it('shows rejection without manufacturing a ready step', () => {
  expect(timeline([{ event: 'eviction_rejected', reason: 'api_rejected' }]).map((e) => e.event)).toEqual(
    ['Eviction rejected'],
  )
})
it('reports HTTP errors and recovers on a subsequent request', async () => {
  vi.stubGlobal(
    'fetch',
    vi
      .fn()
      .mockResolvedValueOnce({ ok: false })
      .mockResolvedValueOnce({ ok: true, json: () => [] }),
  )
  try {
    await expect(get('overview')).rejects.toThrow()
    expect(await get('overview')).toEqual([])
  } finally {
    vi.unstubAllGlobals()
  }
})
it('formats multi-day ETAs and missing limits', () => {
  expect(duration(172305.88)).toBe('47h 51m 46s')
  expect(duration(undefined)).toBe('Unavailable')
})
