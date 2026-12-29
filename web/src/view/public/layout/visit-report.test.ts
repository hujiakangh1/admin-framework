import { createApp, defineComponent, h, nextTick, ref, type App } from 'vue'
import { createMemoryHistory, createRouter, RouterView } from 'vue-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const report = vi.fn()
vi.mock('@/utils/visitReport', () => ({
  reportVisit: (...args: unknown[]) => report(...args)
}))
vi.mock('@/composables/usePublicProfile', () => ({
  usePublicProfile: () => ({ profile: ref(null), load: vi.fn() })
}))

import PublicLayout from './index.vue'

const Page = defineComponent({ render: () => h('p') })
let app: App

async function open(path: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      {
        path: '/',
        component: PublicLayout,
        meta: { public: true },
        children: ['', 'cases/:slug', ':page'].map((child) => ({
          path: child,
          meta: { public: true },
          component: Page
        }))
      },
      { path: '/login', component: Page }
    ]
  })
  await router.push(path)
  app = createApp({ render: () => h(RouterView) })
  app.use(router)
  const root = document.createElement('div')
  app.mount(root)
  await nextTick()
  return { router, root }
}

describe('Public layout visit reports', () => {
  beforeEach(() => report.mockReset())
  afterEach(() => app.unmount())

  it('reports each opened page, with the link code only on arrival', async () => {
    const { router } = await open('/?ref=abcd2345')
    await router.push('/cases/warehouse')
    await router.push('/cases/warehouse#solution')
    await router.push('/about')
    expect(report.mock.calls).toEqual([
      ['/', 'abcd2345'],
      ['/cases/warehouse', undefined],
      ['/about', undefined]
    ])
  })

  it('does not report leaving for the login page', async () => {
    const { router } = await open('/')
    await router.push('/login')
    expect(report).toHaveBeenCalledTimes(1)
  })

  it('tells visitors that visits are recorded', async () => {
    const { root } = await open('/')
    expect(root.querySelector('.public-footer')?.textContent).toContain(
      '本站会记录访问情况'
    )
  })
})
