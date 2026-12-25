import { createApp, defineComponent, h, nextTick, ref, type App } from 'vue'
import { createRouter, createWebHistory, type Router } from 'vue-router'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { usePublicVisits } from './usePublicVisits'

const page = defineComponent({ render: () => h('p') })
let app: App
let router: Router
let visitKey: Readonly<{ value: string }>
const portal = { scrollTop: 0 }

const settled = () =>
  new Promise<void>((resolve) => {
    const stop = router.afterEach(async () => {
      stop()
      await nextTick()
      await nextTick()
      resolve()
    })
  })
async function go(delta: number) {
  const done = settled()
  router.go(delta)
  await done
}
async function push(to: string) {
  await router.push(to)
  await nextTick()
}

describe('Public page visits', () => {
  beforeEach(async () => {
    window.history.replaceState(null, '', '/')
    router = createRouter({
      history: createWebHistory(),
      routes: [{ path: '/:any(.*)*', component: page }]
    })
    portal.scrollTop = 0
    app = createApp({
      setup() {
        visitKey = usePublicVisits(ref(portal as HTMLElement)).visitKey
        return () => h('div')
      }
    })
    app.use(router)
    await router.push('/articles')
    app.mount(document.createElement('div'))
  })
  afterEach(() => app.unmount())

  it('returns to the same visit and scroll position on back', async () => {
    const list = visitKey.value
    portal.scrollTop = 2263
    await push('/articles/a-20')
    expect(visitKey.value).not.toBe(list)
    expect(portal.scrollTop).toBe(0)
    portal.scrollTop = 500
    await go(-1)
    expect(visitKey.value).toBe(list)
    expect(portal.scrollTop).toBe(2263)
  })

  it('starts a fresh visit at the top when a page is opened again', async () => {
    const list = visitKey.value
    portal.scrollTop = 900
    await push('/articles/a-1')
    await push('/articles')
    expect(visitKey.value).not.toBe(list)
    expect(portal.scrollTop).toBe(0)
  })

  it('ignores anchor changes inside a page', async () => {
    await push('/articles/a-1')
    const detail = visitKey.value
    portal.scrollTop = 700
    await router.replace({ hash: '#part' })
    expect(visitKey.value).toBe(detail)
    await push('/articles/a-1#other')
    expect(visitKey.value).toBe(detail)
    expect(portal.scrollTop).toBe(700)
    await push('/cases')
    await go(-1)
    expect(visitKey.value).toBe(detail)
    expect(portal.scrollTop).toBe(700)
  })

  it('forgets forward visits once a new page is opened from an earlier one', async () => {
    await push('/cases')
    const cases = visitKey.value
    portal.scrollTop = 300
    await go(-1)
    await push('/cases')
    expect(visitKey.value).not.toBe(cases)
    expect(portal.scrollTop).toBe(0)
  })
})
