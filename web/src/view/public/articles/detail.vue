<template>
  <div class="public-page public-detail">
    <ContentState
      v-if="loading || error"
      :state="loading ? 'loading' : 'error'"
      :title="loading ? '正在加载技术文章' : '技术文章暂时不可用'"
      :description="loading ? '正在获取文章内容。' : '请稍后再次尝试加载。'"
      @retry="loadArticle"
    />
    <article v-else-if="article">
      <header class="public-detail__intro">
        <time :datetime="article.publishedAt">{{ formattedDate }}</time>
        <h1>{{ article.title }}</h1>
        <p>{{ article.seoDescription || article.summary }}</p>
      </header>
      <nav v-if="rendered.toc.length" class="public-detail__toc" aria-label="文章目录">
        <h2>本文目录</h2>
        <ol><li v-for="item in rendered.toc" :key="item.id" :class="`depth-${item.depth}`"><a :href="`#${item.id}`">{{ item.text }}</a></li></ol>
      </nav>
      <MarkdownArticle :markdown="article.contentMarkdown" />
      <nav class="public-detail__links" aria-label="继续浏览">
        <RouterLink class="public-text-link" to="/cases">浏览项目案例</RouterLink>
        <RouterLink class="public-text-link" to="/about">了解协作方式与联系渠道</RouterLink>
      </nav>
    </article>
  </div>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue'
  import { useRoute, useRouter } from 'vue-router'
  import { getPublicArticle } from '@/api/blog/public'
  import type { PublicArticleDetail } from '@/types/blog'
  import { renderBlogMarkdown } from '@/utils/blogMarkdown'
  import ContentState from '@/components/public/ContentState.vue'
  import MarkdownArticle from '@/components/public/MarkdownArticle.vue'

  const route = useRoute()
  const router = useRouter()
  const article = ref<PublicArticleDetail | null>(null)
  const loading = ref(false)
  const error = ref(false)
  const slug = computed(() => String(route.params.slug ?? ''))
  const rendered = computed(() => renderBlogMarkdown(article.value?.contentMarkdown ?? ''))
  const formattedDate = computed(() => {
    const date = new Date(article.value?.publishedAt ?? '')
    return Number.isNaN(date.getTime()) ? '已发布' : new Intl.DateTimeFormat('zh-CN', { dateStyle: 'long' }).format(date)
  })

  const loadArticle = async () => {
    loading.value = true
    error.value = false
    article.value = null
    try {
      const response = await getPublicArticle(slug.value)
      if (response.code === 7 && response.msg === '内容不存在') {
        await router.replace({ name: 'PublicNotFound' })
        return
      }
      if (response.code !== 0) throw new Error('Public article request failed')
      article.value = response.data
    } catch {
      error.value = true
    } finally {
      loading.value = false
    }
  }

  watch(slug, () => { void loadArticle() }, { immediate: true })
</script>
