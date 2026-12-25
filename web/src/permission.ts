import { useUserStore } from '@/pinia/modules/user'
import { useRouterStore } from '@/pinia/modules/router'
import getPageTitle from '@/utils/page'
import router from '@/router'
import { ElMessage } from 'element-plus'
import Nprogress from 'nprogress'
import 'nprogress/nprogress.css'
import type {
  NavigationGuardReturn,
  RouteLocationNormalized,
  RouteLocationRaw,
  RouteRecordRaw,
  Router
} from 'vue-router'
import type { AsyncRouterItem } from '@/utils/asyncRouter'
import type { MenuMeta } from '@/types/menu'

// 配置 NProgress
Nprogress.configure({
  showSpinner: false,
  ease: 'ease',
  speed: 500
})

// 白名单路由
const WHITE_LIST = ['Login', 'Init', 'Onboarding']

interface UserStore {
  token: string
  userInfo: {
    authority: {
      defaultRouter?: string
    }
  }
  GetUserInfo: () => Promise<unknown>
  ClearStorage: () => Promise<void>
}

interface RouterStore {
  asyncRouterFlag: number
  asyncRouters: ReturnType<typeof useRouterStore>['asyncRouters']
  SetAsyncRouter: () => Promise<boolean>
  handleKeepAlive: (_to: RouteLocationNormalized) => Promise<void>
}

interface PermissionRoute {
  path: string
  name?: string
  component?: unknown
  meta?: MenuMeta
  children?: PermissionRoute[]
  redirect?: string
}

export interface NavigationGuardDependencies {
  router: Router
  getUserStore: () => UserStore
  getRouterStore: () => RouterStore
  setupRouter: (_userStore: UserStore) => Promise<boolean>
}

function isExternalUrl(val: unknown): boolean {
  return typeof val === 'string' && /^(https?:)?\/\//.test(val)
}

// 工具函数：统一路径归一化
function normalizeAbsolutePath(p: unknown): string {
  const s = '/' + String(p || '')
  return s.replace(/\/+/g, '/')
}

function normalizeRelativePath(p: unknown): string {
  return String(p || '').replace(/^\/+/, '')
}

// 安全注册：仅在路由名不存在时注册顶级路由
function addTopLevelIfAbsent(r: RouteRecordRaw): void {
  if (!router.hasRoute(r.name as string)) {
    router.addRoute(r)
  }
}

// 将 n 级菜单扁平化为：
// - 常规：一级 layout + 二级页面组件
// - 若某节点 meta.defaultMenu === true：该节点为顶级（不包裹在 layout 下），其子节点作为该顶级的二级页面组件
function addRouteByChildren(
  route: PermissionRoute | undefined,
  segments: string[] = [],
  parentName: string | null = null
): void {
  // 防御：无效节点直接跳过
  if (!route) return

  // 跳过外链根节点
  if (
    isExternalUrl(route.path) ||
    isExternalUrl(route.name) ||
    isExternalUrl(route.component)
  ) {
    return
  }

  // 顶层 layout 仅用于承载，不参与路径拼接
  if (route.name === 'layout') {
    route.children?.forEach((child) => addRouteByChildren(child, [], null))
    return
  }

  // 如果标记为 defaultMenu，则该路由应作为顶级路由（不包裹在 layout 下）
  if (route.meta?.defaultMenu === true && parentName === null) {
    const fullPath = [...segments, route.path].filter(Boolean).join('/')
    const children = route.children ? [...route.children] : []
    const newRoute = { ...route, path: fullPath } as Record<string, unknown>
    delete newRoute.children
    delete newRoute.parent
    // 顶级路由使用绝对路径
    newRoute.path = normalizeAbsolutePath(newRoute.path)

    // 若已存在同名路由则整体跳过（之前应已处理过其子节点）
    if (router.hasRoute(route.name as string)) return
    addTopLevelIfAbsent(newRoute as unknown as RouteRecordRaw)

    // 若该 defaultMenu 节点仍有子节点，继续递归处理其子节点（挂载到该顶级路由下）
    if (children.length) {
      // 重置片段，使其成为顶级下的二级相对路径
      children.forEach((child) => addRouteByChildren(child, [], route.name ?? null))
    }
    return
  }

  // 还有子节点，继续向下收集路径片段（忽略外链片段）
  if (route.children && route.children.length) {
    if (!parentName) {
      const firstChild = route.children[0]
      if (firstChild) {
        const fullParentPath = [...segments, route.path].filter(Boolean).join('/')
        const redirectPath = normalizeRelativePath(
          [fullParentPath, firstChild.path].filter(Boolean).join('/')
        )
        const parentRoute = {
          path: normalizeRelativePath(fullParentPath),
          name: route.name, // 保留父级名称，以便 defaultRouter 可以指向它
          meta: route.meta,
          redirect: '/layout/' + redirectPath
        }
        router.addRoute('layout', parentRoute as unknown as RouteRecordRaw)
      }
    }
    const nextSegments = isExternalUrl(route.path)
      ? segments
      : [...segments, route.path]
    route.children.forEach((child) =>
      addRouteByChildren(child, nextSegments, parentName)
    )
    return
  }

  // 叶子节点：注册为其父（defaultMenu 顶级或 layout）的二级子路由
  const fullPath = [...segments, route.path].filter(Boolean).join('/')
  const newRoute = { ...route, path: fullPath } as Record<string, unknown>
  delete newRoute.children
  delete newRoute.parent
  // 子路由使用相对路径，避免 /layout/layout/... 的问题
  newRoute.path = normalizeRelativePath(newRoute.path)

  if (parentName) {
    // 挂载到 defaultMenu 顶级路由中
    router.addRoute(parentName, newRoute as unknown as RouteRecordRaw)
  } else {
    // 常规：挂载到 layout 下
    router.addRoute('layout', newRoute as unknown as RouteRecordRaw)
  }
}

// 处理路由加载
export const setupRouter = async (userStore: UserStore): Promise<boolean> => {
  try {
    const routerStore = useRouterStore()
    await userStore.GetUserInfo()
    await routerStore.SetAsyncRouter()

    // 确保先注册内置 layout
    const baseRouters =
      (routerStore.asyncRouters as AsyncRouterItem[] | undefined) || []
    const layoutRoute = baseRouters[0]
    if (layoutRoute?.name === 'layout' && !router.hasRoute('layout')) {
      const bareLayout = { ...layoutRoute, children: [] }
      router.addRoute(bareLayout as unknown as RouteRecordRaw)
    }

    // 扁平化：将 layout.children 与其余顶层异步路由一并作为二级子路由注册到 layout 下
    const toRegister: AsyncRouterItem[] = []
    if (layoutRoute?.children?.length) {
      toRegister.push(...layoutRoute.children)
    }
    if (baseRouters.length > 1) {
      baseRouters.slice(1).forEach((route) => {
        if (route?.name !== 'layout') toRegister.push(route)
      })
    }
    toRegister.forEach((route) => addRouteByChildren(route, [], null))
    return true
  } catch (error) {
    const err = error as { response?: { status?: number } }
    if (err?.response?.status === 401) {
      await userStore.ClearStorage()
      if (router.currentRoute.value.name !== 'Login') {
        await router.replace({ name: 'Login' })
      }
      return false
    }
    console.error('Setup router failed:', error)
    return false
  }
}

function authorizedDefaultRoute(
  currentRouter: Router,
  userStore: UserStore
): RouteLocationRaw {
  const defaultRouter = userStore.userInfo.authority.defaultRouter
  if (defaultRouter && currentRouter.hasRoute(defaultRouter)) {
    return { name: defaultRouter }
  }
  return { path: '/layout/404' }
}

export const createNavigationGuard = ({
  router: currentRouter,
  getUserStore,
  getRouterStore,
  setupRouter: initializeRouter
}: NavigationGuardDependencies) => {
  return async (
    to: RouteLocationNormalized,
    from: RouteLocationNormalized
  ): Promise<NavigationGuardReturn> => {
    Nprogress.start()

    const isPublic = to.matched.some((record) => record.meta.public === true)
    const isPublicNotFound = to.name === 'PublicNotFound'
    if (isPublic && !isPublicNotFound) {
      document.title = getPageTitle(to.meta.title, to)
      return true
    }

    const userStore = getUserStore()
    const routerStore = getRouterStore()
    const token = userStore.token

    if (isPublicNotFound) {
      if (!token) {
        document.title = getPageTitle(to.meta.title, to)
        return true
      }
      if (!routerStore.asyncRouterFlag) {
        const ready = await initializeRouter(userStore)
        return ready ? { path: to.fullPath } : false
      }
      document.title = getPageTitle(to.meta.title, to)
      return true
    }

    // 处理元数据和缓存
    to.meta.matched = [...to.matched]
    await routerStore.handleKeepAlive(to)
    // 设置页面标题
    document.title = getPageTitle(to.meta.title, to)

    if (to.meta.client) {
      return true
    }

    if (to.name === 'AdminLayoutFallback') {
      if (!token) {
        return { name: 'Login', query: { redirect: to.fullPath } }
      }
      if (!routerStore.asyncRouterFlag) {
        const ready = await initializeRouter(userStore)
        if (!ready) return false
        return { path: to.fullPath }
      }
      return { path: '/layout/404' }
    }

    if (to.meta.adminEntry) {
      if (!token) {
        return { name: 'Login', query: { redirect: to.fullPath } }
      }
      if (!routerStore.asyncRouterFlag) {
        const ready = await initializeRouter(userStore)
        if (!ready) return false
      }
      return authorizedDefaultRoute(currentRouter, userStore)
    }

    // 白名单路由处理
    if (WHITE_LIST.includes(String(to.name))) {
      if (token) {
        if (!routerStore.asyncRouterFlag) {
          await initializeRouter(userStore)
        }
        return authorizedDefaultRoute(currentRouter, userStore)
      }
      return true
    }

    // 需要登录的路由处理
    if (token) {
      // 处理需要跳转到首页的情况
      if (sessionStorage.getItem('needToHome') === 'true') {
        sessionStorage.removeItem('needToHome')
        return authorizedDefaultRoute(currentRouter, userStore)
      }

      // 处理异步路由
      if (!routerStore.asyncRouterFlag && !WHITE_LIST.includes(String(from.name))) {
        const ready = await initializeRouter(userStore)
        if (!ready) return false
        return to
      }

      return to.matched.length ? true : { path: '/layout/404' }
    }

    // 未登录跳转登录页
    return {
      name: 'Login',
      query: {
        redirect: to.fullPath
      }
    }
  }
}

// 移除加载动画
const removeLoading = (): void => {
  const element = document.getElementById('gva-loading-box')
  element?.remove()
}

// 路由守卫
router.beforeEach(
  createNavigationGuard({
    router,
    getUserStore: useUserStore,
    getRouterStore: useRouterStore,
    setupRouter
  })
)

// 路由加载完成
router.afterEach(() => {
  const main = document.querySelector('.main-cont.main-right')
  main?.scrollTo(0, 0)
  Nprogress.done()
})

// 路由错误处理
export const createNavigationErrorHandler =
  (notify: (_message: string) => void) =>
  (
    error: unknown,
    to: RouteLocationNormalized,
    from: RouteLocationNormalized
  ): void => {
    console.error('Router error:', error)
    // remove() 只移除元素，计时器会再把进度条画出来
    Nprogress.done()
    // 登录页会在卡片里说明进入后台失败的原因
    if (to.meta.public || from.name === 'Login') return
    notify('页面加载失败，请刷新页面后重试')
  }

router.onError(
  createNavigationErrorHandler((message) =>
    ElMessage({ type: 'error', message, showClose: true, grouping: true })
  )
)

// Remove the initial loading animation.
removeLoading()
