<template>
  <div class="gva-tabs">
    <el-tabs
      v-model="activeValue"
      :closable="!(historys.length === 1 && $route.name === defaultRouter)"
      type="card"
      class="gva-tabs-bar bg-white text-slate-700 dark:text-slate-500 dark:bg-slate-900"
      @contextmenu.prevent="openContextMenu($event)"
      @tab-click="changeTab"
      @tab-remove="removeTab"
      @click.middle.prevent="middleCloseTab($event)"
    >
      <el-tab-pane
        v-for="item in historys"
        :key="getFmtString(item)"
        :label="item.meta.title"
        :name="getFmtString(item)"
        :tab="item"
        class="border-none"
      >
        <template #label>
          <span
            :tab="item"
            :class="
              activeValue === getFmtString(item)
                ? 'text-active'
                : 'text-gray-600 dark:text-slate-400 '
            "
            ><i
              :class="
                activeValue === getFmtString(item)
                  ? 'text-active'
                  : 'text-gray-600 dark:text-slate-400'
              "
            />
            {{ fmtTitle(item.meta.title ?? '', { ...route, ...item }) }}</span
          >
        </template>
      </el-tab-pane>
    </el-tabs>
    <el-tooltip content="一键关闭打开的菜单" placement="bottom">
      <el-button
        class="tabs-close-all"
        :disabled="!canCloseTabs"
        icon="Close"
        circle
        size="small"
        aria-label="一键关闭打开的菜单"
        @click.stop="closeAll"
      />
    </el-tooltip>

    <!--自定义右键菜单html代码-->
    <ul
      v-show="contextMenuVisible"
      :style="{ left: left + 'px', top: top + 'px' }"
      class="contextmenu"
    >
      <li @click="closeAll">关闭所有</li>
      <li @click="closeLeft">关闭左侧</li>
      <li @click="closeRight">关闭右侧</li>
      <li @click="closeOther">关闭其他</li>
    </ul>
  </div>
</template>

<script setup lang="ts">
  import type {
    LocationQuery,
    RouteLocationNormalizedLoaded,
    RouteMeta,
    RouteParams
  } from 'vue-router'
  import type { TabsPaneContext, TabPaneName } from 'element-plus'
  import { emitter } from '@/utils/bus'
  import { computed, onUnmounted, ref, watch, nextTick } from 'vue'
  import { useRoute, useRouter } from 'vue-router'
  import { useUserStore } from '@/pinia/modules/user'
  import { fmtTitle } from '@/utils/fmtRouterTitle'

  defineOptions({
    name: 'HistoryComponent'
  })

  const route = useRoute()
  const router = useRouter()

  interface HistoryTab {
    name: string
    meta: RouteMeta
    query: LocationQuery
    params: RouteParams
  }
  type TabRoute = Pick<RouteLocationNormalizedLoaded, 'name' | 'query' | 'params'>
  interface SwitchTabPayload {
    name: string
    query?: LocationQuery
    params?: RouteParams
  }
  const getFmtString = (item: TabRoute) => {
    return String(item.name) + JSON.stringify(item.query) + JSON.stringify(item.params)
  }

  const historys = ref<HistoryTab[]>([])
  const activeValue = ref('')
  const contextMenuVisible = ref(false)

  const userStore = useUserStore()

  const left = ref(0)
  const top = ref(0)
  const isCollapse = ref(false)
  const isMobile = ref(false)
  const rightActive = ref('')
  const defaultRouter = computed(
    () => userStore.userInfo.authority.defaultRouter ?? ''
  )
  const canCloseTabs = computed(
    () => !(historys.value.length === 1 && route.name === defaultRouter.value)
  )
  const openContextMenu = (e: MouseEvent) => {
    if (historys.value.length === 1 && route.name === defaultRouter.value) {
      return false
    }
    const target = e.target
    if (!(target instanceof HTMLElement)) return false
    const id = target.nodeName === 'SPAN' ? target.offsetParent?.id : target.id
    if (id) {
      contextMenuVisible.value = true

      left.value = e.clientX
      top.value = e.clientY + 10
      rightActive.value = id.substring(4)
    }
  }
  const closeAll = () => {
    historys.value = [
      {
        name: defaultRouter.value,
        meta: {
          title: '首页'
        },
        query: {},
        params: {}
      }
    ]
    router.push({ name: defaultRouter.value })
    contextMenuVisible.value = false
    sessionStorage.setItem('historys', JSON.stringify(historys.value))
  }
  const closeLeft = () => {
    let right: HistoryTab | undefined
    const rightIndex = historys.value.findIndex((item) => {
      if (getFmtString(item) === rightActive.value) {
        right = item
      }
      return getFmtString(item) === rightActive.value
    })
    const activeIndex = historys.value.findIndex(
      (item) => getFmtString(item) === activeValue.value
    )
    historys.value.splice(0, rightIndex)
    if (rightIndex > activeIndex) {
      if (right) router.push(right)
    }
    sessionStorage.setItem('historys', JSON.stringify(historys.value))
  }
  const closeRight = () => {
    let right: HistoryTab | undefined
    const leftIndex = historys.value.findIndex((item) => {
      if (getFmtString(item) === rightActive.value) {
        right = item
      }
      return getFmtString(item) === rightActive.value
    })
    const activeIndex = historys.value.findIndex(
      (item) => getFmtString(item) === activeValue.value
    )
    historys.value.splice(leftIndex + 1, historys.value.length)
    if (leftIndex < activeIndex) {
      if (right) router.push(right)
    }
    sessionStorage.setItem('historys', JSON.stringify(historys.value))
  }
  const closeOther = () => {
    let right: HistoryTab | undefined
    historys.value = historys.value.filter((item) => {
      if (getFmtString(item) === rightActive.value) {
        right = item
      }
      return getFmtString(item) === rightActive.value
    })
    if (right) router.push(right)
    sessionStorage.setItem('historys', JSON.stringify(historys.value))
  }
  const isSame = (route1: TabRoute, route2: TabRoute) => {
    if (route1.name !== route2.name) {
      return false
    }
    if (
      Object.keys(route1.query).length !== Object.keys(route2.query).length ||
      Object.keys(route1.params).length !== Object.keys(route2.params).length
    ) {
      return false
    }
    for (const key in route1.query) {
      if (route1.query[key] !== route2.query[key]) {
        return false
      }
    }
    for (const key in route1.params) {
      if (route1.params[key] !== route2.params[key]) {
        return false
      }
    }
    return true
  }
  const setTab = (route: RouteLocationNormalizedLoaded) => {
    if (!historys.value.some((item) => isSame(item, route))) {
      const obj: HistoryTab = {
        name: String(route.name ?? ''),
        meta: { ...route.meta },
        query: route.query,
        params: route.params
      }
      delete obj.meta.matched
      historys.value.push(obj)
    }
    window.sessionStorage.setItem('activeValue', getFmtString(route))
  }

  const historyMap = ref<Record<string, HistoryTab>>({})

  const changeTab = (TabsPaneContext: TabsPaneContext) => {
    const name = TabsPaneContext?.props?.name
    if (!name) return
    const tab = historyMap.value[name]
    router.push({
      name: tab.name,
      query: tab.query,
      params: tab.params
    })
  }
  const removeTab = (tab: TabPaneName) => {
    const index = historys.value.findIndex((item) => getFmtString(item) === tab)
    if (getFmtString(route) === tab) {
      if (historys.value.length === 1) {
        router.push({ name: defaultRouter.value })
      } else {
        if (index < historys.value.length - 1) {
          router.push({
            name: historys.value[index + 1].name,
            query: historys.value[index + 1].query,
            params: historys.value[index + 1].params
          })
        } else {
          router.push({
            name: historys.value[index - 1].name,
            query: historys.value[index - 1].query,
            params: historys.value[index - 1].params
          })
        }
      }
    }
    historys.value.splice(index, 1)
  }

  const hideContextMenu = () => {
    contextMenuVisible.value = false
  }
  watch(contextMenuVisible, (visible) => {
    if (visible) {
      document.body.addEventListener('click', hideContextMenu)
    } else {
      document.body.removeEventListener('click', hideContextMenu)
    }
  })

  watch(
    () => route,
    (to) => {
      if (to.name === 'Login' || to.name === 'Reload') {
        return
      }
      historys.value = historys.value.filter((item) => !item.meta.closeTab)
      setTab(to)
      sessionStorage.setItem('historys', JSON.stringify(historys.value))
      activeValue.value = (window.sessionStorage.getItem('activeValue') ?? '')
    },
    { deep: true }
  )

  watch(
    () => historys.value,
    () => {
      sessionStorage.setItem('historys', JSON.stringify(historys.value))
      historyMap.value = {}
      historys.value.forEach((item) => {
        historyMap.value[getFmtString(item)] = item
      })
      emitter.emit('setKeepAlive', historys.value)
    },
    {
      deep: true
    }
  )

  const tabHandlers = new Map<string, (_payload: unknown) => void>()
  const onTabEvent = (event: string, handler: (_payload: unknown) => void) => {
    tabHandlers.set(event, handler)
    emitter.on(event, handler)
  }
  const initPage = () => {
    // 全局监听 关闭当前页面函数
    onTabEvent('closeThisPage', () => {
      removeTab(getFmtString(route))
    })
    // 全局监听 关闭所有页面函数
    onTabEvent('closeAllPage', () => {
      closeAll()
    })
    onTabEvent('mobile', (data) => {
      isMobile.value = Boolean(data)
    })
    onTabEvent('collapse', (data) => {
      isCollapse.value = Boolean(data)
    })

    onTabEvent('setQuery', (payload) => {
      const data = payload as Record<string, string>
      const index = historys.value.findIndex(
        (item) => getFmtString(item) === activeValue.value
      )
      historys.value[index].query = data
      activeValue.value = getFmtString(historys.value[index])
      const currentUrl = window.location.href.split('?')[0]
      const currentSearchParams = new URLSearchParams(data).toString()
      window.history.replaceState(
        {},
        '',
        `${currentUrl}?${currentSearchParams}`
      )
      sessionStorage.setItem('historys', JSON.stringify(historys.value))
    })

    onTabEvent('switchTab', async (payload) => {
      const data = payload as SwitchTabPayload
      const index = historys.value.findIndex((item) => item.name === data.name)
      if (index < 0) {
        return
      }
      if (data.query) {
        for (const key in data.query) data.query[key] = String(data.query[key])
      }
      if (data.params) {
        for (const key in data.params) data.params[key] = String(data.params[key])
      }

      historys.value[index].query = data.query || {}
      historys.value[index].params = data.params || {}
      await nextTick()
      router.push(historys.value[index])
    })
    const initHistorys = [
      {
        name: defaultRouter.value,
        meta: {
          title: '首页'
        },
        query: {},
        params: {}
      }
    ]
    setTab(route)
    historys.value =
      (JSON.parse(sessionStorage.getItem('historys') ?? 'null') as HistoryTab[] | null) || initHistorys
    if (!(window.sessionStorage.getItem('activeValue') ?? '')) {
      activeValue.value = getFmtString(route)
    } else {
      activeValue.value = (window.sessionStorage.getItem('activeValue') ?? '')
    }
    if (window.sessionStorage.getItem('needCloseAll') === 'true') {
      closeAll()
      window.sessionStorage.removeItem('needCloseAll')
    }
  }
  initPage()

  onUnmounted(() => {
    tabHandlers.forEach((handler, event) => emitter.off(event, handler))
    document.body.removeEventListener('click', hideContextMenu)
  })

  const middleCloseTab = (e: MouseEvent) => {
    if (historys.value.length === 1 && route.name === defaultRouter.value) {
      return false
    }
    const target = e.target
    if (!(target instanceof HTMLElement)) return false
    const id = target.nodeName === 'SPAN' ? target.offsetParent?.id : target.id
    if (id) {
      removeTab(id.substring(4))
    }
  }
</script>

<style lang="scss" scoped>
  .contextmenu {
    @apply bg-white dark:bg-slate-900 w-28 m-0 py-2.5 px-0 border border-gray-200 text-sm shadow-md rounded absolute z-50 border-solid dark:border-slate-800;
  }

  .contextmenu li {
    @apply text-slate-700 dark:text-slate-200 text-base list-none px-4 py-1.5 hover:bg-gray-100 dark:hover:bg-gray-600 cursor-pointer;
  }

  $base-tag-item-height: 4rem;

  .gva-tabs {
    position: relative;

    .tabs-close-all {
      position: absolute;
      top: 8px;
      right: 10px;
      z-index: 2;
    }

    ::v-deep(.el-tabs--card > .el-tabs__header) {
      border: none;
    }
    ::v-deep(.el-tabs__nav-wrap) {
      padding-right: 48px;
    }
    ::v-deep(.el-tabs__nav-scroll) {
      padding: 4px 4px;
    }

    ::v-deep(.el-tabs__nav) {
      border: 0;
    }

    ::v-deep(.el-tabs__header) {
      border-bottom: 0;
    }
    ::v-deep(.gva-tabs-bar) {
      border-bottom: 1px solid var(--gva-line);
    }
    ::v-deep(.el-tabs__item) {
      box-sizing: border-box;
      border: 1px solid transparent !important;
      border-radius: 6px;
      margin: 0 2px;
      height: 30px;
      font-size: 13px;
      transition:
        background-color 0.15s ease,
        padding 0.3s cubic-bezier(0.645, 0.045, 0.355, 1) !important;
      &:hover {
        background: var(--gva-hover);
      }
      &.is-active {
        background: var(--el-color-primary-light-9);
        border-color: var(--el-color-primary-light-7) !important;
        font-weight: 500;
      }
    }
  }
</style>
