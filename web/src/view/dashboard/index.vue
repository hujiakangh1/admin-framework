<template>
  <div class="h-full gva-container2 overflow-auto">
    <div class="mx-auto max-w-[1440px] space-y-4 p-4 lg:px-6 lg:py-5">
      <header class="flex flex-col gap-1 pt-1 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h1 class="m-0 text-[22px] font-semibold leading-tight text-[var(--gva-ink)]">
            {{ greeting }}，{{ userStore.userInfo.nickName || '管理员' }}
          </h1>
          <p class="m-0 mt-1.5 text-sm text-[var(--gva-muted)]">
            当前角色“{{ userStore.userInfo.authority?.authorityName || '未分配' }}”可使用
            {{ moduleCount }} 个功能模块。
          </p>
        </div>
        <time class="text-sm text-[var(--gva-muted)]" :datetime="isoDate">{{ today }}</time>
      </header>

      <div class="grid grid-cols-1 items-start gap-4 xl:grid-cols-12">
        <div class="grid grid-cols-1 gap-4 xl:col-span-8">
          <gva-card title="功能模块" description="按菜单分组，点击直接进入该模块的第一个页面">
            <gva-module-map />
          </gva-card>

          <gva-card
            v-if="hasBlog"
            title="个人品牌站"
            description="博客是后台中的一个模块，这里汇总它的内容状态"
          >
            <gva-blog-overview />
          </gva-card>
        </div>

        <div class="grid grid-cols-1 gap-4 xl:col-span-4">
          <gva-card title="快捷入口">
            <gva-quick-link />
          </gva-card>
          <gva-card title="公告">
            <gva-notice />
          </gva-card>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed } from 'vue'
  import { useUserStore } from '@/pinia/modules/user'
  import { useRouterStore } from '@/pinia/modules/router'
  import type { MenuRecord } from '@/types/menu'
  import { GvaNotice, GvaQuickLink, GvaCard, GvaModuleMap, GvaBlogOverview } from './components'

  defineOptions({
    name: 'Dashboard'
  })

  const userStore = useUserStore()
  const routerStore = useRouterStore()

  const now = new Date()
  const isoDate = now.toISOString().slice(0, 10)
  const today = now.toLocaleDateString('zh-CN', {
    year: 'numeric',
    month: 'long',
    day: 'numeric',
    weekday: 'long'
  })

  const greeting = computed(() => {
    const hour = now.getHours()
    if (hour < 6) return '夜深了'
    if (hour < 12) return '上午好'
    if (hour < 14) return '中午好'
    if (hour < 18) return '下午好'
    return '晚上好'
  })

  const moduleCount = computed(() => {
    const menus = (routerStore.asyncRouters[0]?.children || []) as unknown as MenuRecord[]
    return menus.filter((item) => !item.hidden && item.name !== 'dashboard').length
  })

  const hasBlog = computed(() =>
    ['blogArticle', 'blogCase', 'blogProfile'].some((name) => routerStore.routeMap[name])
  )
</script>
