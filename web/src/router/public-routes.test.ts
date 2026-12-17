import { createMemoryHistory, createRouter } from 'vue-router'
import { describe, expect, it, vi } from 'vitest'
import type { RouteLocationNormalized } from 'vue-router'
import { createNavigationGuard } from '@/permission'
import { staticRoutes } from './index'

const createStaticRouter = () =>
  createRouter({
    history: createMemoryHistory(),
    routes: staticRoutes
  })

const asNavigationLocation = (path: string, router: ReturnType<typeof createStaticRouter>) =>
  router.resolve(path) as unknown as RouteLocationNormalized

const routeByPath = (path: string) => createStaticRouter().resolve(path)

describe('public route boundary', () => {
  it('marks every portal page public without marking the admin entry public', () => {
    expect(routeByPath('/').meta.public).toBe(true)
    expect(routeByPath('/articles/bos-plugin').meta.public).toBe(true)
    expect(routeByPath('/cases/warehouse').meta.public).toBe(true)
    expect(routeByPath('/about').meta.public).toBe(true)
    expect(routeByPath('/certifications').name).toBe('PublicCertifications')
    expect(routeByPath('/certifications').meta.public).toBe(true)
    expect(routeByPath('/projects').name).toBe('PublicProjects')
    expect(routeByPath('/projects').meta.public).toBe(true)
    expect(routeByPath('/admin').meta.public).not.toBe(true)
  })

  it('has a protected layout fallback before the public catch-all', () => {
    expect(routeByPath('/layout/private-page').name).toBe('AdminLayoutFallback')
    expect(routeByPath('/unknown-page').name).toBe('PublicNotFound')
    expect(routeByPath('/layout/404').name).toBe('AdminNotFound')
  })

  it('allows anonymous public navigation without initializing private stores', async () => {
    const router = createStaticRouter()
    const setupRouter = vi.fn()
    const guard = createNavigationGuard({
      router,
      getUserStore: () => {
        throw new Error('public navigation must not access the user store')
      },
      getRouterStore: () => {
        throw new Error('public navigation must not access the router store')
      },
      setupRouter
    })

    await expect(
      guard(
        asNavigationLocation('/certifications', router),
        asNavigationLocation('/', router)
      )
    ).resolves.toBe(true)
    await expect(
      guard(
        asNavigationLocation('/articles/bos-plugin', router),
        asNavigationLocation('/', router)
      )
    ).resolves.toBe(true)
    expect(setupRouter).not.toHaveBeenCalled()
  })

  it('redirects anonymous admin navigation to login with its original path', async () => {
    const router = createStaticRouter()
    const userStore = {
      token: '',
      GetUserInfo: vi.fn(),
      ClearStorage: vi.fn(),
      userInfo: { authority: {} }
    }
    const routerStore = {
      asyncRouterFlag: 0,
      asyncRouters: [],
      SetAsyncRouter: vi.fn(),
      handleKeepAlive: vi.fn()
    }
    const guard = createNavigationGuard({
      router,
      getUserStore: () => userStore,
      getRouterStore: () => routerStore,
      setupRouter: vi.fn()
    })

    await expect(
      guard(asNavigationLocation('/admin', router), asNavigationLocation('/', router))
    ).resolves.toEqual({
      name: 'Login',
      query: { redirect: '/admin' }
    })
    expect(userStore.GetUserInfo).not.toHaveBeenCalled()
  })

  it('initializes dynamic routes before accepting an authenticated public catch-all', async () => {
    const router = createStaticRouter()
    const userStore = {
      token: 'token',
      GetUserInfo: vi.fn(),
      ClearStorage: vi.fn(),
      userInfo: { authority: {} }
    }
    const routerStore = {
      asyncRouterFlag: 0,
      asyncRouters: [],
      SetAsyncRouter: vi.fn(),
      handleKeepAlive: vi.fn()
    }
    const setupRouter = vi.fn(async () => {
      router.addRoute({ path: '/reports', name: 'AuthorizedReports', component: {} })
      routerStore.asyncRouterFlag = 1
      return true
    })
    const guard = createNavigationGuard({
      router,
      getUserStore: () => userStore,
      getRouterStore: () => routerStore,
      setupRouter
    })

    const result = await guard(
      asNavigationLocation('/reports', router),
      asNavigationLocation('/', router)
    )
    expect(result).toEqual({ path: '/reports' })
    expect(setupRouter).toHaveBeenCalledTimes(1)
    expect(router.resolve('/reports').name).toBe('AuthorizedReports')
  })

  it('retries authenticated layout fallback after registering dynamic routes', async () => {
    const router = createStaticRouter()
    const userStore = {
      token: 'token',
      GetUserInfo: vi.fn(),
      ClearStorage: vi.fn(),
      userInfo: { authority: {} }
    }
    const routerStore = {
      asyncRouterFlag: 0,
      asyncRouters: [],
      SetAsyncRouter: vi.fn(),
      handleKeepAlive: vi.fn()
    }
    const setupRouter = vi.fn(async () => {
      router.addRoute({
        path: '/layout/reports',
        name: 'AuthorizedLayoutReports',
        component: {}
      })
      routerStore.asyncRouterFlag = 1
      return true
    })
    const guard = createNavigationGuard({
      router,
      getUserStore: () => userStore,
      getRouterStore: () => routerStore,
      setupRouter
    })

    await expect(
      guard(
        asNavigationLocation('/layout/reports', router),
        asNavigationLocation('/', router)
      )
    ).resolves.toEqual({ path: '/layout/reports' })
    expect(setupRouter).toHaveBeenCalledTimes(1)
    expect(router.resolve('/layout/reports').name).toBe('AuthorizedLayoutReports')
  })

  it('redirects authenticated layout fallback to the protected 404 route', async () => {
    const router = createStaticRouter()
    const userStore = {
      token: 'token',
      GetUserInfo: vi.fn(),
      ClearStorage: vi.fn(),
      userInfo: { authority: {} }
    }
    const routerStore = {
      asyncRouterFlag: 1,
      asyncRouters: [],
      SetAsyncRouter: vi.fn(),
      handleKeepAlive: vi.fn()
    }
    const guard = createNavigationGuard({
      router,
      getUserStore: () => userStore,
      getRouterStore: () => routerStore,
      setupRouter: vi.fn()
    })

    await expect(
      guard(
        asNavigationLocation('/layout/unknown-route', router),
        asNavigationLocation('/', router)
      )
    ).resolves.toEqual({ path: '/layout/404' })
  })

  it('initializes authenticated admin navigation once before redirecting to its default route', async () => {
    const router = createStaticRouter()
    router.addRoute({
      path: '/layout/dashboard',
      name: 'AuthorizedDashboard',
      component: {}
    })
    const userStore = {
      token: 'token',
      GetUserInfo: vi.fn(),
      ClearStorage: vi.fn(),
      userInfo: { authority: { defaultRouter: 'AuthorizedDashboard' } }
    }
    const routerStore = {
      asyncRouterFlag: 0,
      asyncRouters: [],
      SetAsyncRouter: vi.fn(),
      handleKeepAlive: vi.fn()
    }
    const setupRouter = vi.fn(async () => {
      routerStore.asyncRouterFlag = 1
      return true
    })
    const guard = createNavigationGuard({
      router,
      getUserStore: () => userStore,
      getRouterStore: () => routerStore,
      setupRouter
    })
    const adminRoute = asNavigationLocation('/admin', router)

    await expect(
      guard(adminRoute, asNavigationLocation('/', router))
    ).resolves.toEqual({
      name: 'AuthorizedDashboard'
    })
    await expect(
      guard(adminRoute, asNavigationLocation('/', router))
    ).resolves.toEqual({
      name: 'AuthorizedDashboard'
    })
    expect(setupRouter).toHaveBeenCalledTimes(1)
  })
})
