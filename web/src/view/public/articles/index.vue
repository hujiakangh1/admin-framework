<script setup lang="ts">
  import { computed, ref } from 'vue'
  import { getPublicArticles } from '@/api/blog/public'
  import { usePublicFeed } from '@/composables/usePublicContent'
  import ArticleCard from '@/components/public/ArticleCard.vue'
  import ContentState from '@/components/public/ContentState.vue'
  const { items, loading, error, hasMore, load } =
    usePublicFeed(getPublicArticles)
  const query = ref('')
  const keyword = computed(() => query.value.trim().toLowerCase())
  const visible = computed(() =>
    keyword.value
      ? items.value.filter((article) =>
          `${article.title} ${article.summary}`
            .toLowerCase()
            .includes(keyword.value)
        )
      : items.value
  )
</script>
<template>
  <section class="public-page">
    <div class="page-heading">
      <p class="eyebrow">ENGINEERING NOTES</p>
      <h1>技术文章</h1>
      <p>从业务问题出发，记录实现细节与工程思考。</p>
    </div>
    <label v-if="items.length" class="search-box">
      <span class="visually-hidden">搜索文章</span>
      <span class="search-icon" aria-hidden="true">⌕</span>
      <input
        v-model="query"
        type="search"
        placeholder="搜索已加载文章的标题或摘要"
        autocomplete="off"
      />
    </label>
    <div v-if="visible.length" class="public-card-grid">
      <ArticleCard
        v-for="article in visible"
        :key="article.slug"
        :article="article"
      />
    </div>
    <p
      v-else-if="keyword && items.length && !loading"
      class="search-empty"
      role="status"
    >
      没有找到与“{{ query.trim() }}”相关的已加载文章。
    </p>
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
