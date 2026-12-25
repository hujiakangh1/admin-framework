import { ElMenu, ElMenuItem } from 'element-plus'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, ref, watchEffect, type App } from 'vue'
import { createMemoryHistory, createRouter, useRoute, useRouter } from 'vue-router'
import { navigateOrRestore, reapplyHighlight } from './menuHighlight'

const page = { render: () => null }
let app: App | undefined
const finish: Record<string, () => void> = {}
const slowPage = (name: string) => () =>
  new Promise<never>((resolve) => (finish[name] = () => resolve(page as never)))

// 用真实的 el-menu 和 vue-router：点击时 el-menu 会先切换高亮
const mountMenu = async (start: string) => {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/home', name: 'home', component: page },
      { path: '/person', name: 'person', component: page },
      { path: '/ok', name: 'ok', component: page },
      { path: '/broken', name: 'broken', component: () => Promise.reject(new Error('chunk')) },
      { path: '/slow-a', name: 'slow-a', component: slowPage('slow-a') },
      { path: '/slow-b', name: 'slow-b', component: slowPage('slow-b') }
    ]
  })
  router.onError(() => {})
  await router.push({ name: start })
  const Menu = defineComponent(() => {
    const route = useRoute()
    const r = useRouter()
    const active = ref('')
    watchEffect(() => (active.value = String(route.name)))
    const select = (index: string) => {
      const restore = () => reapplyHighlight(active)
      if (index.startsWith('https://')) return restore()
      return navigateOrRestore(() => r.push({ name: index }), restore).catch(() => {})
    }
    return () =>
      h(ElMenu, { defaultActive: active.value, onSelect: select }, () =>
        ['home', 'ok', 'broken', 'slow-a', 'slow-b', 'https://example.com'].map((name) => h(ElMenuItem, { index: name, key: name }, () => name))
      )
  })
  const root = document.body.appendChild(document.createElement('div'))
  app = createApp(Menu).use(router)
  app.mount(root)
  await nextTick()
  const highlighted = () => [...root.querySelectorAll('.is-active')].map((item) => item.textContent)
  const click = async (name: string) => {
    const items = [...root.querySelectorAll<HTMLElement>('.el-menu-item')]
    items.find((item) => item.textContent === name)!.click()
    await nextTick()
  }
  return { router, highlighted, click }
}

describe('sidebar highlight', () => {
  afterEach(() => {
    app?.unmount()
    document.body.innerHTML = ''
  })

  it('follows a successful navigation', async () => {
    const { highlighted, click } = await mountMenu('home')
    await click('ok')
    await vi.waitFor(() => expect(highlighted()).toEqual(['ok']))
  })

  it('returns to the current page when the target fails to load', async () => {
    const { highlighted, click, router } = await mountMenu('home')
    await click('broken')
    await vi.waitFor(() => expect(highlighted()).toEqual(['home']))
    expect(router.currentRoute.value.name).toBe('home')
  })

  it('clears when the current page has no menu entry', async () => {
    const { highlighted, click } = await mountMenu('person')
    await click('broken')
    await vi.waitFor(() => expect(highlighted()).toEqual([]))
  })

  it('stays on the current page after opening an external link', async () => {
    const { highlighted, click } = await mountMenu('home')
    await click('https://example.com')
    await vi.waitFor(() => expect(highlighted()).toEqual(['home']))
  })

  it('keeps the newer choice when it replaces a slow navigation', async () => {
    const { highlighted, click, router } = await mountMenu('home')
    await click('slow-a')
    await vi.waitFor(() => expect(finish['slow-a']).toBeDefined())
    await click('slow-b')
    await vi.waitFor(() => expect(finish['slow-b']).toBeDefined())
    finish['slow-a']()
    await new Promise((resolve) => setTimeout(resolve, 20))
    expect(highlighted()).toEqual(['slow-b'])
    finish['slow-b']()
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('slow-b'))
    expect(highlighted()).toEqual(['slow-b'])
  })
})
