import { AxiosError, type InternalAxiosRequestConfig } from 'axios'
import ElementPlus from 'element-plus'
import { createPinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, type App, type Component } from 'vue'
import service from '@/utils/request'
import EnableDialog from './EnableDialog.vue'
import FormDialog from './FormDialog.vue'
import ApprovalsPage from './index.vue'
import TrialPanel from './TrialPanel.vue'

type Reply = { code: number; msg?: string; data?: unknown } | 'offline'

const originalAdapter = service.defaults.adapter
const replies: Record<string, () => Reply | Promise<Reply>> = {}
const requests: string[] = []
const sent: Record<string, any> = {}
let app: App

const trial = (serialNumber: string): Reply => ({
  code: 0,
  data: { serialNumber, lines: [], problems: [] }
})
const recent = (...codes: string[]): Reply => ({
  code: 0,
  data: codes.map((instanceCode) => ({
    instanceCode,
    serialNumber: `编号${instanceCode}`,
    endedAt: null
  }))
})
const later = () => {
  let answer: (_reply: Reply) => void = () => {}
  const reply = new Promise<Reply>((resolve) => (answer = resolve))
  return { reply, answer }
}

const page = () => document.body.textContent ?? ''
const button = (name: string) =>
  [...document.querySelectorAll('button')].filter(
    (item) => item.textContent?.trim() === name
  )[0]
const click = async (name: string) => {
  button(name).click()
  await nextTick()
}
const shows = (text: string) =>
  vi.waitFor(() => expect(page()).toContain(text), { timeout: 3000 })
const settle = () => new Promise((resolve) => setTimeout(resolve, 60))

function mount(component: Component, props: () => Record<string, unknown>) {
  const root = document.body.appendChild(document.createElement('div'))
  app = createApp({ render: () => h(component, props()) })
  app.use(createPinia()).use(ElementPlus).mount(root)
}

const config = () => ({
  entryKey: 'FEntity',
  detailWidget: '',
  totalWidget: '',
  detailAmount: '',
  widgetNames: {},
  fields: []
})

// Only the network is faked.
beforeEach(() => {
  vi.spyOn(console, 'error').mockImplementation(() => {})
  requests.length = 0
  service.defaults.adapter = async (options: InternalAxiosRequestConfig) => {
    const name = String(options.url).split('/').pop() ?? ''
    requests.push(name)
    if (options.data) sent[name] = JSON.parse(String(options.data))
    const data = await replies[name]()
    if (data === 'offline') throw new AxiosError('offline', undefined, options)
    return { data, status: 200, statusText: '', headers: {}, config: options }
  }
})
afterEach(() => {
  app.unmount()
  document.body.innerHTML = ''
  service.defaults.adapter = originalAdapter
  vi.restoreAllMocks()
})

describe('Trial', () => {
  const open = async () => {
    replies.recent = () => recent('I1', 'I2')
    replies.trial = () => trial('编号I1')
    mount(TrialPanel, () => ({ approvalCode: 'A-1', config: config() }))
    await click('选择审批')
    await shows('刷新列表')
    await click('试算')
    await shows('可以生成')
  }

  it.each<[string, Reply]>([
    ['refused', { code: 7, msg: '读取飞书失败' }],
    ['offline', 'offline']
  ])('shows no earlier result after a %s trial', async (_, reply) => {
    await open()
    replies.trial = () => reply
    await click('试算')
    await shows('试算没有完成')
    expect(page()).not.toContain('可以生成')
    replies.trial = () => trial('编号I1')
    await click('试算')
    await shows('可以生成')
    expect(page()).not.toContain('试算没有完成')
  })

  it('names the approval and keeps the list while it runs', async () => {
    await open()
    expect(page()).toContain('审批 编号I1 的试算结果')
    const pending = later()
    replies.trial = () => pending.reply
    await click('试算')
    expect(page()).not.toContain('可以生成')
    expect(button('刷新列表').disabled).toBe(true)
    pending.answer(trial('编号I1'))
    await shows('可以生成')

    const list = later()
    replies.recent = () => list.reply
    await click('刷新列表')
    expect(button('试算').disabled).toBe(true)
    list.answer(recent('I2'))
    await vi.waitFor(() => expect(page()).not.toContain('可以生成'))
  })
})

describe('Form dialog', () => {
  it('stays open and locked until the save is answered', async () => {
    const pending = later()
    replies.form = () => pending.reply
    const state = reactive({ open: false })
    const purpose = { purpose: 'expense', title: '报销 → 费用报销单' }
    const row = { ID: 1, name: '', approvalCode: 'A-1', ...purpose }
    mount(FormDialog, () => ({
      documents: [{ ...purpose, form: 'F', entryKey: 'FEntity', fields: [] }],
      widgetTypes: {},
      row: { ...row, config: config() },
      modelValue: state.open,
      'onUpdate:modelValue': (value: boolean) => (state.open = value)
    }))
    state.open = true
    await shows('编辑审批表单')
    await click('保存')
    await vi.waitFor(() => expect(requests).toContain('form'))
    expect(button('取消').disabled).toBe(true)
    document
      .querySelector<HTMLElement>('.el-dialog__headerbtn')!
      .dispatchEvent(new MouseEvent('click'))
    await settle()
    expect(state.open).toBe(true)
    expect(
      document.querySelector('.approval-body .el-loading-mask')
    ).not.toBeNull()
    pending.answer({ code: 0, data: {} })
    await vi.waitFor(() => expect(state.open).toBe(false))
  })
})

const saved = (change: Record<string, unknown> = {}) => ({
  ID: 1,
  purpose: 'expense',
  approvalCode: 'A-1',
  name: '日常报销',
  enabled: false,
  startAt: null,
  updatedAt: '2026-12-26T01:00:00Z',
  config: config(),
  ...change
})

const documents = [
  {
    purpose: 'expense',
    title: '报销 → 费用报销单',
    form: 'F',
    entryKey: 'FEntity',
    fields: []
  }
]

const pickerValue = () =>
  document.querySelector<HTMLInputElement>('.el-date-editor input')!.value

describe('Enable dialog', () => {
  const open = async (row: Record<string, unknown>) => {
    const state = reactive({ open: false, saved: 0 })
    mount(EnableDialog, () => ({
      row,
      modelValue: state.open,
      'onUpdate:modelValue': (value: boolean) => (state.open = value),
      onSaved: () => (state.saved += 1)
    }))
    state.open = true
    await shows('启用审批表单')
    return state
  }

  it('starts from now the first time', async () => {
    replies.enabled = () => ({ code: 0, data: {} })
    const before = Date.now()
    const state = await open(saved())
    expect(page()).toContain('财务已经手工录过的')
    await click('启用')
    await vi.waitFor(() => expect(state.saved).toBe(1))
    expect(state.open).toBe(false)
    expect(sent.enabled).toMatchObject({ id: 1, enabled: true })
    const startAt = new Date(sent.enabled.startAt).getTime()
    expect(startAt).toBeGreaterThanOrEqual(before)
    expect(startAt).toBeLessThanOrEqual(Date.now())
  })

  it('keeps the earlier start time', async () => {
    replies.enabled = () => ({ code: 0, data: {} })
    const startAt = '2026-12-01T02:03:04.000Z'
    const state = await open(saved({ startAt }))
    const local = new Date(startAt)
    expect(pickerValue()).toContain(
      `:${String(local.getMinutes()).padStart(2, '0')}:04`
    )
    await click('启用')
    await vi.waitFor(() => expect(state.saved).toBe(1))
    expect(sent.enabled.startAt).toBe(startAt)
  })

  it.each<[string, Reply]>([
    ['refused', { code: 7, msg: '必填字段还没有配置：事由' }],
    ['offline', 'offline']
  ])('stays open when it is %s', async (_, reply) => {
    replies.enabled = () => reply
    const state = await open(saved())
    await click('启用')
    await vi.waitFor(() => expect(requests).toContain('enabled'))
    await settle()
    expect([state.open, state.saved]).toEqual([true, 0])
    replies.enabled = () => ({ code: 0, data: {} })
    await click('启用')
    await vi.waitFor(() => expect(state.saved).toBe(1))
  })

  it('is locked until the answer comes', async () => {
    const pending = later()
    replies.enabled = () => pending.reply
    const state = await open(saved())
    const confirm = button('启用')
    confirm.click()
    confirm.click()
    await vi.waitFor(() => expect(requests).toEqual(['enabled']))
    expect(button('取消').disabled).toBe(true)
    document
      .querySelector<HTMLElement>('.el-dialog__headerbtn')!
      .dispatchEvent(new MouseEvent('click'))
    await settle()
    expect(state.open).toBe(true)
    pending.answer({ code: 0, data: {} })
    await vi.waitFor(() => expect(state.open).toBe(false))
    expect(requests).toEqual(['enabled'])
  })
})

describe('Approval forms page', () => {
  const open = async (...list: Record<string, unknown>[]) => {
    replies.formList = () => ({
      code: 0,
      data: { list, documents, widgetTypes: {} }
    })
    mount(ApprovalsPage, () => ({}))
    await shows('日常报销')
  }

  it('shows whether a form is on, and since when', async () => {
    await open(
      saved(),
      saved({ ID: 2, enabled: true, startAt: '2026-12-01T00:00:00Z' }),
      saved({ ID: 3, startAt: '2026-12-02T00:00:00Z' })
    )
    const rows = [...document.querySelectorAll('.el-table__body tr')].map(
      (row) => row.textContent ?? ''
    )
    expect(rows[0]).toContain('未启用过')
    expect(rows[1]).toContain('已启用')
    expect(rows[1]).toContain('2026-12-01')
    expect(rows[1]).toContain('停用')
    expect(rows[2]).toContain('已停用')
  })

  it('asks before it switches a form off', async () => {
    replies.enabled = () => ({ code: 0, data: {} })
    await open(saved({ enabled: true, startAt: '2026-12-01T00:00:00Z' }))
    await click('停用')
    await shows('停用后不再处理新通过的审批，已经拉取的会继续做完。')
    await click('取消')
    await settle()
    expect(requests).toEqual(['formList'])

    await click('停用')
    await vi.waitFor(() => expect(button('确定')).toBeTruthy())
    await click('确定')
    await vi.waitFor(() =>
      expect(requests).toEqual(['formList', 'enabled', 'formList'])
    )
    expect(sent.enabled).toEqual({ id: 1, enabled: false })
  })

  it('locks the approval code of a form that was on', async () => {
    const code = () =>
      document.querySelector<HTMLInputElement>('.approval-code input')!
    await open(saved(), saved({ ID: 2, startAt: '2026-12-01T00:00:00Z' }))
    const edit = [...document.querySelectorAll('button')].filter(
      (item) => item.textContent?.trim() === '编辑'
    )
    edit[1].click()
    await shows('编辑审批表单')
    expect(code().disabled).toBe(true)
    await click('取消')
    await vi.waitFor(() => expect(page()).not.toContain('编辑审批表单'))
    edit[0].click()
    await shows('编辑审批表单')
    expect(code().disabled).toBe(false)
  })
})
