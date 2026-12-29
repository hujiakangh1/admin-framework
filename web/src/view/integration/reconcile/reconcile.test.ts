import { AxiosError, type InternalAxiosRequestConfig } from 'axios'
import ElementPlus from 'element-plus'
import { createPinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, type App } from 'vue'
import service from '@/utils/request'
import type { ReconcileCheck } from '@/types/integrationReconcile'
import Page from './index.vue'
import { checkNote, checkTag, kindLabel } from './reconcileView'

const check: ReconcileCheck = {
  name: 'feishu_expense',
  title: '飞书报销 ↔ 金蝶费用报销单',
  active: true,
  status: 'success',
  message: '',
  compared: 12,
  open: 1,
  ignored: 0,
  checkedAt: null,
  okAt: null
}
const overview = {
  enabled: false,
  runAt: '06:30',
  nextRunAt: null,
  lastRunAt: null,
  running: false,
  checks: [check]
}
const item = {
  ID: 5,
  check: check.name,
  bizKey: 'S-1',
  kind: 'target_missing',
  detail: '说明文字',
  status: 'open',
  firstSeenAt: '2026-12-29T00:00:00Z',
  lastSeenAt: '2026-12-29T00:00:00Z',
  reason: ''
}

const originalAdapter = service.defaults.adapter
let replies: Record<string, unknown>
let calls: { name: string; data?: unknown; params?: unknown }[]
let app: App

const text = () => document.body.textContent ?? ''
const button = (name: string) =>
  [...document.querySelectorAll('button')].filter(
    (one) => one.textContent?.trim() === name
  )
const until = (ready: () => void) => vi.waitFor(ready, { timeout: 8000 })
const count = (name: string) => calls.filter((c) => c.name === name).length

// Only the network is faked.
beforeEach(() => {
  vi.spyOn(console, 'error').mockImplementation(() => {})
  calls = []
  replies = {
    'get overview': { code: 0, data: overview },
    'get itemList': { code: 0, data: { list: [item], total: 1 } },
    'post run': { code: 0 },
    'put setting': { code: 0 },
    'post action': { code: 0, data: 1 }
  }
  service.defaults.adapter = async (options: InternalAxiosRequestConfig) => {
    const name = `${options.method} ${String(options.url).split('/').pop()}`
    calls.push({
      name,
      data: options.data && JSON.parse(String(options.data)),
      params: options.params
    })
    const data = replies[name]
    if (!data) throw new AxiosError('offline', undefined, options)
    return { data, status: 200, statusText: '', headers: {}, config: options }
  }
  app = createApp(Page)
  app
    .use(createPinia())
    .use(ElementPlus)
    .mount(document.body.appendChild(document.createElement('div')))
})
afterEach(() => {
  app.unmount()
  document.body.innerHTML = ''
  service.defaults.adapter = originalAdapter
  vi.restoreAllMocks()
})

describe('Reconcile page', () => {
  it('shows open differences and saves the setting', async () => {
    await until(() => expect(text()).toContain('核对了 12 条'))
    await until(() => expect(text()).toContain('金蝶查不到'))
    expect(calls.find((c) => c.name === 'get itemList')?.params).toMatchObject({
      status: 'open'
    })
    document.querySelector<HTMLElement>('.el-switch')?.click()
    button('保存')[0].click()
    await until(() => expect(count('put setting')).toBe(1))
    expect(calls.find((c) => c.name === 'put setting')?.data).toEqual({
      enabled: true,
      runAt: '06:30'
    })
  })

  it('reloads the list when a run is over', async () => {
    await until(() => expect(text()).toContain('核对了 12 条'))
    replies['get overview'] = { code: 0, data: { ...overview, running: true } }
    button('立即对账')[0].click()
    await until(() => expect(text()).toContain('正在对账'))
    replies['get overview'] = { code: 0, data: overview }
    await until(() => expect(count('get itemList')).toBe(2))
    expect(button('立即对账')).toHaveLength(1)
  }, 10000)

  it('ignores only with a reason', async () => {
    await until(() => expect(button('忽略')).toHaveLength(2))
    button('忽略')[1].click()
    const input = await vi.waitUntil(() =>
      document.querySelector<HTMLInputElement>('.el-message-box input')
    )
    const confirm = () =>
      document
        .querySelector<HTMLElement>('.el-message-box .el-button--primary')
        ?.click()
    confirm()
    await until(() => expect(text()).toContain('请填写原因'))
    expect(count('post action')).toBe(0)
    input.value = ' 已核对 '
    input.dispatchEvent(new Event('input'))
    await until(() => {
      confirm()
      expect(count('post action')).toBe(1)
    })
    expect(calls.find((c) => c.name === 'post action')?.data).toEqual({
      action: 'ignore',
      ids: [5],
      reason: '已核对'
    })
  })
})

describe('Reconcile labels', () => {
  it('does not show a failed or unused check as fine', () => {
    const failed = { ...check, status: 'failed', message: '连接失败' }
    expect(checkTag(failed).type).toBe('danger')
    expect(checkNote(failed)).toBe('连接失败')
    expect(checkNote({ ...failed, okAt: '2026-12-29T00:00:00Z' })).toContain(
      '上次完成时'
    )
    expect(checkTag({ ...check, active: false }).label).toBe('未开启')
    expect(checkTag({ ...check, status: '' }).label).toBe('还没有对账')
    expect(kindLabel('new_code')).toBe('new_code')
  })
})
