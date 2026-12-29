<script setup lang="ts">
  import { computed, onMounted, ref } from 'vue'
  import { getVisitorLinks, getVisits, getVisitSummary } from '@/api/blog/admin'
  import type { AdminVisit, VisitorLink, VisitSummary } from '@/types/blog'
  import { pageTrail } from '@/utils/visits'
  import VisitorLinks from '../components/VisitorLinks.vue'
  import '@/style/blog-admin.scss'
  defineOptions({ name: 'BlogVisit' })
  const tab = ref<'visits' | 'links'>('visits')
  const summary = ref<VisitSummary>()
  const links = ref<VisitorLink[]>([])
  const visits = ref<AdminVisit[]>([])
  const total = ref(0)
  const page = ref(1)
  const pageSize = ref(10)
  const linkId = ref<number>()
  const loading = ref(false)
  const loadingLinks = ref(false)
  const failed = ref({ summary: false, visits: false, links: false })
  const error = computed(() => {
    const names = [
      failed.value.summary && '访客统计',
      failed.value.visits && '访客记录',
      failed.value.links && '专属链接'
    ].filter(Boolean)
    return names.length ? `${names.join('、')}加载失败，请点击刷新重试。` : ''
  })
  const totals = computed(() => [
    { label: '今日', count: summary.value?.today },
    { label: '近 7 天', count: summary.value?.last7Days },
    { label: '近 30 天', count: summary.value?.last30Days }
  ])
  async function loadSummary() {
    try {
      const response = await getVisitSummary()
      if (response.code !== 0) throw new Error()
      summary.value = response.data
      failed.value.summary = false
    } catch {
      failed.value.summary = true
    }
  }
  async function loadLinks() {
    loadingLinks.value = true
    try {
      const response = await getVisitorLinks()
      if (response.code !== 0) throw new Error()
      links.value = response.data.list ?? []
      failed.value.links = false
    } catch {
      failed.value.links = true
    } finally {
      loadingLinks.value = false
    }
  }
  // Only the latest request may fill the table.
  let generation = 0
  async function loadVisits() {
    const current = ++generation
    loading.value = true
    try {
      const response = await getVisits({
        page: page.value,
        pageSize: pageSize.value,
        linkId: linkId.value || undefined
      })
      if (current !== generation) return
      if (response.code !== 0) throw new Error()
      visits.value = response.data.list ?? []
      total.value = response.data.total
      failed.value.visits = false
    } catch {
      if (current === generation) failed.value.visits = true
    } finally {
      if (current === generation) loading.value = false
    }
  }
  const refresh = () => Promise.all([loadSummary(), loadVisits(), loadLinks()])
  function firstPage() {
    page.value = 1
    return loadVisits()
  }
  function viewLink(id: number) {
    linkId.value = id
    tab.value = 'visits'
    firstPage()
  }
  async function linksChanged() {
    await loadLinks()
    // A deleted link can no longer be chosen in the filter.
    if (linkId.value && !links.value.some((link) => link.id === linkId.value))
      linkId.value = undefined
    await firstPage()
  }
  const dateTime = (value: string) => new Date(value).toLocaleString('zh-CN')
  const time = (value: string) => new Date(value).toLocaleTimeString('zh-CN')
  onMounted(refresh)
</script>
<template>
  <div class="blog-admin">
    <div class="blog-admin-heading">
      <div>
        <h1>访客记录</h1>
        <p>
          访客不用登录，所以只能看到大概地区和设备。你登录过后台的浏览器不计入，自己测试请用无痕窗口。记录保留
          180 天。
        </p>
      </div>
      <a href="/" target="_blank" rel="noopener noreferrer">查看公开站点 ↗</a>
    </div>
    <el-alert v-if="error" :title="error" type="error" :closable="false" />
    <dl class="visit-totals">
      <div v-for="item in totals" :key="item.label" class="visit-total">
        <dt>{{ item.label }}</dt>
        <dd>
          <strong>{{ item.count?.visitors ?? '—' }}</strong><span>人</span
          ><span>{{ item.count?.views ?? '—' }} 次浏览</span>
        </dd>
      </div>
    </dl>
    <section v-if="summary?.popular.length" class="gva-table-box visit-popular">
      <h2>近 30 天热门内容</h2>
      <ol>
        <li v-for="item in summary.popular" :key="item.path">
          <a :href="item.path" target="_blank" rel="noopener noreferrer">{{
            item.title
          }}</a><span>{{ item.views }} 次</span>
        </li>
      </ol>
    </section>
    <div class="gva-table-box">
      <el-tabs v-model="tab" class="visit-tabs">
        <el-tab-pane label="访问记录" name="visits">
          <div class="blog-toolbar">
            <el-select
              v-model="linkId"
              class="visit-filter"
              placeholder="全部访问"
              clearable
              filterable
              aria-label="按专属链接筛选"
              @change="firstPage"
            >
              <el-option
                v-for="item in links"
                :key="item.id"
                :label="item.name"
                :value="item.id"
              />
            </el-select>
            <el-button :loading="loading" @click="refresh">刷新</el-button>
          </div>
          <el-table
            v-loading="loading"
            :data="visits"
            row-key="id"
            :empty-text="
              linkId
                ? '这个链接还没有人打开。'
                : '还没有访客，上线后的访问会显示在这里。'
            "
          >
            <el-table-column type="expand">
              <template #default="{ row }">
                <ol class="visit-pages">
                  <li v-for="(item, index) in row.pages" :key="index">
                    <time>{{ time(item.viewedAt) }}</time>
                    <a
                      :href="item.path"
                      target="_blank"
                      rel="noopener noreferrer"
                      >{{ item.title }}</a
                    >
                  </li>
                </ol>
              </template>
            </el-table-column>
            <el-table-column label="时间" width="170">
              <template #default="{ row }">{{
                dateTime(row.startedAt)
              }}</template>
            </el-table-column>
            <el-table-column label="来自" min-width="150">
              <template #default="{ row }">
                <template v-if="row.linkName">
                  <el-tag>{{ row.linkName }}</el-tag>
                  <div class="visit-muted">{{ row.source }}</div>
                </template>
                <template v-else>{{ row.source }}</template>
              </template>
            </el-table-column>
            <el-table-column label="地区" min-width="140">
              <template #default="{ row }">
                {{ row.region || '未知地区' }}
                <div class="visit-muted">{{ row.ip }}</div>
              </template>
            </el-table-column>
            <el-table-column label="设备" min-width="140">
              <template #default="{ row }"
                >{{ row.device }} / {{ row.browser }}</template
              >
            </el-table-column>
            <el-table-column label="看了什么" min-width="260">
              <template #default="{ row }">{{ pageTrail(row.pages) }}</template>
            </el-table-column>
          </el-table>
          <div class="gva-pagination">
            <el-pagination
              v-model:current-page="page"
              v-model:page-size="pageSize"
              :page-sizes="[10, 30, 50, 100]"
              :total="total"
              layout="total, sizes, prev, pager, next"
              @current-change="loadVisits"
              @size-change="firstPage"
            />
          </div>
        </el-tab-pane>
        <el-tab-pane label="专属链接" name="links">
          <VisitorLinks
            :links="links"
            :loading="loadingLinks"
            @changed="linksChanged"
            @view="viewLink"
          />
        </el-tab-pane>
      </el-tabs>
    </div>
  </div>
</template>
