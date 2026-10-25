<template>
  <div class="public-page public-detail public-case-detail">
    <ContentState
      v-if="loading || error"
      :state="loading ? 'loading' : 'error'"
      :title="loading ? '正在加载项目案例' : '项目案例暂时不可用'"
      :description="loading ? '正在获取案例内容。' : '请稍后再次尝试加载。'"
      @retry="loadCase"
    />
    <article v-else-if="caseStudy">
      <header class="public-detail__intro">
        <p class="public-section-label">{{ caseStudy.scenario }}</p>
        <h1>{{ caseStudy.title }}</h1>
        <p>{{ caseStudy.resultSummary }}</p>
      </header>
      <div class="public-case-detail__body">
        <section><h2>业务痛点</h2><p>{{ caseStudy.painPoints }}</p></section>
        <section><h2>解决方案</h2><p>{{ caseStudy.solution }}</p></section>
        <section>
          <h2>技术实现</h2>
          <p>{{ caseStudy.technicalImplementation }}</p>
          <ul v-if="caseStudy.technologyStack?.length" class="public-tags" aria-label="技术栈"><li v-for="technology in caseStudy.technologyStack" :key="technology">{{ technology }}</li></ul>
        </section>
        <section><h2>成果</h2><p>{{ caseStudy.resultMetrics }}</p></section>
      </div>
      <nav class="public-detail__links" aria-label="继续浏览">
        <RouterLink class="public-text-link" to="/articles">阅读技术文章</RouterLink>
        <RouterLink class="public-text-link" to="/about">了解协作方式与联系渠道</RouterLink>
      </nav>
    </article>
  </div>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue'
  import { useRoute, useRouter } from 'vue-router'
  import { getPublicCase } from '@/api/blog/public'
  import type { PublicCaseDetail } from '@/types/blog'
  import ContentState from '@/components/public/ContentState.vue'

  const route = useRoute()
  const router = useRouter()
  const caseStudy = ref<PublicCaseDetail | null>(null)
  const loading = ref(false)
  const error = ref(false)
  const slug = computed(() => String(route.params.slug ?? ''))

  const loadCase = async () => {
    loading.value = true
    error.value = false
    caseStudy.value = null
    try {
      const response = await getPublicCase(slug.value)
      if (response.code === 7 && response.msg === '内容不存在') {
        await router.replace({ name: 'PublicNotFound' })
        return
      }
      if (response.code !== 0) throw new Error('Public case request failed')
      caseStudy.value = response.data
    } catch {
      error.value = true
    } finally {
      loading.value = false
    }
  }

  watch(slug, () => { void loadCase() }, { immediate: true })
</script>
