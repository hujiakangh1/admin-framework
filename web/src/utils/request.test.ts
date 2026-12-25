import type { AxiosAdapter } from 'axios'
import { ElMessage } from 'element-plus'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { emitter } from '@/utils/bus'
import { request } from './request'

const reply = (status: number, data: unknown): AxiosAdapter => async (config) => {
  const response = { data, status, statusText: '', headers: {}, config }
  if (status >= 400) throw Object.assign(new Error('failed'), { config, response, isAxiosError: true })
  return response
}
const denied = reply(200, { code: 7, data: {}, msg: '权限不足' })

describe('request quietError', () => {
  const showError = vi.fn()
  beforeEach(() => {
    vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener: vi.fn(), removeEventListener: vi.fn() }))
    setActivePinia(createPinia())
    emitter.on('show-error', showError)
  })
  afterEach(() => {
    emitter.off('show-error', showError)
    showError.mockReset()
    ElMessage.closeAll()
    document.body.innerHTML = ''
    vi.unstubAllGlobals()
  })

  it('shows the server message by default', async () => {
    await request({ url: '/x', adapter: denied, donNotShowLoading: true })
    expect(document.body.textContent).toContain('权限不足')
  })

  it('leaves the message to the caller when asked', async () => {
    const res = await request<{ msg: string }>({ url: '/x', adapter: denied, donNotShowLoading: true, quietError: true })
    expect(res.msg).toBe('权限不足')
    expect(document.body.textContent).not.toContain('权限不足')
  })

  it('still rejects a server error, without the error dialog', async () => {
    await expect(request({ url: '/x', adapter: reply(500, {}), donNotShowLoading: true, quietError: true })).rejects.toThrow()
    expect(showError).not.toHaveBeenCalled()
  })

  it('never hides an expired login', async () => {
    await expect(request({ url: '/x', adapter: reply(401, {}), donNotShowLoading: true, quietError: true })).rejects.toThrow()
    expect(showError).toHaveBeenCalledWith(expect.objectContaining({ code: '401' }))
  })
})
