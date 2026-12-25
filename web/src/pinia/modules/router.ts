import { asyncRouterHandle, type AsyncRouterItem } from '@/utils/asyncRouter'
import { emitter } from '@/utils/bus'
import { asyncMenu } from '@/api/menu'
import { defineStore } from 'pinia'
import { ref, watchEffect } from 'vue'
import { useRoute, type RouteLocationNormalizedLoaded, type RouteRecordNormalized, type RouteRecordRaw } from 'vue-router'
import pathInfo from '@/pathInfo.json'
import { config } from '@/core/config'
import type { ApiResponse } from '@/types/api'
import type { MenuRecord } from '@/types/menu'

type DynamicRoute = Omit<MenuRecord, 'children' | 'component' | 'parent'> & {
  children?: DynamicRoute[]
  component?: string | RouteRecordRaw['component']
  parent?: DynamicRoute
}

type RouteMap = Record<string, DynamicRoute>

const componentNames = pathInfo as Record<string, string>
const notLayoutRouterArr: DynamicRoute[] = []
const keepAliveRoutersArr: string[] = []
const nameMap: Record<string, string> = {}

const formatRouter = (
  routes: DynamicRoute[] | undefined,
  routeMap: RouteMap,
  parent?: DynamicRoute
) => {
  routes?.forEach((item) => {
    item.parent = parent
    item.meta.btns = item.btns
    item.meta.hidden = item.hidden
    if (item.meta.defaultMenu === true && !parent) {
      item = { ...item, path: `/${item.path}` }
      notLayoutRouterArr.push(item)
    }
    routeMap[item.name] = item
    if (item.children?.length) {
      formatRouter(item.children, routeMap, item)
    }
  })
}

const keepAliveFilter = (routes: DynamicRoute[] | undefined) => {
  routes?.forEach((item) => {
    if (
      item.children?.some((child) => child.meta.keepAlive) ||
      item.meta.keepAlive
    ) {
      const routePath = item.meta.path
      if (routePath && componentNames[routePath]) {
        keepAliveRoutersArr.push(componentNames[routePath])
        nameMap[item.name] = componentNames[routePath]
      }
    }
    if (item.children?.length) {
      keepAliveFilter(item.children)
    }
  })
}

export const useRouterStore = defineStore('router', () => {
  const keepAliveRouters = ref<string[]>([])
  const asyncRouterFlag = ref(0)
  const asyncRouters = ref<RouteRecordRaw[]>([])
  const topMenu = ref<DynamicRoute[]>([])
  const leftMenu = ref<DynamicRoute[]>([])
  const topActive = ref('')
  const menuMap: RouteMap = {}
  const routeMap: RouteMap = {}
  const route = useRoute()

  const setKeepAliveRouters = (history: Array<{ name: string }>) => {
    const keepArrTemp = [...keepAliveRoutersArr]
    if (config.keepAliveTabs) {
      history.forEach((item) => {
        const routeInfo = routeMap[item.name]
        const routePath = routeInfo?.meta.path
        if (routePath && componentNames[routePath]) {
          keepArrTemp.push(componentNames[routePath])
        }
        if (nameMap[item.name]) {
          keepArrTemp.push(nameMap[item.name])
        }
      })
    }
    keepAliveRouters.value = Array.from(new Set(keepArrTemp))
  }

  const handleKeepAlive = async (to: RouteLocationNormalizedLoaded) => {
    if (!to.matched.some((item) => item.meta.keepAlive)) return

    const matched = to.matched as RouteRecordNormalized[]
    if (matched.length > 2) {
      for (let index = 1; index < matched.length; index++) {
        const element = matched[index - 1]
        if (element.name === 'layout') {
          matched.splice(index, 1)
          await handleKeepAlive(to)
          continue
        }

        const component = element.components?.default as
          | (() => Promise<unknown>)
          | undefined
        if (typeof component === 'function') {
          await component()
          await handleKeepAlive(to)
        }
      }
    }
  }

  const setLeftMenu = (name: string | null) => {
    if (!name) {
      leftMenu.value = []
      return undefined
    }

    sessionStorage.setItem('topActive', name)
    topActive.value = name
    leftMenu.value = menuMap[name]?.children || []
    return menuMap[name]?.children
  }

  const findTopActive = (menus: RouteMap, routeName: unknown): string | null => {
    for (const topName in menus) {
      const topItem = menus[topName]
      if (topItem.children?.some((item) => item.name === routeName)) {
        return topName
      }
      const foundName = findTopActive(
        Object.fromEntries(
          (topItem.children || []).map((item) => [item.name, item])
        ),
        routeName
      )
      if (foundName) return topName
    }
    return null
  }

  watchEffect(() => {
    let activeName = sessionStorage.getItem('topActive')
    topMenu.value = []
    ;(asyncRouters.value[0]?.children as DynamicRoute[] | undefined)?.forEach(
      (item) => {
        if (item.hidden) return
        menuMap[item.name] = item
        topMenu.value.push({ ...item, children: [] })
      }
    )
    if (!activeName || activeName === 'undefined' || activeName === 'null') {
      activeName = findTopActive(menuMap, route.name)
    }
    setLeftMenu(activeName)
  })

  emitter.on('setKeepAlive', (history) => {
    setKeepAliveRouters(history as Array<{ name: string }>)
  })

  const SetAsyncRouter = async (options: { silentError?: boolean } = {}) => {
    asyncRouterFlag.value++
    const baseRouter: DynamicRoute[] = [
      {
        path: '/layout',
        name: 'layout',
        component: 'view/layout/index.vue',
        meta: {
          title: 'layout'
        },
        children: []
      }
    ]
    const response = (await asyncMenu(options)) as unknown as ApiResponse<{
      menus: DynamicRoute[]
    }>
    const dynamicRoutes = response.data.menus
    dynamicRoutes.push({
      path: 'reload',
      name: 'Reload',
      hidden: true,
      meta: {
        title: '',
        closeTab: true
      },
      component: 'view/error/reload.vue'
    })

    formatRouter(dynamicRoutes, routeMap)
    baseRouter[0].children = dynamicRoutes
    if (notLayoutRouterArr.length) {
      baseRouter.push(...notLayoutRouterArr)
    }
    asyncRouterHandle(baseRouter as unknown as AsyncRouterItem[])
    keepAliveFilter(dynamicRoutes)
    asyncRouters.value = baseRouter as unknown as RouteRecordRaw[]
    return true
  }

  return {
    topActive,
    setLeftMenu,
    topMenu,
    leftMenu,
    asyncRouters,
    keepAliveRouters,
    asyncRouterFlag,
    SetAsyncRouter,
    routeMap,
    handleKeepAlive
  }
})
