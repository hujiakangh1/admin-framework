<script setup lang="ts">
  import { getPublicCases } from '@/api/blog/public'
  import { usePublicFeed } from '@/composables/usePublicContent'
  import CaseCard from '@/components/public/CaseCard.vue'
  import ContentState from '@/components/public/ContentState.vue'
  const { items, loading, error, hasMore, load } = usePublicFeed(getPublicCases)
</script>
<template>
  <section class="public-page">
    <div class="page-heading">
      <p class="eyebrow">SELECTED WORK</p>
      <h1>项目案例</h1>
      <p>从背景与痛点，到解决方案与落地成果。</p>
    </div>
    <div v-if="items.length" class="public-card-grid">
      <CaseCard v-for="item in items" :key="item.slug" :item="item" />
    </div>
    <ContentState
      v-if="loading"
      state="loading"
      title="正在加载案例"
      description="请稍候。"
    /><ContentState
      v-else-if="error"
      state="error"
      title="案例暂时无法加载"
      description="请检查网络后重试。"
      @retry="load(items.length > 0)"
    /><ContentState
      v-else-if="!items.length"
      state="empty"
      title="项目案例正在整理中"
      description="经过整理的项目实践将在这里展示。"
    />
    <div v-if="hasMore && !error" class="load-more">
      <button
        class="public-button secondary"
        :disabled="loading"
        @click="load(true)"
      >
        加载更多案例
      </button>
    </div>
  </section>
</template>
