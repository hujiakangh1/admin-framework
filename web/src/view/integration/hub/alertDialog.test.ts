import { AxiosError, type InternalAxiosRequestConfig } from 'axios'
import ElementPlus from 'element-plus'
import { createPinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref, type App } from 'vue'
import service from '@/utils/request'
import AlertDialog from './AlertDialog.vue'

const originalAdapter = service.defaults.adapter
const saved = {
  enabled: true,
  hasWebhook: true,
  hasSecret: true,
  pageUrl: 'https://admin.example.com/hub',
  lastSentAt: null,
  lastError: '发送失败：机器人地址无效',
  lastErrorAt: '2026-12-28T02:00:00Z'
}
let replies: Record<string, unknown>
let sent: { data: unknown }[]
let app: App
const open = ref(false)

const page = () => document.body.textContent ?? ''
const button = (name: string) =>
  [...document.querySelectorAll('button')].find(
    (item) => item.textContent?.trim() === name
  ) as HTMLButtonElement
const input = (label: string) =>
  document.querySelector(`input[aria-label="${label}"]`) as HTMLInputElement
const type = async (label: string, value: string) => {
  input(label).value = value
  input(label).dispatchEvent(new Event('input'))
  await nextTick()
}
const until = (check: () => void) => vi.waitFor(check, { timeout: 3000 })

// Only the network is faked.
beforeEach(async () => {
  vi.spyOn(console, 'error').mockImplementation(() => {})
  replies = { 'get setting': { code: 0, data: saved } }
  sent = []
  service.defaults.adapter = async (options: InternalAxiosRequestConfig) => {
    const name = `${options.method} ${String(options.url).split('/').pop()}`
    if (options.data) sent.push({ data: JSON.parse(String(options.data)) })
    const data = replies[name]
    if (!data) throw new AxiosError('offline', undefined, options)
    return { data, status: 200, statusText: '', headers: {}, config: options }
  }
  open.value = false
  app = createApp({
    render: () =>
      h(AlertDialog, {
        modelValue: open.value,
        'onUpdate:modelValue': (value: boolean) => (open.value = value)
      })
  })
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

const show = async () => {
  open.value = true
  await until(() => expect(input('后台链接')?.disabled).toBe(false))
}

describe('Alert dialog', () => {
  it('shows the last failure and saves without touching the secrets', async () => {
    replies['put setting'] = { code: 0, data: saved }
    await show()
    expect(page()).toContain('机器人地址无效')
    expect(input('机器人地址').value).toBe('')
    expect(input('机器人地址').placeholder).toContain('留空表示不修改')
    button('保存').click()
    await until(() => expect(open.value).toBe(false))
    expect(sent[0].data).toEqual({
      enabled: true,
      webhook: '',
      secret: '',
      pageUrl: saved.pageUrl
    })
  })

  it('asks for the secret again with a new address', async () => {
    await show()
    expect(input('签名密钥').placeholder).toContain('留空表示不修改')
    await type('机器人地址', 'https://open.feishu.cn/x')
    expect(input('签名密钥').placeholder).not.toContain('留空表示不修改')
  })

  it('tests what is typed and stays open', async () => {
    replies['post test'] = { code: 0 }
    await show()
    await type('机器人地址', 'https://open.feishu.cn/x')
    button('发送测试消息').click()
    await until(() => expect(page()).toContain('测试消息已发送'))
    expect(sent).toHaveLength(1)
    expect(sent[0].data).toMatchObject({ webhook: 'https://open.feishu.cn/x' })
    expect(open.value).toBe(true)
  })

  it('stays open when saving is refused, and forgets the typing later', async () => {
    replies['put setting'] = { code: 7, msg: '群提醒设置错误' }
    await show()
    await type('签名密钥', 'typed')
    button('保存').click()
    await until(() => expect(page()).toContain('群提醒设置错误'))
    await until(() => expect(button('取消').disabled).toBe(false))
    expect(open.value).toBe(true)
    button('取消').click()
    await nextTick()
    expect(open.value).toBe(false)
    await show()
    await until(() => expect(input('签名密钥').value).toBe(''))
  })

  it('cannot save settings that were not loaded', async () => {
    delete replies['get setting']
    open.value = true
    await until(() => expect(page()).toContain('设置加载失败'))
    expect(button('保存').disabled).toBe(true)
    replies['get setting'] = {
      code: 0,
      data: { ...saved, pageUrl: '', hasWebhook: false }
    }
    button('重试').click()
    await until(() =>
      expect(input('后台链接')?.value).toBe(window.location.href)
    )
  })
})
