import { AxiosError, type InternalAxiosRequestConfig } from 'axios'
import ElementPlus from 'element-plus'
import { createPinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick, type App } from 'vue'
import i18n from '@/i18n'
import router from '@/router/index'
import service from '@/utils/request'
import LoginView from './index.vue'

// Development builds prefill the username; test what users get.
vi.mock('@/utils/env', () => ({ isDev: false, isProd: true }))

type Reply = { code: number; msg: string; data: unknown } | 'offline'

const originalAdapter = service.defaults.adapter
const captchaReply: Reply = {
  code: 0,
  msg: '',
  data: { captchaId: 'c1', picPath: 'data:,', captchaLength: 6, openCaptcha: true }
}
const refused = (reason: string, msg: string): Reply => ({
  code: 7,
  msg,
  data: { reason }
})

let app: App
let root: HTMLElement
let captcha: () => Reply | Promise<Reply>
let loginReply: Reply
const requests: string[] = []

// Long enough for a field error, which Element Plus shows after about 100ms.
// Only proves that something did not happen; wait for results with `shows`.
const settle = () => new Promise((resolve) => setTimeout(resolve, 150))
const input = (name: string) =>
  root.querySelector<HTMLInputElement>(`[name=${name}]`)
const text = (selector: string) =>
  [...root.querySelectorAll(selector)].map((el) => el.textContent?.trim())
const shows = (selector: string, expected: string[]) =>
  vi.waitFor(() => expect(text(selector)).toEqual(expected), { timeout: 3000 })
const sent = (url: string) => requests.filter((item) => item === url).length

async function type(name: string, value: string) {
  const el = input(name)!
  el.focus()
  el.value = value
  el.dispatchEvent(new Event('input'))
  await nextTick()
}
async function fill() {
  await type('username', 'admin')
  await type('password', 'secret1')
  if (input('captcha')) await type('captcha', '123456')
}
async function submit() {
  root
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { cancelable: true }))
  await settle()
}
async function open() {
  root = document.body.appendChild(document.createElement('div'))
  app = createApp(LoginView)
  app.use(createPinia()).use(router).use(ElementPlus).use(i18n)
  app.mount(root)
  await settle()
}

// Only the network is faked; form, store and wording are the real ones.
describe('Login page', () => {
  beforeEach(async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    requests.length = 0
    captcha = () => captchaReply
    loginReply = refused('invalid_credentials', '用户名不存在或者密码错误')
    service.defaults.adapter = async (config: InternalAxiosRequestConfig) => {
      requests.push(String(config.url))
      const data = config.url === '/base/captcha' ? await captcha() : loginReply
      if (data === 'offline') throw new AxiosError('offline', undefined, config)
      return { data, status: 200, statusText: '', headers: {}, config }
    }
    await router.replace('/login')
  })
  afterEach(() => {
    app.unmount()
    root.remove()
    i18n.global.locale.value = 'zh-CN'
    service.defaults.adapter = originalAdapter
    vi.restoreAllMocks()
  })

  it('offers a retry when the first captcha does not load', async () => {
    captcha = () => 'offline'
    await open()
    await shows('.captcha-image', ['加载失败，点击重试'])

    captcha = () => captchaReply
    root.querySelector<HTMLElement>('.captcha-image')!.click()
    await vi.waitFor(() =>
      expect(root.querySelector('.captcha-image img')).not.toBeNull()
    )
  })

  it('does not send the login while the captcha cannot load', async () => {
    captcha = () => 'offline'
    await open()
    await fill()
    await submit()
    await shows('.notice-title', ['验证码加载失败，请检查网络后重试'])
    expect(sent('/base/login')).toBe(0)
  })

  it('waits for a slow captcha instead of logging in without it', async () => {
    let arrive = (_reply: Reply) => {}
    captcha = () => new Promise<Reply>((resolve) => (arrive = resolve))
    await open()
    await fill()
    await submit()
    arrive(captchaReply)
    await shows('.el-form-item__error', ['请输入验证码'])
    expect(sent('/base/captcha')).toBe(1)
    expect(sent('/base/login')).toBe(0)
  })

  it('logs in without a captcha when the server does not ask for one', async () => {
    captcha = () => ({
      code: 0,
      msg: '',
      data: { captchaId: '', picPath: '', captchaLength: 6, openCaptcha: false }
    })
    await open()
    expect(input('captcha')).toBeNull()
    await fill()
    await submit()
    await vi.waitFor(() => expect(sent('/base/login')).toBe(1))
  })

  it('checks the fields on submit, not when the focus leaves them', async () => {
    await open()
    input('username')!.focus()
    input('password')!.focus()
    input('captcha')!.focus()
    await settle()
    expect(text('.el-form-item__error')).toEqual([])

    await submit()
    await shows('.el-form-item__error', [
      '请输入用户名',
      '请输入密码',
      '请输入验证码'
    ])
  })

  it('clears a field error once that field is edited', async () => {
    await open()
    await submit()
    await type('username', 'admin')
    await settle()
    await shows('.el-form-item.is-error label', ['密码', '验证码'])
  })

  it('keeps the Caps Lock hint when the focus moves on', async () => {
    await open()
    const password = input('password')!
    const press = (el: HTMLElement, capsLock: boolean) =>
      el.dispatchEvent(
        new KeyboardEvent('keyup', { bubbles: true, modifierCapsLock: capsLock })
      )
    password.focus()
    press(password, true)
    input('captcha')!.focus()
    await settle()
    await shows('.field-hint.is-warning', ['大写锁定已开启'])

    press(input('captcha')!, false)
    await shows('.field-hint.is-warning', [])
  })

  it('shows which field has the focus when the page opens', async () => {
    await open()
    expect(document.activeElement).toBe(input('username'))
    expect(input('username')!.closest('.el-input__wrapper')!.className).toContain(
      'is-focus'
    )
  })

  it.each([
    ['captcha_invalid', '验证码错误', 'Invalid captcha', 'captcha'],
    [
      'invalid_credentials',
      '用户名不存在或者密码错误',
      'Invalid username or password',
      'password'
    ]
  ])('explains %s in the chosen language', async (reason, msg, en, focused) => {
    i18n.global.locale.value = 'en'
    loginReply = refused(reason, msg)
    await open()
    await fill()
    await submit()
    await shows('.notice-title', [en])
    expect(document.activeElement).toBe(input(focused))
  })

  it('marks a disabled account as a warning', async () => {
    loginReply = refused('user_disabled', '用户被禁止登录')
    await open()
    await fill()
    await submit()
    await shows('.form-notice.is-warning .notice-title', [
      '账号已被停用，请联系系统管理员'
    ])
  })

  it('shows the server wording for a failure it does not know', async () => {
    loginReply = { code: 7, msg: '设置登录状态失败', data: {} }
    await open()
    await fill()
    await submit()
    await shows('.notice-title', ['设置登录状态失败'])
  })

  it('translates a shown message when the language changes', async () => {
    await open()
    await fill()
    await submit()
    i18n.global.locale.value = 'en'
    await settle()
    await shows('.notice-title', ['Invalid username or password'])
    expect(input('username')!.value).toBe('admin')
  })
})
