import { afterEach, describe, expect, it, vi } from 'vitest'

describe('router start-up with an old hash link', () => {
  afterEach(() => {
    window.history.replaceState(null, '', '/')
    vi.resetModules()
  })

  it('rewrites /#/login to /login before the router reads the address', async () => {
    window.history.replaceState(null, '', '/#/login?redirect=%2Fadmin')
    vi.resetModules()
    const { default: router } = await import('./index')
    expect(window.location.pathname).toBe('/login')
    expect(window.location.search).toBe('?redirect=%2Fadmin')
    expect(window.location.hash).toBe('')
    expect(router.resolve(window.location.pathname).name).toBe('Login')
  })

  it('leaves an ordinary anchor on a clean URL untouched', async () => {
    window.history.replaceState(null, '', '/about#contact')
    vi.resetModules()
    await import('./index')
    expect(window.location.pathname).toBe('/about')
    expect(window.location.hash).toBe('#contact')
  })
})
