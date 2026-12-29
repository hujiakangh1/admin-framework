import type { InternalAxiosRequestConfig } from 'axios'
import ElementPlus from 'element-plus'
import { createPinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, type App } from 'vue'
import service from '@/utils/request'
import VisitsPage from './index.vue'

type Reply = { code: number; msg?: string; data?: unknown }
const originalAdapter = service.defaults.adapter
const replies: Record<
  string,
  (_config: InternalAxiosRequestConfig) => Reply | Promise<Reply>
> = {}
const requests: { name: string; params?: any; data?: any }[] = []
let app: App

const visit = (id: number, more: Record<string, unknown> = {}) => ({
  id,
  startedAt: '2026-12-28T02:21:00Z',
  lastSeenAt: '2026-12-28T02:30:00Z',
  source: '直接打开',
  linkId: 0,
  linkName: '',
  region: '',
  ip: `203.0.113.${id}`,
  device: 'Windows',
  browser: 'Edge',
  pages: [{ path: '/', title: '首页', viewedAt: '2026-12-28T02:21:00Z' }],
  ...more
})
const fromLink = visit(1, {
  source: 'BOSS直聘',
  linkId: 7,
  linkName: '甲公司-简历',
  region: '上海',
  pages: [
    { path: '/', title: '首页', viewedAt: '2026-12-28T02:21:00Z' },
    {
      path: '/cases/warehouse',
      title: '仓库集成',
      viewedAt: '2026-12-28T02:22:00Z'
    }
  ]
})
const listOf = (...list: unknown[]): Reply => ({
  code: 0,
  data: { list, total: list.length, page: 1, pageSize: 10 }
})
const link = (id: number, name: string, code: string) => ({
  id,
  name,
  code,
  visits: 3,
  lastVisitAt: '2026-12-28T02:30:00Z',
  createdAt: '2026-12-28T01:00:00Z'
})

const page = () => document.body.textContent ?? ''
const shows = (text: string) =>
  vi.waitFor(() => expect(page()).toContain(text), { timeout: 3000 })
const click = (name: string) => {
  const target = [
    ...document.querySelectorAll<HTMLElement>('button, .el-tabs__item')
  ].find((item) => item.textContent?.trim() === name)
  expect(target, name).toBeTruthy()
  target?.click()
}
const lastListParams = () =>
  requests.filter((item) => item.name === 'get /blog/visits').slice(-1)[0]
    ?.params

function mount() {
  const root = document.body.appendChild(document.createElement('div'))
  app = createApp({ render: () => h(VisitsPage) })
  app.use(createPinia()).use(ElementPlus).mount(root)
}

// Only the network is faked.
beforeEach(() => {
  requests.length = 0
  Object.assign(replies, {
    'get /blog/visits': () => listOf(fromLink, visit(2)),
    'get /blog/visits/summary': () => ({
      code: 0,
      data: {
        today: { visitors: 5, views: 18 },
        last7Days: { visitors: 21, views: 96 },
        last30Days: { visitors: 64, views: 310 },
        popular: [{ path: '/cases/warehouse', title: '仓库集成', views: 32 }]
      }
    }),
    'get /blog/visitor-links': () => ({
      code: 0,
      data: { list: [link(7, '甲公司-简历', 'abcd2345')] }
    })
  })
  service.defaults.adapter = async (options: InternalAxiosRequestConfig) => {
    const name = `${options.method} ${options.url}`
    requests.push({
      name,
      params: options.params,
      data: options.data && JSON.parse(String(options.data))
    })
    const data = await replies[name](options)
    return { data, status: 200, statusText: '', headers: {}, config: options }
  }
})
afterEach(() => {
  app.unmount()
  document.body.innerHTML = ''
  service.defaults.adapter = originalAdapter
  vi.restoreAllMocks()
})

describe('Visitor records page', () => {
  it('shows the totals, popular content and who read what', async () => {
    mount()
    await shows('首页 → 仓库集成')
    for (const text of [
      '甲公司-简历',
      'BOSS直聘',
      '上海',
      '203.0.113.2',
      '未知地区',
      'Windows / Edge',
      '直接打开',
      '32 次'
    ])
      expect(page()).toContain(text)
    const totals = [...document.querySelectorAll('.visit-total')].map((item) =>
      item.textContent?.replace(/\s+/g, '')
    )
    expect(totals).toEqual([
      '今日5人18次浏览',
      '近7天21人96次浏览',
      '近30天64人310次浏览'
    ])
  })

  it('says so when loading fails, and recovers on refresh', async () => {
    const working = replies['get /blog/visits']
    replies['get /blog/visits'] = () => ({ code: 7, data: {}, msg: '操作失败' })
    mount()
    await shows('访客记录加载失败，请点击刷新重试。')
    replies['get /blog/visits'] = working
    click('刷新')
    await shows('首页 → 仓库集成')
    expect(page()).not.toContain('访客记录加载失败')
  })

  it('opens the visits of one personal link', async () => {
    mount()
    await shows('首页 → 仓库集成')
    click('专属链接')
    await shows(`${window.location.origin}/?ref=abcd2345`)
    replies['get /blog/visits'] = () => listOf(fromLink)
    click('查看记录')
    await vi.waitFor(() =>
      expect(lastListParams()).toMatchObject({ page: 1, linkId: 7 })
    )
    await vi.waitFor(() => expect(page()).not.toContain('203.0.113.2'))
  })

  it('shows the last chosen filter even when answers arrive out of order', async () => {
    mount()
    await shows('203.0.113.2')
    let answer: (_reply: Reply) => void = () => {}
    replies['get /blog/visits'] = () =>
      new Promise<Reply>((resolve) => (answer = resolve))
    click('刷新')
    await vi.waitFor(() => expect(requests.length).toBeGreaterThan(3))
    const slow = answer
    replies['get /blog/visits'] = () => listOf(fromLink)
    click('专属链接')
    click('查看记录')
    await vi.waitFor(() => expect(page()).not.toContain('203.0.113.2'))
    slow(listOf(visit(9)))
    await new Promise((resolve) => setTimeout(resolve, 30))
    expect(page()).not.toContain('203.0.113.9')
  })

  it('creates a personal link', async () => {
    replies['post /blog/visitor-links'] = () => {
      replies['get /blog/visitor-links'] = () => ({
        code: 0,
        data: {
          list: [
            link(8, '乙公司-简历', 'wxyz6789'),
            link(7, '甲公司-简历', 'abcd2345')
          ]
        }
      })
      return { code: 0, data: link(8, '乙公司-简历', 'wxyz6789') }
    }
    mount()
    await shows('首页 → 仓库集成')
    click('专属链接')
    click('新建专属链接')
    const input = await vi.waitFor(() => {
      const found = document.querySelector<HTMLInputElement>(
        '.el-dialog input[type="text"]'
      )
      expect(found).toBeTruthy()
      return found!
    })
    click('保存')
    await shows('请填写名字')
    input.value = ' 乙公司-简历 '
    input.dispatchEvent(new Event('input'))
    click('保存')
    await shows('/?ref=wxyz6789')
    expect(
      requests.find((item) => item.name === 'post /blog/visitor-links')?.data
    ).toEqual({ name: '乙公司-简历' })
  })

  it('renames a link, and clears the filter of a deleted one', async () => {
    let name = '甲公司-简历'
    replies['get /blog/visitor-links'] = () => ({
      code: 0,
      data: { list: name ? [link(7, name, 'abcd2345')] : [] }
    })
    replies['put /blog/visitor-links/7'] = () => {
      name = '甲公司-二面'
      return { code: 0, data: link(7, name, 'abcd2345') }
    }
    replies['delete /blog/visitor-links/7'] = () => {
      name = ''
      return { code: 0, data: {} }
    }
    mount()
    await shows('首页 → 仓库集成')
    click('专属链接')
    click('查看记录')
    await vi.waitFor(() => expect(lastListParams()?.linkId).toBe(7))

    click('改名')
    const input = await vi.waitFor(() => {
      const found = document.querySelector<HTMLInputElement>(
        '.el-dialog input[type="text"]'
      )
      expect(found?.value).toBe('甲公司-简历')
      return found!
    })
    input.value = '甲公司-二面'
    input.dispatchEvent(new Event('input'))
    click('保存')
    await vi.waitFor(() =>
      expect(document.querySelector('#pane-links')?.textContent).toContain(
        '甲公司-二面'
      )
    )
    expect(lastListParams()?.linkId).toBe(7)

    click('删除')
    await shows('已有的访问记录会保留')
    document
      .querySelector<HTMLElement>('.el-message-box .el-button--primary')
      ?.click()
    await shows('还没有专属链接')
    await vi.waitFor(() => expect(lastListParams()?.linkId).toBeUndefined())
  })
})
