<template>
  <div>
    <dl class="grid grid-cols-2 gap-px overflow-hidden rounded-lg sm:grid-cols-4 gva-stat-grid">
      <div v-for="stat in stats" :key="stat.label" class="gva-stat">
        <dt class="text-xs text-[var(--gva-muted)]">{{ stat.label }}</dt>
        <dd class="m-0 mt-1.5 flex items-baseline gap-1.5">
          <span class="gva-stat-value">{{ loading ? '…' : formatCount(stat.value) }}</span>
          <span class="text-xs text-[var(--gva-muted)]">{{ stat.unit }}</span>
        </dd>
        <p v-if="stat.note" class="m-0 mt-1 text-xs text-[var(--gva-muted)]">
          {{ loading ? '' : stat.note }}
        </p>
      </div>
    </dl>
    <p v-if="failed" class="m-0 mt-3 text-xs text-[var(--el-color-danger)]">
      内容统计读取失败，请稍后刷新，或到“文章管理”页面查看。
    </p>
    <div class="mt-4 flex flex-wrap gap-2">
      <el-button v-if="has('blogArticle')" type="primary" @click="go('blogArticle')">
        管理文章
      </el-button>
      <el-button v-if="has('blogCase')" @click="go('blogCase')">管理案例</el-button>
      <el-button v-if="has('blogProfile')" @click="go('blogProfile')">编辑站点资料</el-button>
      <el-button link type="primary" @click="openSite">打开公开站点</el-button>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue'
  import { useRouter } from 'vue-router'
  import { request } from '@/utils/request'
  import { useRouterStore } from '@/pinia/modules/router'
  import type { ApiResponse } from '@/types/api'
  import type { AdminSiteProfile, PageResult, PublicationStatus } from '@/types/blog'

  const router = useRouter()
  const routerStore = useRouterStore()
  const has = (name: string) => Boolean(routerStore.routeMap[name])

  const loading = ref(true)
  const failed = ref(false)
  const counts = reactive({
    articlePublished: null as number | null,
    articleDraft: null as number | null,
    casePublished: null as number | null,
    caseDraft: null as number | null,
    certifications: null as number | null
  })

  const formatCount = (value: number | null) => (value === null ? '—' : value)

  const stats = computed(() => [
    {
      label: '已发布文章',
      value: counts.articlePublished,
      unit: '篇',
      note: counts.articleDraft ? `另有 ${counts.articleDraft} 篇草稿` : '暂无草稿'
    },
    {
      label: '已发布案例',
      value: counts.casePublished,
      unit: '个',
      note: counts.caseDraft ? `另有 ${counts.caseDraft} 个草稿` : '暂无草稿'
    },
    {
      label: '认证资质',
      value: counts.certifications,
      unit: '项',
      note: ''
    },
    {
      label: '待处理草稿',
      value:
        counts.articleDraft === null && counts.caseDraft === null
          ? null
          : (counts.articleDraft || 0) + (counts.caseDraft || 0),
      unit: '份',
      note: ''
    }
  ])

  // 只取 total，避免拉取正文；不显示全局 loading，避免遮挡工作台
  const total = async (url: string, status: PublicationStatus) => {
    const res = await request<ApiResponse<PageResult<unknown>>>({
      url,
      method: 'get',
      params: { page: 1, pageSize: 1, status },
      donNotShowLoading: true
    })
    if (res.code !== 0) throw new Error(res.msg)
    return res.data.total
  }

  const load = async () => {
    const jobs: Promise<void>[] = []
    if (has('blogArticle')) {
      jobs.push(total('/blog/articles', 'published').then((v) => void (counts.articlePublished = v)))
      jobs.push(total('/blog/articles', 'draft').then((v) => void (counts.articleDraft = v)))
    }
    if (has('blogCase')) {
      jobs.push(total('/blog/cases', 'published').then((v) => void (counts.casePublished = v)))
      jobs.push(total('/blog/cases', 'draft').then((v) => void (counts.caseDraft = v)))
    }
    if (has('blogProfile')) {
      jobs.push(
        request<ApiResponse<AdminSiteProfile>>({
          url: '/blog/site-profile',
          method: 'get',
          donNotShowLoading: true
        }).then((res) => {
          if (res.code !== 0) throw new Error(res.msg)
          counts.certifications = res.data.certifications?.length ?? 0
        })
      )
    }
    const results = await Promise.allSettled(jobs)
    failed.value = results.some((item) => item.status === 'rejected')
    loading.value = false
  }

  const go = (name: string) => router.push({ name })
  const openSite = () => window.open('/', '_blank', 'noopener')

  onMounted(load)
</script>

<style scoped lang="scss">
  .gva-stat-grid {
    background: var(--gva-line);
    border: 1px solid var(--gva-line);
  }
  .gva-stat {
    padding: 14px 16px;
    background: var(--gva-surface);
  }
  .gva-stat-value {
    font-size: 26px;
    font-weight: 600;
    line-height: 1.1;
    color: var(--gva-ink);
    font-variant-numeric: tabular-nums;
  }
</style>
