<template>
  <div class="public-page">
    <section v-if="profile" class="public-hero" aria-labelledby="hero-title">
      <div>
        <p class="public-hero__role">{{ profile.roleDescription }}</p>
        <h1 id="hero-title">{{ profile.heroTitle || profile.brandName }}</h1>
        <p class="public-hero__summary">{{ profile.heroSummary }}</p>
        <div class="public-hero__actions">
          <RouterLink class="public-button public-button--primary" to="/cases">查看项目案例</RouterLink>
          <RouterLink class="public-button public-button--light" to="/articles">阅读技术文章</RouterLink>
        </div>
      </div>
      <div class="public-hero__system" aria-label="解决方案系统">
        <span>业务梳理</span>
        <span>方案设计</span>
        <span>实现交付</span>
        <span>长期演进</span>
      </div>
    </section>
    <ContentState
      v-else-if="profileLoading || profileError"
      :state="profileLoading ? 'loading' : 'error'"
      :title="profileLoading ? '正在准备公开资料' : '公开资料暂时不可用'"
      :description="profileLoading ? '正在加载页面所需的站点资料。' : '请稍后再次尝试加载。'"
      @retry="loadProfile(true)"
    />

    <section v-if="profile?.capabilities?.length" class="public-section" aria-labelledby="capabilities-title">
      <div class="public-section__heading">
        <div><p class="public-section-label">工作范围</p><h2 id="capabilities-title">围绕业务运行，组织可落地的系统能力</h2></div>
      </div>
      <div class="public-capabilities"><div v-for="capability in profile.capabilities.slice(0, 4)" :key="capability" class="public-capability">{{ capability }}</div></div>
    </section>

    <section class="public-section" aria-labelledby="cases-title">
      <div class="public-section__heading">
        <div><p class="public-section-label">项目案例</p><h2 id="cases-title">从业务场景到可验证的实施路径</h2></div>
        <RouterLink class="public-text-link" to="/cases">全部案例</RouterLink>
      </div>
      <div v-if="caseItems.length" class="public-entry-grid"><CaseCard v-for="caseStudy in caseItems" :key="caseStudy.slug" :case-study="caseStudy" /></div>
      <ContentState
        v-else
        :state="caseLoading ? 'loading' : caseError ? 'error' : 'empty'"
        :title="caseLoading ? '正在加载项目案例' : caseError ? '项目案例暂时不可用' : '暂无公开项目案例'"
        :description="caseLoading ? '正在获取精选案例。' : caseError ? '请稍后再次尝试加载。' : '后续公开案例会显示在这里。'"
        @retry="loadCases"
      />
    </section>

    <section class="public-section" aria-labelledby="articles-title">
      <div class="public-section__heading">
        <div><p class="public-section-label">技术文章</p><h2 id="articles-title">记录工程判断、技术实现与协作方法</h2></div>
        <RouterLink class="public-text-link" to="/articles">全部文章</RouterLink>
      </div>
      <div v-if="articleItems.length" class="public-entry-grid"><ArticleCard v-for="article in articleItems" :key="article.slug" :article="article" /></div>
      <ContentState
        v-else
        :state="articleLoading ? 'loading' : articleError ? 'error' : 'empty'"
        :title="articleLoading ? '正在加载技术文章' : articleError ? '技术文章暂时不可用' : '暂无公开技术文章'"
        :description="articleLoading ? '正在获取最新文章。' : articleError ? '请稍后再次尝试加载。' : '后续公开文章会显示在这里。'"
        @retry="loadArticles"
      />
    </section>

    <ContactPanel v-if="profile" :channels="profile.contactChannels" />
  </div>
</template>

<script setup lang="ts">
  import { onMounted, ref } from 'vue'
  import { getPublicArticles, getPublicCases } from '@/api/blog/public'
  import type { PublicArticleSummary, PublicCaseSummary } from '@/types/blog'
  import ArticleCard from '@/components/public/ArticleCard.vue'
  import CaseCard from '@/components/public/CaseCard.vue'
  import ContactPanel from '@/components/public/ContactPanel.vue'
  import ContentState from '@/components/public/ContentState.vue'
  import { usePublicProfile } from '@/composables/usePublicProfile'

  const { profile, loading: profileLoading, error: profileError, load: loadProfile } = usePublicProfile()
  const caseItems = ref<PublicCaseSummary[]>([])
  const articleItems = ref<PublicArticleSummary[]>([])
  const caseLoading = ref(true)
  const articleLoading = ref(true)
  const caseError = ref(false)
  const articleError = ref(false)

  const loadCases = async () => {
    caseLoading.value = true
    caseError.value = false
    try {
      const response = await getPublicCases({ page: 1, pageSize: 3, featured: true })
      if (response.code !== 0) throw new Error('Public cases request failed')
      caseItems.value = (response.data.list ?? []).slice(0, 3)
    } catch {
      caseError.value = true
    } finally {
      caseLoading.value = false
    }
  }

  const loadArticles = async () => {
    articleLoading.value = true
    articleError.value = false
    try {
      const response = await getPublicArticles({ page: 1, pageSize: 6 })
      if (response.code !== 0) throw new Error('Public articles request failed')
      articleItems.value = (response.data.list ?? []).slice(0, 6)
    } catch {
      articleError.value = true
    } finally {
      articleLoading.value = false
    }
  }

  onMounted(() => {
    void Promise.allSettled([loadProfile(), loadCases(), loadArticles()])
  })
</script>
