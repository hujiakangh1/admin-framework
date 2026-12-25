import { AxiosError, type InternalAxiosRequestConfig } from 'axios'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp } from 'vue'
import { emitter } from '@/utils/bus'
import router from '@/router/index'
import service from '@/utils/request'
import { useUserStore } from './user'

type Reply = { status?: number; body: unknown }

const credentials = { username: 'admin', password: 'secret1' }
const accepted = (defaultRouter: string): Reply => ({
  body: {
    code: 0,
    msg: '登录成功',
    data: {
      token: 'issued-token',
      user: { uuid: 'u', nickName: 'n', headerImg: '', authority: { defaultRouter } }
    }
  }
})
const noMenus: Reply = { body: { code: 0, msg: '', data: { menus: [] } } }

// Only the network is faked: stores, router and interceptors are the real ones.
function serve(replies: Record<string, Reply>) {
  service.defaults.adapter = async (config: InternalAxiosRequestConfig) => {
    const { status = 200, body } = replies[String(config.url)]
    const response = {
      data: body,
      status,
      statusText: '',
      headers: {},
      config
    }
    if (status >= 400)
      throw new AxiosError('failed', undefined, config, null, response)
    return response
  }
}

describe('Login outcome', () => {
  const globalError = vi.fn()
  const originalAdapter = service.defaults.adapter

  beforeEach(async () => {
    const pinia = createPinia()
    createApp({}).use(pinia).use(router)
    setActivePinia(pinia)
    vi.spyOn(console, 'error').mockImplementation(() => {})
    globalError.mockClear()
    emitter.on('show-error', globalError)
    await router.replace('/login')
  })
  afterEach(async () => {
    emitter.off('show-error', globalError)
    await useUserStore().ClearStorage()
    document.body.innerHTML = ''
    service.defaults.adapter = originalAdapter
    vi.restoreAllMocks()
  })

  it('passes on why the server refused the login', async () => {
    serve({
      '/base/login': {
        body: { code: 7, msg: '验证码错误', data: { reason: 'captcha_invalid' } }
      }
    })
    expect(await useUserStore().LoginIn(credentials)).toEqual({
      ok: false,
      reason: 'rejected',
      rejection: 'captcha_invalid',
      message: '验证码错误'
    })
  })

  it.each([
    ['an error status', { status: 500, body: { code: 7, msg: 'boom' } }],
    ['a business failure', { body: { code: 7, msg: '获取失败', data: {} } }]
  ])('signs out again when the menus come back with %s', async (_, menus) => {
    serve({ '/base/login': accepted('dashboard'), '/menu/getMenu': menus })
    const store = useUserStore()

    expect(await store.LoginIn(credentials)).toEqual({ ok: false, reason: 'entry' })
    expect(store.token).toBe('')
    expect(document.cookie).not.toContain('issued-token')
    // The login card reports this one, so no dialog and no toast on top of it.
    expect(globalError).not.toHaveBeenCalled()
    expect(document.querySelector('.el-message')).toBeNull()
  })

  it.each(['/login', '/login?redirect=/admin'])(
    'signs out again when the role has no usable home page (%s)',
    async (path) => {
      serve({ '/base/login': accepted('missing-page'), '/menu/getMenu': noMenus })
      await router.replace(path)
      const store = useUserStore()

      expect(await store.LoginIn(credentials)).toEqual({ ok: false, reason: 'no-home' })
      expect(store.token).toBe('')
      expect(router.currentRoute.value.name).toBe('Login')
    }
  )

  it('keeps the session when the home page opens', async () => {
    serve({ '/base/login': accepted('ScanUpload'), '/menu/getMenu': noMenus })
    const store = useUserStore()

    expect(await store.LoginIn(credentials)).toEqual({ ok: true })
    expect(store.token).toBe('issued-token')
    expect(router.currentRoute.value.name).toBe('ScanUpload')
  })
})
