import type { InternalAxiosRequestConfig } from 'axios'
import ElementPlus from 'element-plus'
import { createPinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, type App } from 'vue'
import type {
  ShortageAsk,
  ShortageCall,
  ShortageLine,
  ShortageList,
  ShortageReply
} from '@/types/shortage'
import service from '@/utils/request'
import Page from './index.vue'
import { describeEvidence } from './shortage'

const makeLine = (change: Partial<ShortageLine> = {}): ShortageLine => ({
  order: 'MO-1',
  list: 'PB-1',
  line: 3,
  product: 'CP-1',
  productName: '电风扇',
  material: 'WL-1',
  materialName: '风扇电机',
  unit: '个',
  needDate: '2027-01-02',
  overdue: true,
  required: 300,
  issued: 50,
  demand: 250,
  allocated: 160,
  short: 90,
  reasons: [
    {
      code: 'purchase_late',
      name: '采购到货晚',
      primary: true,
      covers: 90,
      evidence: [
        {
          kind: 'purchase',
          number: 'PO-1',
          qty: 90,
          date: '2027-01-08',
          days: 6
        }
      ],
      advice: '催采购订单 PO-1。'
    },
    {
      code: 'stock_unavailable',
      name: '库存不可用',
      primary: false,
      covers: 5,
      evidence: [{ kind: 'freeze', warehouse: '主仓', lot: 'L1', qty: 5 }],
      advice: '处理冻结库存。'
    }
  ],
  ...change
})
const makeList = (change: Partial<ShortageList> = {}): ShortageList => ({
  baseDate: '2027-01-04',
  from: '2027-01-04',
  to: '2027-01-17',
  summary: { orders: 9, materials: 20, earliest: '2027-01-02' },
  overdue: 1,
  byOrder: [{ order: 'MO-1', needDate: '2027-01-02', lines: 1 }],
  byReason: [{ code: 'purchase_late', name: '采购到货晚', lines: 1 }],
  total: 21,
  truncated: false,
  lines: [makeLine()],
  note: '',
  source: 'mock',
  loadedAt: '2027-01-04T01:00:00Z',
  model: { available: true, name: 'demo', problem: '' },
  ...change
})
const makeCall = (change: Partial<ShortageCall> = {}): ShortageCall => ({
  tool: 'query_shortages',
  title: '查询缺料清单',
  by: 'model',
  arguments: { days: 14 },
  millis: 3,
  rows: 21,
  documents: ['MO-1', 'PO-1'],
  error: '',
  ...change
})
const makeReply = (change: Partial<ShortageReply> = {}): ShortageReply => ({
  id: 1,
  conversation: 'c-1',
  status: 'answered',
  text: '共 **21** 条缺料，依据 PO-1。',
  note: '',
  calls: [makeCall()],
  lines: [makeLine()],
  ...change
})

const originalAdapter = service.defaults.adapter
let replies: Record<string, (data: Record<string, unknown>) => unknown>
let calls: { name: string; data: Record<string, unknown> }[]
let app: App | undefined

const text = () => document.body.textContent ?? ''
const button = (name: string) =>
  [...document.querySelectorAll('button')]
    .filter((one) => one.textContent?.trim() === name)
    .pop()
const until = (ready: () => void) => vi.waitFor(ready, { timeout: 8000 })
const called = (name: string) => calls.filter((call) => call.name === name)
const choose = (label: string) =>
  [...document.querySelectorAll<HTMLInputElement>('input[type=radio]')]
    .find((one) => one.closest('label')?.textContent?.trim() === label)!
    .click()

function open() {
  const root = document.createElement('div')
  document.body.append(root)
  app = createApp(Page).use(createPinia()).use(ElementPlus)
  app.mount(root)
}

// A stream that the test feeds.
function fakeAsk() {
  let feed!: ReadableStreamDefaultController<Uint8Array>
  const body = new ReadableStream<Uint8Array>({
    start: (controller) => void (feed = controller)
  })
  const fetched = vi.fn((_url: string, init: RequestInit) => {
    init.signal?.addEventListener('abort', () =>
      feed.error(new DOMException('', 'AbortError'))
    )
    return Promise.resolve(
      new Response(body, { headers: { 'Content-Type': 'text/event-stream' } })
    )
  })
  vi.stubGlobal('fetch', fetched)
  return {
    fetched,
    sent: (at = 0) =>
      JSON.parse(fetched.mock.calls[at]![1].body as string) as unknown,
    send: (name: string, data: unknown) =>
      feed.enqueue(
        new TextEncoder().encode(
          `event: ${name}\ndata: ${JSON.stringify(data)}\n\n`
        )
      ),
    end: () => feed.close()
  }
}

async function ask(question: string) {
  await until(() => expect(document.querySelector('textarea')).toBeTruthy())
  const area = document.querySelector('textarea')!
  area.value = question
  area.dispatchEvent(new Event('input'))
  await until(() => expect(button('发送')!.disabled).toBe(false))
  button('发送')!.click()
}

// Only the network is faked.
beforeEach(() => {
  calls = []
  replies = {
    'get /shortage/list': () => makeList(),
    'get /shortage/asks': () => ({ list: [], total: 0 }),
    'get /shortage/detail': () =>
      makeLine({
        allocations: [
          { kind: 'stock', warehouse: '主仓', lot: 'L9', qty: 60 },
          {
            kind: 'purchase',
            number: 'PO-9',
            line: 1,
            date: '2027-01-02',
            qty: 100
          }
        ]
      })
  }
  service.defaults.adapter = async (config: InternalAxiosRequestConfig) => {
    const name = `${config.method} ${config.url}`
    const data = (config.data ?? config.params ?? {}) as Record<string, unknown>
    calls.push({ name, data })
    const result = await replies[name]?.(data)
    return {
      data:
        result instanceof Error
          ? { code: 7, data: null, msg: result.message }
          : { code: 0, data: result, msg: '' },
      status: 200,
      statusText: '',
      headers: {},
      config
    }
  }
})

afterEach(() => {
  app?.unmount()
  app = undefined
  document.body.innerHTML = ''
  service.defaults.adapter = originalAdapter
  vi.unstubAllGlobals()
})

describe('shortage list', () => {
  it('opens with two weeks and marks demo data', async () => {
    open()
    await until(() => expect(text()).toContain('风扇电机'))
    expect(called('get /shortage/list')[0]!.data).toMatchObject({
      days: 14,
      page: 1
    })
    const cards = [...document.querySelectorAll('.shortage-card')].map(
      (one) => one.textContent
    )
    expect(cards[0]).toContain('9')
    expect(cards[1]).toContain('20')
    expect(cards[2]).toContain('2027-01-02')
    for (const words of [
      '模拟数据',
      '基准日 2027-01-04',
      '采购到货晚',
      '已逾期'
    ])
      expect(text()).toContain(words)
  })

  it('marks Kingdee data as read-only', async () => {
    replies['get /shortage/list'] = () => makeList({ source: 'kingdee' })
    open()
    await until(() => expect(text()).toContain('金蝶（只读）'))
    expect(text()).not.toContain('模拟数据')
  })

  it('asks for another period from the first page', async () => {
    open()
    await until(() => expect(text()).toContain('风扇电机'))
    choose('全部')
    await until(() => expect(called('get /shortage/list')).toHaveLength(2))
    const { data } = called('get /shortage/list')[1]!
    expect(data.days).toBeUndefined()
    expect(data.page).toBe(1)
  })

  it('tells why nothing is short', async () => {
    replies['get /shortage/list'] = () =>
      makeList({
        total: 0,
        lines: [],
        note: '数据中没有生产订单 MO-9。',
        summary: { orders: 0, materials: 0, earliest: '' }
      })
    open()
    await until(() => expect(text()).toContain('数据中没有生产订单 MO-9。'))
  })

  it('shows why loading failed and tries again', async () => {
    replies['get /shortage/list'] = () =>
      new Error('取数失败：读取采购订单失败')
    open()
    await until(() => expect(text()).toContain('取数失败：读取采购订单失败'))
    expect(document.querySelector('textarea')).toBeTruthy()
    replies['get /shortage/list'] = () => makeList()
    button('重试')!.click()
    await until(() => expect(text()).toContain('风扇电机'))
    expect(text()).not.toContain('取数失败')
  })

  it('ignores an old result that comes late', async () => {
    let late!: (list: ShortageList) => void
    replies['get /shortage/list'] = ({ days }) =>
      days === 14
        ? new Promise((resolve) => (late = resolve))
        : makeList({ lines: [makeLine({ materialName: '新结果' })] })
    open()
    await until(() => expect(late).toBeTruthy())
    choose('全部')
    await until(() => expect(text()).toContain('新结果'))
    late(makeList({ lines: [makeLine({ materialName: '旧结果' })] }))
    await new Promise((resolve) => setTimeout(resolve, 50))
    expect(text()).toContain('新结果')
    expect(text()).not.toContain('旧结果')
  })

  it('reads the data again', async () => {
    replies['post /shortage/refresh'] = () => ({})
    open()
    await until(() => expect(text()).toContain('风扇电机'))
    button('刷新数据')!.click()
    await until(() => expect(called('get /shortage/list')).toHaveLength(2))
    expect(called('post /shortage/refresh')).toHaveLength(1)
  })
})

describe('shortage detail', () => {
  it('shows allocations, reasons, documents and advice', async () => {
    open()
    await until(() => expect(button('MO-1')).toBeDefined())
    button('MO-1')!.click()
    await until(() => expect(text()).toContain('PO-9'))
    expect(called('get /shortage/detail')[0]!.data).toEqual({
      order: 'MO-1',
      list: 'PB-1',
      line: 3
    })
    for (const words of [
      '主要原因',
      '次要原因',
      'PO-1',
      '比需求晚 6 天',
      '催采购订单 PO-1。',
      '无单据号',
      '主仓'
    ])
      expect(text()).toContain(words)
  })

  it('opens from anywhere in the row', async () => {
    open()
    await until(() => expect(text()).toContain('风扇电机'))
    const cell = [
      ...document.querySelectorAll<HTMLElement>('.shortage-main td')
    ].find((one) => one.textContent?.includes('采购到货晚'))!
    cell.click()
    await until(() => expect(text()).toContain('PO-9'))
    expect(called('get /shortage/detail')).toHaveLength(1)
  })

  it('says so when there is no evidence', async () => {
    replies['get /shortage/detail'] = () =>
      makeLine({
        reasons: [
          {
            code: 'unknown',
            name: '无法判断',
            primary: true,
            covers: 90,
            evidence: null,
            advice: '需要人工核对。'
          }
        ]
      })
    open()
    await until(() => expect(button('MO-1')).toBeDefined())
    button('MO-1')!.click()
    await until(() => expect(text()).toContain('没有查到单据依据'))
    expect(text()).toContain('没有分配到供应')
  })

  it('words every kind of evidence', () => {
    const words = (change: object) =>
      describeEvidence(
        {
          kind: 'purchase',
          number: 'N',
          qty: 5,
          date: '2027-01-08',
          days: 2,
          ...change
        },
        '个',
        '2027-01-04'
      )
    expect(words({})).toBe('预计 2027-01-08 到货，比需求晚 2 天')
    expect(words({ date: '2027-01-02' })).toBe(
      '预计 2027-01-02 到货，已过 2 天还没有到'
    )
    expect(words({ kind: 'change' })).toBe('2027-01-08 生效')
    expect(words({ kind: 'inspection', warehouse: 'W' })).toBe(
      '仓库 W，待检 5 个'
    )
    expect(words({ kind: 'freeze', warehouse: 'W', lot: 'L' })).toBe(
      '仓库 W，批号 L，冻结 5 个'
    )
    expect(words({ kind: 'plan' })).toBe('没有转成采购订单的数量：5 个')
    expect(words({ kind: 'order' })).toBe('占用 5 个')
    expect(words({ kind: 'receipt', days: 20, leadDays: 15 })).toBe(
      '实际 20 天到货，设定 15 天'
    )
  })
})

describe('shortage questions', () => {
  it('shows the calls as they come, then the answer with its evidence', async () => {
    const server = fakeAsk()
    open()
    await until(() =>
      expect(button('未来两周哪些生产订单会缺料？为什么？')).toBeDefined()
    )
    button('未来两周哪些生产订单会缺料？为什么？')!.click()
    await until(() => expect(server.fetched).toHaveBeenCalled())
    expect(server.sent()).toEqual({
      question: '未来两周哪些生产订单会缺料？为什么？',
      conversation: ''
    })
    server.send('call', makeCall())
    await until(() => expect(text()).toContain('查询缺料清单'))
    expect(button('停止')).toBeDefined()
    server.send('answer', makeReply())
    server.end()
    await until(() => expect(button('发送')).toBeDefined())
    expect(document.querySelector('.shortage-answer strong')?.textContent).toBe(
      '21'
    )
    expect(text()).toContain('21 条')
    expect(document.querySelector('.shortage-evidence')?.textContent).toContain(
      'MO-1'
    )
  })

  it('goes on with the same conversation until a new one', async () => {
    let server = fakeAsk()
    open()
    await ask('第一问')
    await until(() => expect(server.fetched).toHaveBeenCalled())
    server.send('answer', makeReply())
    server.end()
    await until(() => expect(button('发送')).toBeDefined())
    server = fakeAsk()
    await ask('第二问')
    await until(() => expect(server.fetched).toHaveBeenCalled())
    expect(server.sent()).toEqual({ question: '第二问', conversation: 'c-1' })
    server.send('answer', makeReply())
    server.end()
    await until(() => expect(button('新对话')!.disabled).toBe(false))
    button('新对话')!.click()
    await until(() => expect(text()).not.toContain('第二问'))
    server = fakeAsk()
    await ask('第三问')
    await until(() => expect(server.fetched).toHaveBeenCalled())
    expect(server.sent()).toEqual({ question: '第三问', conversation: '' })
  })

  it('tells when code wrote the answer', async () => {
    replies['get /shortage/list'] = () =>
      makeList({
        model: { available: false, name: '', problem: '没有配置大模型' }
      })
    const server = fakeAsk()
    open()
    await until(() => expect(text()).toContain('没有配置大模型'))
    await ask('缺什么')
    await until(() => expect(server.fetched).toHaveBeenCalled())
    server.send(
      'answer',
      makeReply({
        status: 'fallback',
        note: '没有配置大模型。以下内容由系统生成。'
      })
    )
    server.end()
    await until(() => expect(text()).toContain('以下内容由系统生成。'))
  })

  it('stops', async () => {
    const server = fakeAsk()
    open()
    await ask('缺什么')
    await until(() => expect(server.fetched).toHaveBeenCalled())
    button('停止')!.click()
    await until(() => expect(text()).toContain('已停止'))
    expect(button('发送')).toBeDefined()
  })

  it('shows an ordinary refusal', async () => {
    vi.stubGlobal('fetch', () =>
      Promise.resolve(
        Response.json({ code: 7, msg: '上一个问题还没有回答完，请稍候' })
      )
    )
    open()
    await ask('缺什么')
    await until(() =>
      expect(text()).toContain('上一个问题还没有回答完，请稍候')
    )
    expect(text()).toContain('风扇电机')
  })

  it('tells when the connection breaks off', async () => {
    const server = fakeAsk()
    open()
    await ask('缺什么')
    await until(() => expect(server.fetched).toHaveBeenCalled())
    server.send('call', makeCall())
    server.end()
    await until(() => expect(text()).toContain('连接中断'))
    expect(button('发送')).toBeDefined()
  })

  it('does not send while an input method is choosing words', async () => {
    const server = fakeAsk()
    open()
    await until(() => expect(document.querySelector('textarea')).toBeTruthy())
    const area = document.querySelector('textarea')!
    area.value = '缺什么'
    area.dispatchEvent(new Event('input'))
    await until(() => expect(button('发送')!.disabled).toBe(false))
    const enter = (init: KeyboardEventInit) =>
      area.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Enter', ...init })
      )
    enter({ isComposing: true })
    enter({ shiftKey: true })
    expect(server.fetched).not.toHaveBeenCalled()
    enter({})
    await until(() => expect(server.fetched).toHaveBeenCalledTimes(1))
  })

  it('keeps a new question when the earlier ones come late', async () => {
    let late!: (page: unknown) => void
    replies['get /shortage/asks'] = () =>
      new Promise((resolve) => (late = resolve))
    const server = fakeAsk()
    open()
    await ask('新问题')
    await until(() => expect(server.fetched).toHaveBeenCalled())
    late({
      list: [{ conversation: 'c-9', question: '旧问题', status: 'answered' }],
      total: 1
    })
    await new Promise((resolve) => setTimeout(resolve, 50))
    expect(text()).toContain('新问题')
    expect(text()).not.toContain('旧问题')
  })

  it('brings back the last conversation', async () => {
    const record = (id: number, conversation: string): ShortageAsk => ({
      id,
      conversation,
      source: 'mock',
      question: `问题${id}`,
      answer: `回答${id}`,
      status: 'answered',
      note: '',
      model: 'demo',
      calls: [makeCall()],
      millis: 5,
      createdAt: '2027-01-04T01:00:00Z'
    })
    replies['get /shortage/asks'] = () => ({
      list: [record(3, 'c-2'), record(2, 'c-2'), record(1, 'c-1')],
      total: 3
    })
    const server = fakeAsk()
    open()
    await until(() => expect(text()).toContain('回答3'))
    expect(text().indexOf('问题2')).toBeLessThan(text().indexOf('问题3'))
    expect(text()).not.toContain('问题1')
    await ask('再问')
    await until(() => expect(server.fetched).toHaveBeenCalled())
    expect(server.sent()).toEqual({ question: '再问', conversation: 'c-2' })
  })
})
