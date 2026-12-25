import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createRefresher } from './refresher'

describe('refresher', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  const setup = (fetch: () => Promise<number>) => {
    const show = vi.fn()
    const fetchSpy = vi.fn(fetch)
    return { show, fetch: fetchSpy, ...createRefresher(fetchSpy, show, 60_000) }
  }

  it('reloads every interval until stopped', async () => {
    const r = setup(async () => 1)
    await r.refresh()
    await vi.advanceTimersByTimeAsync(120_000)
    expect(r.fetch).toHaveBeenCalledTimes(3)
    r.stop()
    await vi.advanceTimersByTimeAsync(120_000)
    expect(r.fetch).toHaveBeenCalledTimes(3)
  })

  it('stops after a failure and resumes after any later success', async () => {
    let ok = false
    const r = setup(async () => {
      if (!ok) throw new Error('down')
      return 1
    })
    await r.refresh()
    expect(r.show).toHaveBeenLastCalledWith(undefined)
    await vi.advanceTimersByTimeAsync(180_000)
    expect(r.fetch).toHaveBeenCalledTimes(1)
    ok = true
    await r.refresh()
    expect(r.show).toHaveBeenLastCalledWith(1)
    await vi.advanceTimersByTimeAsync(60_000)
    expect(r.fetch).toHaveBeenCalledTimes(3)
  })

  it('stops when a load outside the timer fails', async () => {
    let ok = true
    const r = setup(async () => {
      if (!ok) throw new Error('down')
      return 1
    })
    await r.refresh()
    ok = false
    await r.refresh()
    await vi.advanceTimersByTimeAsync(180_000)
    expect(r.fetch).toHaveBeenCalledTimes(2)
  })

  it('keeps one timer after two quick loads', async () => {
    const r = setup(async () => 1)
    await Promise.all([r.refresh(), r.refresh()])
    await vi.advanceTimersByTimeAsync(60_000)
    expect(r.fetch).toHaveBeenCalledTimes(3)
    r.stop()
    await vi.advanceTimersByTimeAsync(180_000)
    expect(r.fetch).toHaveBeenCalledTimes(3)
  })

  it('drops an answer that a newer load has overtaken', async () => {
    const answers: ((_value: number) => void)[] = []
    const r = setup(() => new Promise((resolve) => answers.push(resolve)))
    const first = r.refresh()
    const second = r.refresh()
    answers[1](2)
    await second
    answers[0](1)
    await first
    expect(r.show.mock.calls).toEqual([[2]])
  })

  it('shows and schedules nothing once stopped', async () => {
    const r = setup(async () => 1)
    const pending = r.refresh()
    r.stop()
    await pending
    await vi.advanceTimersByTimeAsync(60_000)
    expect(r.show).not.toHaveBeenCalled()
    expect(r.fetch).toHaveBeenCalledTimes(1)
  })
})
