import { describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { publicRoutes } from './publicRoutes'
import { resolveAdminEntry } from './blogGuard'

describe('Blog route boundary', () => {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: publicRoutes
  })
  it('permits every public route and keeps admin paths protected', () => {
    for (const path of [
      '/',
      '/articles',
      '/articles/bos-plugin',
      '/cases',
      '/cases/example',
      '/about',
      '/unknown'
    ])
      expect(router.resolve(path).meta.public).toBe(true)
    expect(router.resolve('/admin').meta.public).not.toBe(true)
    expect(router.resolve('/layout/brand-site/articles').name).toBe(
      'AdminLayoutFallback'
    )
    expect(router.resolve('/layout/404').name).toBe('AdminNotFound')
  })
  it('requires login at the admin entry and initializes authorized routing once', async () => {
    let calls = 0
    const setup = async () => {
      calls++
      return true
    }
    const defaultRoute = () => 'dashboard'
    expect(
      await resolveAdminEntry('', '/admin', false, setup, defaultRoute)
    ).toEqual({ name: 'Login', query: { redirect: '/admin' } })
    expect(calls).toBe(0)
    expect(
      await resolveAdminEntry('token', '/admin', false, setup, defaultRoute)
    ).toEqual({ name: 'dashboard' })
    expect(
      await resolveAdminEntry('token', '/admin', true, setup, defaultRoute)
    ).toEqual({ name: 'dashboard' })
    expect(calls).toBe(1)
  })
})
