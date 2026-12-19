<script setup lang="ts">
  import { computed, onMounted, ref } from 'vue'
  import {
    getPublicArticles,
    getPublicCases,
    getPublicProjects
  } from '@/api/blog/public'
  import { usePublicProfile } from '@/composables/usePublicProfile'
  import type {
    PublicArticleSummary,
    PublicCaseSummary,
    PublicGitHubProject
  } from '@/types/blog'
  import ArticleCard from '@/components/public/ArticleCard.vue'
  import CaseCard from '@/components/public/CaseCard.vue'
  import ContactPanel from '@/components/public/ContactPanel.vue'
  import ContentState from '@/components/public/ContentState.vue'
  import CertificationGallery from '@/components/public/CertificationGallery.vue'
  import ProjectGallery from '@/components/public/ProjectGallery.vue'
  import { featuredCertifications } from '@/utils/certifications'
  const { profile, error: profileError, load: loadProfile } = usePublicProfile()
  const articles = ref<PublicArticleSummary[]>([])
  const cases = ref<PublicCaseSummary[]>([])
  const projects = ref<PublicGitHubProject[]>([])
  const articleError = ref(false)
  const caseError = ref(false)
  const loading = ref(true)
  const certifications = computed(() =>
    featuredCertifications(profile.value?.certifications)
  )
  async function load() {
    if (!loading.value) loading.value = true
    articleError.value = false
    caseError.value = false
    await Promise.allSettled([
      loadProfile(true),
      getPublicArticles({ page: 1, pageSize: 6 })
        .then((r) => {
          if (r.code !== 0) throw new Error()
          articles.value = (r.data.list ?? []).slice(0, 6)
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
        }),
      // The projects section is optional: it hides on failure or no data.
      getPublicProjects({ page: 1, pageSize: 3, featured: true })
        .then((r) => {
          projects.value = r.code === 0 ? (r.data.list ?? []).slice(0, 3) : []
        })
        .catch(() => {
          projects.value = []
        })
    ])
    loading.value = false
  }
  onMounted(load)
</script>
<template>
  <section class="public-hero">
    <div class="hero-copy">
      <p class="eyebrow">
        <span class="blue-dot" />
        {{ profile?.roleDescription || '金蝶云星空 ERP 工程师' }}
      </p>
      <h1>{{ profile?.heroTitle || '让业务与系统，协同向前。' }}</h1>
      <p class="hero-summary">
        {{
          profile?.heroSummary ||
          '记录 ERP 二次开发、系统集成与流程优化中的工程思考。'
        }}
      </p>
      <div class="public-actions">
        <RouterLink to="/cases" class="public-button"
          >看我做过的项目 <span aria-hidden="true">↗</span></RouterLink
        ><RouterLink to="/articles" class="public-button secondary"
          >技术文章</RouterLink
        >
      </div>
      <p class="hero-note">二次开发 · 系统集成 · 全栈交付</p>
    </div>
    <div class="hero-diagram" aria-hidden="true">
      <div class="diagram-top">
        <span>SYSTEMS, CONNECTED.</span><span>01 — 04</span>
      </div>
      <div class="diagram-core">
        业务<br /><strong>ERP</strong><small>连接 · 协同 · 交付</small>
      </div>
      <div class="diagram-chip chip-one">BOS 二次开发 <span>↗</span></div>
      <div class="diagram-chip chip-two">系统集成 <span>↗</span></div>
      <div class="diagram-chip chip-three">流程优化 <span>↗</span></div>
      <div class="diagram-bottom">
        FROM BUSINESS TO ENGINEERING <span>＋</span>
      </div>
    </div>
  </section>
  <ContentState
    v-if="profileError"
    state="error"
    title="站点资料暂未加载"
    description="仍可浏览下方文章和案例，或重新获取站点资料。"
    @retry="loadProfile(true)"
  />
  <section v-if="profile?.capabilities.length" class="public-section">
    <div class="section-heading">
      <div>
        <p class="eyebrow">WHAT I DO</p>
        <h2>我能负责的工作。</h2>
      </div>
      <span class="section-note">技术能力 / CAPABILITIES</span>
    </div>
    <div class="capability-grid">
      <article
        v-for="(capability, index) in profile.capabilities.slice(0, 4)"
        :key="capability"
      >
        <span class="capability-number">0{{ index + 1 }}</span>
        <h3>{{ capability }}</h3>
        <span aria-hidden="true">↗</span>
      </article>
    </div>
  </section>
  <section v-if="certifications.length" class="public-section">
    <div class="section-heading">
      <div>
        <p class="eyebrow">PROFESSIONAL CERTIFICATIONS</p>
        <h2>专业认证</h2>
      </div>
      <RouterLink to="/certifications" class="text-link"
        >查看全部认证 ↗</RouterLink
      >
    </div>
    <CertificationGallery :items="certifications" />
  </section>
  <section v-if="projects.length" class="public-section">
    <div class="section-heading">
      <div>
        <p class="eyebrow">OPEN SOURCE</p>
        <h2>开源项目</h2>
      </div>
      <RouterLink to="/projects" class="text-link">查看全部项目 ↗</RouterLink>
    </div>
    <ProjectGallery :items="projects" />
  </section>
  <section class="public-section">
    <div class="section-heading">
      <div>
        <p class="eyebrow">SELECTED WORK</p>
        <h2>代表项目</h2>
        <p>每个项目写清：我负责什么、解决了什么问题、带来了什么结果。</p>
      </div>
      <RouterLink to="/cases" class="text-link">查看全部案例 ↗</RouterLink>
    </div>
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
    <div v-else-if="cases.length" class="public-card-grid">
      <CaseCard v-for="item in cases" :key="item.slug" :item="item" />
    </div>
    <ContentState
      v-else
      state="empty"
      title="项目实践，正在整理中"
      description="经过整理的项目案例将在这里发布。"
    />
  </section>
  <section class="public-section">
    <div class="section-heading">
      <div>
        <p class="eyebrow">ENGINEERING NOTES</p>
        <h2>把经验，写成可复用的答案。</h2>
      </div>
      <RouterLink to="/articles" class="text-link">阅读全部文章 ↗</RouterLink>
    </div>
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
    <div v-else-if="articles.length" class="public-card-grid">
      <ArticleCard
        v-for="article in articles"
        :key="article.slug"
        :article="article"
      />
    </div>
    <ContentState
      v-else
      state="empty"
      title="下一篇工程笔记，正在路上"
      description="技术文章将在发布后出现在这里。"
    />
  </section>
  <ContactPanel v-if="profile" :channels="profile.contactChannels" />
</template>
