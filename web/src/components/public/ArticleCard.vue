<script setup lang="ts">
  import ContentCover from './ContentCover.vue'
  import type { PublicArticleSummary } from '@/types/blog'
  defineProps<{ article: PublicArticleSummary }>()
  const date = (value: string | null) =>
    value ? new Date(value).toLocaleDateString('zh-CN') : ''
</script>
<template>
  <article class="public-card">
    <RouterLink :to="`/articles/${article.slug}`"
      ><ContentCover :url="article.coverImageUrl" :label="article.title" />
      <div class="card-body">
        <p class="eyebrow">
          技术实践 <span>{{ date(article.publishedAt) }}</span>
        </p>
        <h3>{{ article.title }}</h3>
        <p class="card-description">{{ article.summary }}</p>
        <span class="text-link"
          >阅读全文 <span aria-hidden="true">↗</span></span
        >
      </div></RouterLink
    >
  </article>
</template>
