<template>
  <article class="public-entry-card public-article-card">
    <div class="public-entry-card__media" :class="{ 'has-image': imageUrl }">
      <img
        v-if="showImage"
        :src="imageUrl"
        :alt="`${article.title}封面`"
        @error="hideImage"
      />
      <span v-if="!showImage" class="public-entry-card__placeholder" aria-label="技术文章">技术文章</span>
    </div>
    <div class="public-entry-card__body">
      <time :datetime="article.publishedAt">{{ formattedDate }}</time>
      <h2><RouterLink :to="{ name: 'PublicArticleDetail', params: { slug: article.slug } }">{{ article.title }}</RouterLink></h2>
      <p>{{ article.summary }}</p>
      <RouterLink class="public-text-link" :to="{ name: 'PublicArticleDetail', params: { slug: article.slug } }">阅读全文</RouterLink>
    </div>
  </article>
</template>

<script setup lang="ts">
  import { computed, ref } from 'vue'
  import type { PublicArticleSummary } from '@/types/blog'
  import { resolvePublicMediaUrl } from '@/utils/image'

  const props = defineProps<{ article: PublicArticleSummary }>()
  const imageUrl = computed(() => resolvePublicMediaUrl(props.article.coverImageUrl))
  const imageAvailable = ref(Boolean(imageUrl.value))
  const showImage = computed(() => Boolean(imageUrl.value) && imageAvailable.value)
  const formattedDate = computed(() => {
    const date = new Date(props.article.publishedAt)
    return Number.isNaN(date.getTime())
      ? '已发布'
      : new Intl.DateTimeFormat('zh-CN', { dateStyle: 'long' }).format(date)
  })
  const hideImage = () => {
    imageAvailable.value = false
  }
</script>
