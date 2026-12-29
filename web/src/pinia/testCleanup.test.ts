import { createPinia, setActivePinia } from 'pinia'
import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest'
import { useUserStore } from './modules/user'

// The user store polls the cookies. A poll that is left over fires after jsdom
// is gone and fails the whole run with "document is not defined".
describe('Stores after a test', () => {
  beforeAll(() => {
    vi.useFakeTimers()
  })
  afterAll(() => {
    vi.useRealTimers()
  })

  it('poll the cookies while the test runs', () => {
    setActivePinia(createPinia())
    useUserStore()
    // One-off timers are done by then; what is left repeats.
    vi.advanceTimersByTime(1000)
    expect(vi.getTimerCount()).toBe(1)
  })

  it('are disposed before the next test', () => {
    expect(vi.getTimerCount()).toBe(0)
  })
})
