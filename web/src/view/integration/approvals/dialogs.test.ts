import { AxiosError, type InternalAxiosRequestConfig } from 'axios'
import ElementPlus from 'element-plus'
import { createPinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, type App, type Component } from 'vue'
import service from '@/utils/request'
import FormDialog from './FormDialog.vue'
import TrialPanel from './TrialPanel.vue'

type Reply = { code: number; msg?: string; data?: unknown } | 'offline'

const originalAdapter = service.defaults.adapter
const replies: Record<string, () => Reply | Promise<Reply>> = {}
const requests: string[] = []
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
