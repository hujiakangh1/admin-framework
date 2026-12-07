<script setup lang="ts">
  import { watch } from 'vue'
  import { getPublicCase } from '@/api/blog/public'
  import { usePublicDetail } from '@/composables/usePublicContent'
  import ContentState from '@/components/public/ContentState.vue'
  import PublicNotFound from '@/view/public/not-found.vue'
  const { item, loading, error, missing, load } = usePublicDetail(getPublicCase)
  watch(item, (value) => {
    if (value) document.title = `${value.title} · 项目案例`
  })
</script>
<template>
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
    @retry="load"
  /><PublicNotFound v-else-if="missing" embedded />
  <article v-else-if="item" class="public-detail case-detail">
    <RouterLink to="/cases" class="text-link">← 全部案例</RouterLink>
    <header class="detail-heading">
      <h1>{{ item.title }}</h1>
      <p class="detail-meta">
        <span>项目案例</span
        ><span v-if="item.scenario">{{ item.scenario }}</span>
      </p>
      <p class="detail-summary">{{ item.resultSummary }}</p>
      <div class="tag-list">
        <span v-for="technology in item.technologyStack" :key="technology">{{
          technology
        }}</span>
      </div>
    </header>
    <section
      v-for="(section, index) in [
        { title: '背景与痛点', text: item.painPoints },
        { title: '解决方案', text: item.solution },
        { title: '技术实现', text: item.technicalImplementation },
        { title: '成果', text: item.resultMetrics }
      ]"
      :key="section.title"
      class="case-section"
    >
      <span class="case-index">0{{ index + 1 }}</span>
      <div>
        <h2>{{ section.title }}</h2>
        <p class="preserve-lines">{{ section.text || '暂无补充说明。' }}</p>
      </div>
    </section>
    <div class="detail-links">
      <RouterLink to="/articles">阅读相关工程笔记 ↗</RouterLink
      ><RouterLink to="/about">讨论项目合作 ↗</RouterLink>
    </div>
  </article>
</template>
