import Nprogress from 'nprogress'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { RouteLocationNormalized } from 'vue-router'
import { createNavigationErrorHandler } from '@/permission'

const to = (meta: Record<string, unknown>) => ({ meta }) as unknown as RouteLocationNormalized

describe('navigation errors', () => {
  beforeEach(() => void vi.spyOn(console, 'error').mockImplementation(() => {}))
  afterEach(() => vi.restoreAllMocks())

  it('tells an admin user that the page did not load', () => {
    const notify = vi.fn()
    createNavigationErrorHandler(notify)(new Error('chunk'), to({}))
    expect(notify).toHaveBeenCalledWith('页面加载失败，请刷新页面后重试')
  })

  it('stays silent on the public site', () => {
    const notify = vi.fn()
    createNavigationErrorHandler(notify)(new Error('chunk'), to({ public: true }))
    expect(notify).not.toHaveBeenCalled()
  })

  it('removes the progress bar for good', async () => {
    vi.useFakeTimers()
    Nprogress.start()
    await vi.advanceTimersByTimeAsync(1000)
    expect(document.querySelector('#nprogress')).not.toBeNull()
    createNavigationErrorHandler(vi.fn())(new Error('chunk'), to({}))
    await vi.advanceTimersByTimeAsync(5000)
    expect(document.querySelector('#nprogress')).toBeNull()
    vi.useRealTimers()
  })
})
