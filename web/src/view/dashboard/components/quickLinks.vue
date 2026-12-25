<template>
  <div class="space-y-4">
    <div v-if="shortcuts.length" class="grid grid-cols-2 gap-2">
      <button
        v-for="item in shortcuts"
        :key="item.name"
        class="gva-quick group"
        type="button"
        @click="router.push({ name: item.name })"
      >
        <el-icon :size="16" class="text-[var(--gva-muted)] group-hover:text-[var(--el-color-primary)]">
          <component :is="item.icon" />
        </el-icon>
        <span class="truncate text-sm">{{ item.title }}</span>
      </button>
    </div>
    <p v-else class="m-0 text-sm text-[var(--gva-muted)]">
      当前角色没有可用的快捷入口。
    </p>

    <div v-if="recentVisits.length" class="border-0 border-t border-solid border-[var(--gva-line)] pt-3">
      <button
        v-for="(item, index) in recentVisits"
        :key="index"
        class="gva-quick w-full justify-between"
        type="button"
        @click="openLink(item)"
      >
        <span class="flex items-center gap-2 text-sm">
          <el-icon :size="16"><component :is="item.icon" /></el-icon>
          {{ item.title }}
        </span>
        <span class="text-xs text-[var(--gva-muted)]">新窗口打开</span>
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed } from 'vue'
  import { Link } from '@element-plus/icons-vue'
  import { useRouter } from 'vue-router'
  import { apiDocsEnabled, isApiDocsUrl, toDoc } from '@/utils/doc'
  import { useRouterStore } from '@/pinia/modules/router'
  import { availableShortcuts } from './shortcuts'
  import type { Component } from 'vue'

  interface QuickLink {
    icon: Component
    title: string
    path: string
  }

  const router = useRouter()
  const routerStore = useRouterStore()

  const openLink = (item: QuickLink) => {
    toDoc(item.path)
  }

  const shortcuts = computed(() => availableShortcuts(routerStore.routeMap))

  const recentVisits = [
    { icon: Link, title: 'API 文档', path: '/swagger/index.html' }
  ].filter((item) => apiDocsEnabled || !isApiDocsUrl(item.path))
</script>

<style scoped lang="scss">
  .gva-quick {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 9px 10px;
    text-align: left;
    cursor: pointer;
    color: var(--gva-ink);
    background: transparent;
    border: 0;
    border-radius: 8px;
    transition: background-color 0.15s ease;
    &:hover,
    &:focus-visible {
      background: var(--gva-hover);
      outline: none;
    }
    &:focus-visible {
      box-shadow: 0 0 0 2px var(--el-color-primary-light-7);
    }
  }
</style>
