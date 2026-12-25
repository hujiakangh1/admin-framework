<template>
  <div
    class="gva-aside relative h-full bg-white text-slate-700 dark:text-slate-300 dark:bg-slate-900"
    :class="isCollapse ? 'px-1' : 'px-3 pt-2'"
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
        @select="selectMenuItem"
      >
        <template v-for="item in menus">
          <aside-component
            v-if="!item.hidden"
            :key="item.name"
            :router-info="item"
          />
        </template>
      </el-menu>
    </el-scrollbar>
    <div
      class="gva-aside-toggle absolute bottom-6 w-8 h-8 flex items-center justify-center rounded-lg cursor-pointer text-slate-500 dark:text-slate-400"
      :class="isCollapse ? 'right-0 left-0 mx-auto' : 'right-2'"
      role="button"
      tabindex="0"
      :aria-label="isCollapse ? '展开侧边栏' : '收起侧边栏'"
      @click="toggleCollapse"
      @keydown.enter.prevent="toggleCollapse"
    >
      <el-icon v-if="!isCollapse">
        <DArrowLeft />
      </el-icon>
      <el-icon v-else>
        <DArrowRight />
      </el-icon>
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
  const route = useRoute()
  const router = useRouter()
  const routerStore = useRouterStore()
  const isCollapse = ref(false)
  type NavigationMenu = (typeof routerStore.routeMap)[string] & {
    parameters?: Array<{ type: string; key: string; value: string }>
  }
  const menus = computed(() =>
    (routerStore.asyncRouters[0]?.children || []) as unknown as NavigationMenu[]
  )
  const active = ref('')
  const layoutSideWidth = computed(() => {
    if (!isCollapse.value) {
      return config.value.layout_side_width
    } else {
      return config.value.layout_side_collapsed_width
    }
  })
  watchEffect(() => {
    if (route.name === 'gvaLayoutIframe') {
      active.value = decodeURIComponent(String(route.query.url))
      return
    }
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

  const restoreHighlight = () => reapplyHighlight(active)

  const selectMenuItem = (index: string) => {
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
    if (index.indexOf('http://') > -1 || index.indexOf('https://') > -1) {
        window.open(index, '_blank')
        restoreHighlight()
    } else {
      // 不返回 Promise：Vue 会截住其中的错误，“错误日志”就收不到了
      navigateOrRestore(
        () => router.push({ name: index, query, params }),
        restoreHighlight
      )
    }
  }

  const toggleCollapse = () => {
    isCollapse.value = !isCollapse.value
  }
</script>

<style lang="scss">
  .gva-aside {
    border-right: 1px solid var(--gva-line);
  }
  .gva-aside-toggle {
    border: 1px solid var(--gva-line);
    transition: background-color 0.15s ease, color 0.15s ease;
    &:hover {
      background: var(--gva-hover);
      color: var(--el-color-primary);
    }
  }
</style>
