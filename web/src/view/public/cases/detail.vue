<script setup lang="ts">
  import { watch } from 'vue'
  import { getPublicCase } from '@/api/blog/public'
  import { usePageDescription } from '@/composables/usePageDescription'
  import { usePublicDetail } from '@/composables/usePublicContent'
  import BackLink from '@/components/public/BackLink.vue'
  import ContentState from '@/components/public/ContentState.vue'
  import MarkdownArticle from '@/components/public/MarkdownArticle.vue'
  import PublicNotFound from '@/view/public/not-found.vue'
  defineOptions({ name: 'PublicCaseDetail' })
  const { item, loading, error, missing, load } = usePublicDetail(getPublicCase)
  usePageDescription(() => item.value?.resultSummary || item.value?.scenario)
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
    <BackLink to="/cases">← 返回项目案例</BackLink>
    <header class="detail-heading">
      <p class="eyebrow">CASE STUDY / {{ item.scenario }}</p>
      <h1>{{ item.title }}</h1>
      <p>{{ item.resultSummary }}</p>
      <p v-if="item.myRole" class="case-role">
        <strong>我的角色：</strong>{{ item.myRole }}
      </p>
      <div class="technology-stack">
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
      <p class="eyebrow">0{{ index + 1 }}</p>
      <div>
        <h2>{{ section.title }}</h2>
        <MarkdownArticle v-if="section.text" :markdown="section.text" breaks />
        <p v-else class="preserve-lines">暂无补充说明。</p>
      </div>
    </section>
    <div class="detail-links">
      <RouterLink to="/articles">阅读相关工程笔记 ↗</RouterLink
      ><RouterLink to="/about">了解我的经历 ↗</RouterLink>
    </div>
  </article>
</template>
