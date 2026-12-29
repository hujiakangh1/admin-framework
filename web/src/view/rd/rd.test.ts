import { Blob as NodeBlob } from 'node:buffer'
import { AxiosError, type InternalAxiosRequestConfig } from 'axios'
import ElementPlus from 'element-plus'
import { createPinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, type App, type Component } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import service from '@/utils/request'
import { exportRdMonth } from '@/api/rdProject'
import type { RdWeek } from '@/types/rdProject'
import Mobile from './mobile/index.vue'
import { choices, dayTotal, editableInput, restore } from './mobile/week'
import {
  addDays,
  beijingToday,
  lastMonth,
  mondayOf,
  parsePeople,
  statusChoices
} from './rdView'
import Timesheets from './timesheets/index.vue'

const days = [28, 29, 30, 31].map((day) => `2026-12-${day}`)
const makeWeek = (): RdWeek => ({
  name: '员工一',
  monday: '2026-12-28',
  days: [...days, '2027-01-01', '2027-01-02', '2027-01-03'].map((date) => ({
    date,
    locked: false,
    future: date > '2026-12-30'
  })),
  lines: [
    {
      date: '2026-12-30',
      target: 'p:1',
      label: 'P1 项目一',
      hours: 4,
      note: '',
      status: 'returned',
      reason: '写错了'
    },
    {
      date: '2026-12-29',
      target: 'common',
      label: '研发公共',
      hours: 2,
      note: '',
      status: 'confirmed',
      reason: ''
    }
  ],
  targets: [
    { target: 'p:1', label: 'P1 项目一', dates: days },
    { target: 'common', label: '研发公共', dates: days },
    { target: 'n:生产部', label: '非研发：生产部', dates: days }
  ],
  manages: false
})

describe('dates and lists', () => {
  it('works with Beijing weeks and months', () => {
    expect(mondayOf('2027-01-03')).toBe('2026-12-28')
    expect(mondayOf('2026-12-28')).toBe('2026-12-28')
    expect(addDays('2026-12-28', 7)).toBe('2027-01-04')
    expect(lastMonth('2027-01-15')).toBe('2026-12')
    expect(beijingToday(new Date('2026-12-28T16:30:00Z'))).toBe('2026-12-29')
  })

  it('reads pasted people', () => {
    expect(parsePeople('E1\t员工一\t研发一部\r\n\nE2,员工二,研发一部')).toEqual(
      [
        {
          employeeNo: 'E1',
          name: '员工一',
          department: '研发一部',
          enabled: true
        },
        {
          employeeNo: 'E2',
          name: '员工二',
          department: '研发一部',
          enabled: true
        }
      ]
    )
    expect(() => parsePeople('E1\t员工一')).toThrow('第 1 行')
  })

  it('offers only allowed states', () => {
    expect(statusChoices('paused').map((one) => one.value)).toEqual([
      'active',
      'closed'
    ])
    expect(statusChoices('closed')).toEqual([])
  })
})

describe('week', () => {
  it('sends only what can be changed', () => {
    const week = makeWeek()
    expect(editableInput(week)).toEqual([
      { date: '2026-12-30', target: 'p:1', hours: 4, note: '' }
    ])
    expect(choices(week, '2026-12-30').map((one) => one.target)).toEqual([
      'common',
      'n:生产部'
    ])
    expect(dayTotal(week.lines, '2026-12-29')).toBe(2)
    week.days[2]!.locked = true
    expect(editableInput(week)).toEqual([])
  })

  it('restores unsaved hours but not over confirmed ones', () => {
    const week = makeWeek()
    restore(week, [
      { date: '2026-12-30', target: 'n:生产部', hours: 1, note: 'a' },
      { date: '2026-12-29', target: 'common', hours: 9, note: '' },
      { date: '2026-12-30', target: 'p:9', hours: 1, note: '' }
    ])
    expect(week.lines.map((line) => [line.target, line.hours])).toEqual([
      ['common', 2],
      ['n:生产部', 1]
    ])
  })
})

const originalAdapter = service.defaults.adapter
type Reply = (_config: InternalAxiosRequestConfig) => unknown
let replies: Record<string, Reply>
let calls: { name: string; data: unknown; token: unknown }[]
let app: App | undefined

const text = () => document.body.textContent ?? ''
const press = (name: string) =>
  [...document.querySelectorAll('button')]
    .filter((one) => one.textContent?.trim() === name)
    .pop()!
    .click()
const until = (ready: () => void) => vi.waitFor(ready, { timeout: 8000 })
const called = (name: string) => calls.filter((call) => call.name === name)

async function open(page: Component, path = '/timesheet') {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/timesheet', name: 'RdTimesheet', component: page }]
  })
  await router.push(path)
  const root = document.createElement('div')
  document.body.append(root)
  app = createApp(page).use(router).use(createPinia()).use(ElementPlus)
  app.mount(root)
  return router
}

// Only the network is faked.
beforeEach(() => {
  vi.spyOn(console, 'error').mockImplementation(() => {})
  sessionStorage.clear()
  calls = []
  replies = {
    'get /rd/my/week': makeWeek,
    'put /rd/my/week': () => null,
    'get /rd/my/loginUrl': () => '#login',
    'post /rd/my/login': () => 'token-1'
  }
  service.defaults.adapter = async (config) => {
    const name = `${config.method} ${config.url}`
    calls.push({
      name,
      data: config.data ? JSON.parse(config.data) : config.params,
      token: config.headers.get('x-rd-token')
    })
    const result = replies[name]?.(config)
    const response = {
      data: { code: 0, data: result, msg: '' } as unknown,
      status: 200,
      statusText: '',
      headers: {},
      config
    }
    if (result instanceof Error) {
      if (result.message === '401') {
        response.status = 401
        throw new AxiosError('401', '', config, null, response)
      }
      response.data = { code: 7, data: null, msg: result.message }
    }
    return response
  }
})

afterEach(() => {
  app?.unmount()
  app = undefined
  document.body.innerHTML = ''
  service.defaults.adapter = originalAdapter
  vi.restoreAllMocks()
})

describe('timesheet page', () => {
  it('starts a Feishu login with a random state', async () => {
    await open(Mobile)
    await until(() => expect(called('get /rd/my/loginUrl')).toHaveLength(1))
    const { state, redirectUri } = called('get /rd/my/loginUrl')[0]!
      .data as Record<string, string>
    expect(state).toMatch(/^[0-9a-f]{32}$/)
    expect(sessionStorage.getItem('rd-timesheet-state')).toBe(state)
    expect(redirectUri).toBe(`${window.location.origin}/timesheet`)
  })

  it('refuses a code that this browser did not ask for', async () => {
    sessionStorage.setItem('rd-timesheet-state', 'mine')
    await open(Mobile, '/timesheet?code=c&state=other')
    await until(() => expect(text()).toContain('登录没有完成'))
    expect(called('post /rd/my/login')).toHaveLength(0)
  })

  it('signs in, removes the code and shows the week', async () => {
    sessionStorage.setItem('rd-timesheet-state', 'mine')
    const router = await open(Mobile, '/timesheet?code=c&state=mine')
    await until(() => expect(text()).toContain('P1 项目一'))
    expect(router.currentRoute.value.fullPath).toBe('/timesheet')
    expect(called('get /rd/my/week')[0]!.token).toBe('token-1')
    expect(text()).toContain('退回原因：写错了')
    expect(text()).not.toContain('待我确认')
  })

  it('shows why a login is refused and does not retry by itself', async () => {
    replies['post /rd/my/login'] = () => new Error('不在研发人员名单里')
    sessionStorage.setItem('rd-timesheet-state', 'mine')
    await open(Mobile, '/timesheet?code=c&state=mine')
    await until(() => expect(text()).toContain('不在研发人员名单里'))
    expect(called('get /rd/my/loginUrl')).toHaveLength(0)
  })

  it('submits after a confirmation', async () => {
    sessionStorage.setItem('rd-timesheet-token', 'token-1')
    await open(Mobile)
    await until(() => expect(text()).toContain('P1 项目一'))
    press('提交本周')
    await until(() => expect(text()).toContain('合计 6 小时'))
    press('提交')
    await until(() => expect(called('put /rd/my/week')).toHaveLength(1))
    expect(called('put /rd/my/week')[0]!.data).toEqual({
      monday: '2026-12-28',
      lines: [{ date: '2026-12-30', target: 'p:1', hours: 4, note: '' }],
      submit: true
    })
  })

  it('keeps unsaved hours when the sign-in has ended', async () => {
    sessionStorage.setItem('rd-timesheet-token', 'token-1')
    replies['put /rd/my/week'] = () => new Error('401')
    await open(Mobile)
    await until(() => expect(text()).toContain('P1 项目一'))
    press('保存草稿')
    await until(() => expect(called('get /rd/my/loginUrl')).toHaveLength(1))
    expect(sessionStorage.getItem('rd-timesheet-token')).toBeNull()
    expect(
      JSON.parse(sessionStorage.getItem('rd-timesheet-unsaved')!).lines
    ).toHaveLength(1)

    app?.unmount()
    document.body.innerHTML = ''
    sessionStorage.setItem('rd-timesheet-token', 'token-2')
    await open(Mobile)
    await until(() => expect(text()).toContain('已恢复'))
    expect(sessionStorage.getItem('rd-timesheet-unsaved')).toBeNull()
  })
})

describe('admin timesheets', () => {
  it('counts the people without hours', async () => {
    replies['get /rd/timesheet/progress'] = () =>
      ['E1', 'E2'].map((employeeNo, index) => ({
        employeeNo,
        name: employeeNo,
        department: '研发一部',
        draft: 1,
        submitted: index,
        confirmed: 0
      }))
    await open(Timesheets)
    await until(() => expect(text()).toContain('只看还没提交的（1 人）'))
  })

  it('shows why an export is refused', async () => {
    service.defaults.adapter = async (config) => ({
      data: new NodeBlob(['{"code":7,"msg":"月份不对"}'], {
        type: 'application/json'
      }),
      status: 200,
      statusText: '',
      headers: {},
      config
    })
    app = createApp({ render: () => null }).use(createPinia())
    app.mount(document.createElement('div'))
    await expect(exportRdMonth('2026')).rejects.toThrow('月份不对')
  })
})
