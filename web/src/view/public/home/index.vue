<script setup lang="ts">
  import { computed, onMounted, ref } from 'vue'
  import { getPublicArticles, getPublicCases } from '@/api/blog/public'
  import { usePublicProfile } from '@/composables/usePublicProfile'
  import type { PublicArticleSummary, PublicCaseSummary } from '@/types/blog'
  import ArticleCard from '@/components/public/ArticleCard.vue'
  import FeaturedCard from '@/components/public/FeaturedCard.vue'
  import CaseCard from '@/components/public/CaseCard.vue'
  import ContactPanel from '@/components/public/ContactPanel.vue'
  import ContentState from '@/components/public/ContentState.vue'
  import CertificationGallery from '@/components/public/CertificationGallery.vue'
  import { featuredCertifications } from '@/utils/certifications'
  import { safeBlogImage } from '@/utils/blogMarkdown'
  import { getUrl } from '@/utils/image'
  const { profile, error: profileError, load: loadProfile } = usePublicProfile()
  const articles = ref<PublicArticleSummary[]>([])
  const cases = ref<PublicCaseSummary[]>([])
  const articleError = ref(false)
  const caseError = ref(false)
  const loading = ref(true)
  const certifications = computed(() =>
    featuredCertifications(profile.value?.certifications)
  )
  const avatar = computed(() => {
    const url = profile.value?.avatarUrl
    return url ? safeBlogImage(getUrl(url) || '') : ''
  })
  const avatarFailed = ref(false)
  const featuredArticles = computed(() => {
    const marked = articles.value.filter((article) => article.featured)
    return (marked.length ? marked : articles.value).slice(0, 3)
  })
  const latestArticles = computed(() => {
    const featured = new Set(featuredArticles.value.map((a) => a.slug))
    const rest = articles.value.filter((a) => !featured.has(a.slug))
    return rest.length ? rest : articles.value
  })
  const date = (value: string | null) =>
    value ? new Date(value).toLocaleDateString('zh-CN') : ''
  async function load() {
    if (!loading.value) loading.value = true
    articleError.value = false
    caseError.value = false
    await Promise.allSettled([
      loadProfile(true),
      getPublicArticles({ page: 1, pageSize: 9 })
        .then((r) => {
          if (r.code !== 0) throw new Error()
          articles.value = (r.data.list ?? []).slice(0, 9)
        })
        .catch(() => {
          articleError.value = true
        }),
      getPublicCases({ page: 1, pageSize: 3, featured: true })
        .then((r) => {
          if (r.code !== 0) throw new Error()
          cases.value = (r.data.list ?? []).slice(0, 3)
        })
        .catch(() => {
          caseError.value = true
        })
    ])
    loading.value = false
  }
  onMounted(load)
</script>
<template>
  <section class="public-hero">
    <img
      v-if="avatar && !avatarFailed"
      class="hero-avatar"
      :src="avatar"
      :alt="profile?.brandName || '头像'"
      @error="avatarFailed = true"
    />
    <p class="hero-role">
      {{ profile?.roleDescription || '金蝶云星空 ERP 工程师' }}
    </p>
    <h1>{{ profile?.heroTitle || '让业务与系统，协同向前。' }}</h1>
    <p class="hero-summary">
      {{
        profile?.heroSummary ||
        '记录 ERP 二次开发、系统集成与流程优化中的工程思考。'
      }}
    </p>
    <ul v-if="profile?.capabilities.length" class="tag-list">
      <li v-for="capability in profile.capabilities" :key="capability">
        {{ capability }}
      </li>
    </ul>
    <p class="hero-links">
      <RouterLink to="/articles">读文章 →</RouterLink
      ><RouterLink to="/cases">看案例 →</RouterLink
      ><RouterLink to="/about">认识我 →</RouterLink>
    </p>
  </section>
  <ContentState
    v-if="profileError"
    state="error"
    title="站点资料暂未加载"
    description="仍可浏览下方文章和案例，或重新获取站点资料。"
    @retry="loadProfile(true)"
  />
  <section class="public-section">
    <h2 class="section-title">精选文章</h2>
    <ContentState
      v-if="loading"
      state="loading"
      title="正在加载技术文章"
      description="稍后即可阅读最新笔记。"
    /><ContentState
      v-else-if="articleError"
      state="error"
      title="文章暂时无法加载"
      description="请稍后重试。"
      @retry="load"
    />
    <template v-else-if="articles.length">
      <div class="featured-grid">
        <FeaturedCard
          v-for="(article, index) in featuredArticles"
          :key="article.slug"
          :to="`/articles/${article.slug}`"
          :title="article.title"
          :description="article.summary"
          :label="date(article.publishedAt)"
          :tone="index"
        />
      </div>
      <h2 class="section-title section-title-spaced">最近更新</h2>
      <div class="post-list">
        <ArticleCard
          v-for="article in latestArticles"
          :key="article.slug"
          :article="article"
        />
      </div>
      <RouterLink to="/articles" class="more-link">全部文章 →</RouterLink>
    </template>
    <ContentState
      v-else
      state="empty"
      title="下一篇工程笔记，正在路上"
      description="技术文章将在发布后出现在这里。"
    />
  </section>
  <section class="public-section">
    <h2 class="section-title">项目案例</h2>
    <ContentState
      v-if="loading"
      state="loading"
      title="正在加载项目案例"
      description="稍后即可阅读项目实践。"
    /><ContentState
      v-else-if="caseError"
      state="error"
      title="案例暂时无法加载"
      description="请稍后重试。"
      @retry="load"
    />
    <template v-else-if="cases.length">
      <div class="post-list">
        <CaseCard v-for="item in cases" :key="item.slug" :item="item" />
      </div>
      <RouterLink to="/cases" class="more-link">全部案例 →</RouterLink>
    </template>
    <ContentState
      v-else
      state="empty"
      title="项目实践，正在整理中"
      description="经过整理的项目案例将在这里发布。"
    />
  </section>
  <section v-if="certifications.length" class="public-section">
    <h2 class="section-title">专业认证</h2>
    <CertificationGallery :items="certifications" />
    <RouterLink to="/certifications" class="more-link">全部认证 →</RouterLink>
  </section>
  <ContactPanel v-if="profile" :channels="profile.contactChannels" />
</template>
