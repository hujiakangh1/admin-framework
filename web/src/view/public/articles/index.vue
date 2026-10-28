<script setup lang="ts">
  import { getPublicArticles } from '@/api/blog/public'
  import { usePublicFeed } from '@/composables/usePublicContent'
  import ArticleCard from '@/components/public/ArticleCard.vue'
  import ContentState from '@/components/public/ContentState.vue'
  const { items, loading, error, hasMore, load } =
    usePublicFeed(getPublicArticles)
</script>
<template>
  <section class="public-page">
    <div class="page-heading">
      <p class="eyebrow">ENGINEERING NOTES</p>
      <h1>技术文章</h1>
      <p>从业务问题出发，记录实现细节与工程思考。</p>
    </div>
    <div v-if="items.length" class="public-card-grid">
      <ArticleCard
        v-for="article in items"
        :key="article.slug"
        :article="article"
      />
    </div>
    <ContentState
      v-if="loading"
      state="loading"
      title="正在加载文章"
      description="请稍候。"
    /><ContentState
      v-else-if="error"
      state="error"
      title="文章暂时无法加载"
      description="请检查网络后重试。"
      @retry="load(items.length > 0)"
    /><ContentState
      v-else-if="!items.length"
      state="empty"
      title="文章正在整理中"
      description="发布后的工程笔记将在这里展示。"
    />
    <div v-if="hasMore && !error" class="load-more">
      <button
        class="public-button secondary"
        :disabled="loading"
        @click="load(true)"
      >
        加载更多文章
      </button>
    </div>
  </section>
</template>
