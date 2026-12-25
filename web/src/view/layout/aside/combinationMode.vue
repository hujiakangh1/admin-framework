<template>
  <div class="h-full">
    <div
      v-if="mode === 'head'"
      class="bg-white h-[calc(100%-4px)] text-slate-700 dark:text-slate-300 mx-2 dark:bg-slate-900 flex items-center w-[calc(100vw-600px)] overflow-auto"
    >
      <el-menu
        :default-active="routerStore.topActive"
        mode="horizontal"
        class="!border-r-0 border-b-0 w-full flex gap-1 items-center box-border h-[calc(100%-1px)]"
        unique-opened
        @select="selectTopMenuItem"
      >
        <template v-for="item in routerStore.topMenu">
          <aside-component
            v-if="!item.hidden"
            :key="item.name"
            :router-info="item"
            mode="horizontal"
          />
        </template>
      </el-menu>
    </div>
    <div
      v-if="mode === 'normal'"
      class="relative h-full bg-white text-slate-700 dark:text-slate-300 dark:bg-slate-900 shadow dark:shadow-gray-700"
      :class="isCollapse ? '' : '  px-2'"
      :style="{
        width: layoutSideWidth + 'px'
      }"
    >
      <el-scrollbar>
        <el-menu
          :collapse="isCollapse"
          :collapse-transition="false"
          :default-active="active"
          class="!border-r-0 w-full"
          unique-opened
          @select="selectLeftMenuItem"
        >
          <template v-for="item in routerStore.leftMenu">
            <aside-component
              v-if="!item.hidden"
              :key="item.name"
              :router-info="item"
            />
          </template>
        </el-menu>
      </el-scrollbar>
      <div
        class="absolute bottom-8 right-2 w-8 h-8 bg-gray-50 dark:bg-slate-800 flex items-center justify-center rounded cursor-pointer"
        :class="isCollapse ? 'right-0 left-0 mx-auto' : 'right-2'"
        @click="toggleCollapse"
      >
        <el-icon v-if="!isCollapse">
          <DArrowLeft />
        </el-icon>
        <el-icon v-else>
          <DArrowRight />
        </el-icon>
      </div>
    </div>
  </div>
</template>
<script setup lang="ts">
  import type { LocationQueryRaw, RouteParamsRaw } from 'vue-router'
  import AsideComponent from '@/view/layout/aside/asideComponent/index.vue'
  import { navigateOrRestore, reapplyHighlight } from './menuHighlight'
  import { ref, provide, watchEffect, computed } from 'vue'
  import { useRoute, useRouter } from 'vue-router'
  import { useRouterStore } from '@/pinia/modules/router'
  import { useAppStore } from '@/pinia'
  import { storeToRefs } from 'pinia'
  const appStore = useAppStore()
  const { device, config } = storeToRefs(appStore)

  defineOptions({
    name: 'GvaAside'
  })

  withDefaults(defineProps<{ mode?: string }>(), { mode: 'normal' })

  const route = useRoute()
  const router = useRouter()
  const routerStore = useRouterStore()
  const { topActive } = storeToRefs(routerStore)
  const isCollapse = ref(false)
  type NavigationMenu = (typeof routerStore.routeMap)[string] & {
    parameters?: Array<{ type: string; key: string; value: string }>
  }
  const active = ref('')
  const layoutSideWidth = computed(() => {
    if (!isCollapse.value) {
      return config.value.layout_side_width
    } else {
      return config.value.layout_side_collapsed_width
    }
  })
  watchEffect(() => {
    active.value = route.meta.activeName || String(route.name ?? '')
  })

  watchEffect(() => {
    if (device.value === 'mobile') {
      isCollapse.value = true
    } else {
      isCollapse.value = false
    }
  })

  provide('isCollapse', isCollapse)

  // 一级菜单和左侧菜单都回到当前页面所属的模块
  const restoreTopMenu = () => {
    let item = routerStore.routeMap[String(route.name ?? '')]
    while (item?.parent) item = item.parent
    routerStore.setLeftMenu(item?.name ?? null)
    return reapplyHighlight(topActive)
  }

  const selectMenuItem = (index: string, _: string[], ele: unknown, top: boolean) => {
    const query: LocationQueryRaw = {}
    const params: RouteParamsRaw = {}
    const menu = routerStore.routeMap[index] as NavigationMenu | undefined
    menu?.parameters?.forEach((item) => {
        if (item.type === 'query') {
          query[item.key] = item.value
        } else {
          params[item.key] = item.value
        }
      })
    if (index === route.name) return
    const restore = () => (top ? restoreTopMenu() : reapplyHighlight(active))
    const navigate = (name: string) => {
      // 不返回 Promise：Vue 会截住其中的错误，“错误日志”就收不到了
      navigateOrRestore(() => router.push({ name, query, params }), restore)
    }
    if (index.indexOf('http://') > -1 || index.indexOf('https://') > -1) {
        window.open(index, '_blank')
        restore()
        return
    }

      if (!top) return navigate(index)
      const leftMenu = routerStore.setLeftMenu(index)
      if (!leftMenu) return navigate(index)
      const firstMenu = leftMenu.find((item) => !item.hidden && item.path.indexOf("http://") === -1 && item.path.indexOf("https://") === -1)
      if (firstMenu) return navigate(firstMenu.name)
  }

  const selectTopMenuItem = (index: string, path: string[], item: unknown) =>
    selectMenuItem(index, path, item, true)
  const selectLeftMenuItem = (index: string, path: string[], item: unknown) =>
    selectMenuItem(index, path, item, false)

  const toggleCollapse = () => {
    isCollapse.value = !isCollapse.value
  }
</script>
