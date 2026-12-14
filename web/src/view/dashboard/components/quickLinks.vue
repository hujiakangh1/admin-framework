<template>
  <div class="space-y-4">
    <div class="grid grid-cols-2 gap-2">
      <button
        v-for="(item, index) in shortcuts"
        :key="index"
        class="gva-quick group"
        type="button"
        @click="toPath(item)"
      >
        <el-icon :size="16" class="text-[var(--gva-muted)] group-hover:text-[var(--el-color-primary)]">
          <component :is="item.icon" />
        </el-icon>
        <span class="truncate text-sm">{{ item.title }}</span>
      </button>
    </div>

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
  import {
    Menu,
    Link,
    User,
    Service,
    Files,
    Memo
  } from '@element-plus/icons-vue'
  import { useRouter } from 'vue-router'
  import { apiDocsEnabled, isApiDocsUrl, toDoc } from '@/utils/doc'
  import type { Component } from 'vue'

  interface QuickLink {
    icon: Component
    title: string
    path: string
  }

  const router = useRouter()

  const toPath = (item: QuickLink) => {
    router.push({ name: item.path })
  }

  const openLink = (item: QuickLink) => {
    toDoc(item.path)
  }

  const shortcuts = [
    { icon: Menu, title: '菜单管理', path: 'menu' },
    { icon: Link, title: 'API管理', path: 'api' },
    { icon: Service, title: '角色管理', path: 'authority' },
    { icon: User, title: '用户管理', path: 'user' },
    { icon: Files, title: '媒体库', path: 'upload' },
    { icon: Memo, title: '文章管理', path: 'blogArticle' }
  ]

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
