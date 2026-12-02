<template>
  <div class="grid grid-cols-2 gap-2">
    <a
      v-for="item in wikis"
      :key="item.url"
      :href="item.url"
      class="text-sm text-black/70 dark:text-white/70 no-underline
        hover:text-[var(--el-color-primary)] dark:hover:text-white"
      target="_blank"
    >
      {{ item.title }}
    </a>
  </div>
</template>

<script setup lang="ts">
  import { apiDocsEnabled, isApiDocsUrl } from '@/utils/doc'

  const wikis = [
    {
      title: 'Vue3',
      url: 'https://v3.cn.vuejs.org/guide/introduction.html'
    },
    {
      title: 'GIN 文档',
      url: 'https://gin-gonic.com/'
    },
    {
      title: 'API 文档',
      url: '/swagger/index.html'
    },
    {
      title: '项目说明',
      url: '/about'
    }
  ].filter((item) => apiDocsEnabled || !isApiDocsUrl(item.url))
</script>

<style scoped lang="scss"></style>
