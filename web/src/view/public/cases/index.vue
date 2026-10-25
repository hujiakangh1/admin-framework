<template>
  <div class="public-page">
    <header class="public-list-header">
      <p class="public-section-label">项目案例</p>
      <h1>让系统改造回到真实的业务现场</h1>
      <p>以公开案例呈现业务痛点、方案组织和技术实现之间的关联。</p>
    </header>
    <div v-if="items.length" class="public-list"><CaseCard v-for="caseStudy in items" :key="caseStudy.slug" :case-study="caseStudy" /></div>
    <ContentState
      v-else
      :state="loading ? 'loading' : error ? 'error' : 'empty'"
      :title="loading ? '正在加载项目案例' : error ? '项目案例暂时不可用' : '暂无公开项目案例'"
      :description="loading ? '正在获取案例列表。' : error ? '请稍后再次尝试加载。' : '公开案例发布后会显示在这里。'"
      @retry="loadCases(true)"
    />
    <div v-if="items.length && (hasMore || error)" class="public-load-more">
      <button class="public-button public-button--secondary" type="button" :disabled="loading" @click="loadCases()">
        {{ error ? '重新加载' : loading ? '加载中' : '加载更多' }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { onMounted, ref } from 'vue'
  import { getPublicCases } from '@/api/blog/public'
  import type { PublicCaseSummary } from '@/types/blog'
  import CaseCard from '@/components/public/CaseCard.vue'
  import ContentState from '@/components/public/ContentState.vue'

  const items = ref<PublicCaseSummary[]>([])
  const page = ref(1)
  const hasMore = ref(false)
  const loading = ref(false)
  const error = ref(false)
  const pageSize = 9

  const loadCases = async (reset = false) => {
    if (loading.value) return
    const requestedPage = reset ? 1 : page.value
    loading.value = true
    error.value = false
    try {
      const response = await getPublicCases({ page: requestedPage, pageSize })
      if (response.code !== 0) throw new Error('Public cases request failed')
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

  onMounted(() => { void loadCases(true) })
</script>
