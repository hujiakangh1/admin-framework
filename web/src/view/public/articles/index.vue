<template>
  <div class="public-page">
    <header class="public-list-header">
      <p class="public-section-label">技术文章</p>
      <h1>工程实践，沉淀为可阅读的判断</h1>
      <p>围绕金蝶云星空实施、开发与系统演进，持续记录可复用的方法和技术细节。</p>
    </header>
    <div v-if="items.length" class="public-list"><ArticleCard v-for="article in items" :key="article.slug" :article="article" /></div>
    <ContentState
      v-else
      :state="loading ? 'loading' : error ? 'error' : 'empty'"
      :title="loading ? '正在加载技术文章' : error ? '技术文章暂时不可用' : '暂无公开技术文章'"
      :description="loading ? '正在获取文章列表。' : error ? '请稍后再次尝试加载。' : '公开文章发布后会显示在这里。'"
      @retry="loadArticles(true)"
    />
    <div v-if="items.length && (hasMore || error)" class="public-load-more">
      <button class="public-button public-button--secondary" type="button" :disabled="loading" @click="loadArticles()">
        {{ error ? '重新加载' : loading ? '加载中' : '加载更多' }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { onMounted, ref } from 'vue'
  import { getPublicArticles } from '@/api/blog/public'
  import type { PublicArticleSummary } from '@/types/blog'
  import ArticleCard from '@/components/public/ArticleCard.vue'
  import ContentState from '@/components/public/ContentState.vue'

  const items = ref<PublicArticleSummary[]>([])
  const page = ref(1)
  const hasMore = ref(false)
  const loading = ref(false)
  const error = ref(false)
  const pageSize = 9

  const loadArticles = async (reset = false) => {
    if (loading.value) return
    const requestedPage = reset ? 1 : page.value
    loading.value = true
    error.value = false
    try {
      const response = await getPublicArticles({ page: requestedPage, pageSize })
      if (response.code !== 0) throw new Error('Public articles request failed')
      const list = response.data.list ?? []
      items.value = reset ? list : [...items.value, ...list]
      hasMore.value = items.value.length < response.data.total
      page.value = requestedPage + 1
    } catch {
      error.value = true
    } finally {
      loading.value = false
    }
  }

  onMounted(() => { void loadArticles(true) })
</script>
