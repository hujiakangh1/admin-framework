<script setup lang="ts">
  import type { PublicArticleSummary } from '@/types/blog'
  defineProps<{ article: PublicArticleSummary }>()
  const date = (value: string | null) =>
    value ? new Date(value).toLocaleDateString('zh-CN') : ''
</script>
<template>
  <article class="post-row">
    <RouterLink :to="`/articles/${article.slug}`">
      <div class="post-row-heading">
        <h3>{{ article.title }}</h3>
        <time v-if="article.publishedAt" :datetime="article.publishedAt">{{
          date(article.publishedAt)
        }}</time>
      </div>
      <p class="post-row-summary">{{ article.summary }}</p>
    </RouterLink>
  </article>
</template>
