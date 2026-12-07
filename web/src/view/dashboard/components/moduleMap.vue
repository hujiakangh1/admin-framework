<template>
  <div v-if="modules.length" class="grid grid-cols-1 gap-3 sm:grid-cols-2 2xl:grid-cols-3">
    <button
      v-for="item in modules"
      :key="item.name"
      type="button"
      class="gva-module group"
      @click="open(item)"
    >
      <span class="gva-module-icon">
        <el-icon v-if="item.icon" :size="18"><component :is="item.icon" /></el-icon>
        <span v-else class="text-sm font-semibold">{{ item.title.slice(0, 1) }}</span>
      </span>
      <span class="min-w-0 flex-1">
        <span class="flex items-center justify-between gap-2">
          <span class="truncate text-sm font-semibold text-[var(--gva-ink)]">
            {{ item.title }}
          </span>
          <span v-if="item.children.length" class="shrink-0 text-xs text-[var(--gva-muted)]">
            {{ item.children.length }} 个页面
          </span>
        </span>
        <span class="mt-1 block truncate text-xs text-[var(--gva-muted)]">
          {{ item.children.length ? item.children.join('、') : '单页功能' }}
        </span>
      </span>
    </button>
  </div>
  <el-empty v-else :image-size="72" description="当前角色还没有分配菜单，请联系管理员在“角色管理”中授权。" />
</template>

<script setup lang="ts">
  import { computed } from 'vue'
  import { useRouter } from 'vue-router'
  import { useRouterStore } from '@/pinia/modules/router'
  import type { MenuRecord } from '@/types/menu'

  interface ModuleEntry {
    name: string
    title: string
    icon?: string
    target: string
    children: string[]
  }

  const router = useRouter()
  const routerStore = useRouterStore()

  const isVisible = (item: MenuRecord) => !item.hidden && !item.meta?.hidden

  // 找到模块内第一个可直接打开的页面；父级菜单本身通常只是容器
  const firstLeaf = (item: MenuRecord): string => {
    const child = (item.children || []).find(isVisible)
    return child ? firstLeaf(child) : item.name
  }

  const modules = computed<ModuleEntry[]>(() => {
    const menus = (routerStore.asyncRouters[0]?.children || []) as unknown as MenuRecord[]
    return menus
      .filter((item) => isVisible(item) && item.name !== 'dashboard')
      .filter((item) => !/^https?:\/\//.test(item.name))
      .map((item) => ({
        name: item.name,
        title: item.meta?.title || item.name,
        icon: typeof item.meta?.icon === 'string' ? item.meta.icon : undefined,
        target: firstLeaf(item),
        children: (item.children || [])
          .filter(isVisible)
          .map((child) => child.meta?.title || child.name)
      }))
  })

  const open = (item: ModuleEntry) => {
    router.push({ name: item.target })
  }
</script>

<style scoped lang="scss">
  .gva-module {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    padding: 12px 14px;
    text-align: left;
    cursor: pointer;
    background: transparent;
    border: 1px solid var(--gva-line);
    border-radius: 10px;
    transition:
      border-color 0.15s ease,
      background-color 0.15s ease;

    &:hover,
    &:focus-visible {
      border-color: var(--el-color-primary-light-5);
      background: var(--gva-hover);
      outline: none;
    }
    &:focus-visible {
      box-shadow: 0 0 0 3px var(--el-color-primary-light-8);
    }
  }
  .gva-module-icon {
    display: flex;
    flex-shrink: 0;
    align-items: center;
    justify-content: center;
    width: 36px;
    height: 36px;
    border-radius: 8px;
    color: var(--el-color-primary);
    background: var(--el-color-primary-light-9);
  }
</style>
