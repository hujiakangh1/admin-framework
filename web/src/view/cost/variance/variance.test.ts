import type { InternalAxiosRequestConfig } from 'axios'
import ElementPlus from 'element-plus'
import { createPinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, type App } from 'vue'
import service from '@/utils/request'
import type { CostMonth, CostProduct } from '@/types/cost'
import Page from './index.vue'
import { filterProducts, formatDiff, itemKeys } from './variance'

const makeProduct = (id: number, pending: string): CostProduct => ({
  id,
  code: `P${id}`,
  name: `产品${id}`,
  output: 1000,
  standard: 50000,
  actual: 57250,
  amount: 7250,
  items: itemKeys.map((item) => ({
    item,
    amount: item === pending ? 2500 : 10,
    percent: item === 'overhead' ? null : 12.5,
    needsReason: item === pending,
    pending: item === pending,
    reason: '',
    author: '',
    updatedAt: null
  }))
})
const makeMonth = (change: Partial<CostMonth> = {}): CostMonth => ({
  month: '2026-11',
  importedAt: '2026-12-29T01:00:00Z',
  fileName: '十一月.xlsx',
  closedAt: null,
  percent: 5,
  minAmount: 1000,
  pending: 1,
  standard: 50000,
  actual: 57250,
  amount: 7250,
  items: makeProduct(0, '').items,
  products: [makeProduct(1, 'material_usage'), makeProduct(2, '')],
  others: [],
  ...change
})

const originalAdapter = service.defaults.adapter
let replies: Record<string, () => unknown>
let calls: { name: string; data: unknown }[]
let app: App | undefined

const text = () => document.body.textContent ?? ''
const button = (name: string) =>
  [...document.querySelectorAll('button')]
    .filter((one) => one.textContent?.trim() === name)
    .pop()
const until = (ready: () => void) => vi.waitFor(ready, { timeout: 8000 })
const called = (name: string) => calls.filter((call) => call.name === name)

function open() {
  const root = document.createElement('div')
  document.body.append(root)
  app = createApp(Page).use(createPinia()).use(ElementPlus)
  app.mount(root)
}

function chooseFile() {
  const input = document.querySelector<HTMLInputElement>('input[type=file]')!
  Object.defineProperty(input, 'files', {
    configurable: true,
    value: [new File(['x'], 'a.xlsx')]
  })
  input.dispatchEvent(new Event('change'))
}

// Only the network is faked.
beforeEach(() => {
  calls = []
  replies = {
    'get /cost/month': () => makeMonth(),
    'get /cost/product': () => ({
      stdHours: 500,
      actualHours: 520,
      laborRate: 40,
      overheadRate: 20,
      actualLabor: 22000,
      actualOverhead: 10500,
      materials: []
    })
  }
  service.defaults.adapter = async (config: InternalAxiosRequestConfig) => {
    const name = `${config.method} ${config.url}`
    calls.push({
      name,
      data:
        typeof config.data === 'string'
          ? JSON.parse(config.data)
          : (config.data ?? config.params)
    })
    const result = replies[name]?.()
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
})

describe('cost variance', () => {
  it('filters by state, item and keyword', () => {
    const { products } = makeMonth()
    const codes = (
      ...args: [Parameters<typeof filterProducts>[1], string, string]
    ) => filterProducts(products, ...args).map((one) => one.code)
    expect(codes('all', '', '')).toEqual(['P1', 'P2'])
    expect(codes('pending', '', '')).toEqual(['P1'])
    expect(codes('pending', 'overhead', '')).toEqual([])
    expect(codes('all', '', ' p2 ')).toEqual(['P2'])
    expect([formatDiff(2500), formatDiff(-1.5), formatDiff(0)]).toEqual([
      '+2,500.00',
      '-1.50',
      '0.00'
    ])
  })

  it('shows every problem of a refused file and keeps the data', async () => {
    replies['post /cost/import'] = () => new Error('第 2 行：甲\n第 3 行：乙')
    open()
    await until(() => expect(text()).toContain('还有 1 条差异要写原因'))
    chooseFile()
    await until(() => expect(text()).toContain('第 2 行：甲\n第 3 行：乙'))
    const data = called('post /cost/import')[0]!.data as FormData
    expect(data.get('month')).toMatch(/^\d{4}-\d{2}$/)
    expect((data.get('file') as File).name).toBe('a.xlsx')
    expect(called('get /cost/month')).toHaveLength(1)
  })

  it('offers the template first and reloads after an upload', async () => {
    replies['get /cost/month'] = () =>
      makeMonth({ importedAt: null, products: [] })
    open()
    await until(() => expect(text()).toContain('先下载模板'))
    expect(button('完成本月')).toBeUndefined()
    replies['get /cost/month'] = () => makeMonth()
    chooseFile()
    await until(() => expect(text()).toContain('产品1'))
    expect(text()).not.toContain('产品2') // only what waits for a reason
  })

  it('saves a reason for the amount that is shown', async () => {
    open()
    await until(() => expect(button('产品1')).toBeDefined())
    expect(button('完成本月')!.disabled).toBe(true)
    button('产品1')!.click()
    await until(() => expect(button('写原因')).toBeDefined())
    button('写原因')!.click()
    await until(() => expect(document.querySelector('textarea')).toBeTruthy())
    const area = document.querySelector('textarea')!
    area.value = '试产损耗'
    area.dispatchEvent(new Event('input'))
    replies['get /cost/month'] = () => makeMonth({ pending: 0 })
    button('保存')!.click()
    await until(() => expect(text()).toContain('可以完成本月'))
    expect(called('post /cost/note')[0]!.data).toMatchObject({
      productCode: 'P1',
      item: 'material_usage',
      amount: 2500,
      reason: '试产损耗'
    })
    expect(button('完成本月')!.disabled).toBe(false)
  })

  it('cannot be changed once closed', async () => {
    replies['get /cost/month'] = () =>
      makeMonth({ closedAt: '2026-12-29T02:00:00Z', pending: 0 })
    open()
    await until(() => expect(button('重新打开')).toBeDefined())
    expect(button('重新上传')).toBeUndefined()
    button('产品1')!.click()
    await until(() => expect(text()).toContain('标准工时 500 小时'))
    expect(button('写原因')).toBeUndefined()
  })
})
