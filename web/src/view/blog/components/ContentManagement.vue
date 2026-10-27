<script setup lang="ts">
  import { computed, onMounted, ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import * as api from '@/api/blog/admin'
  import type {
    AdminArticle,
    AdminCaseStudy,
    PublicationStatus
  } from '@/types/blog'
  import type { ApiResponse } from '@/types/api'
  import { casePayload } from './editor'
  import ArticleFormDialog from './ArticleFormDialog.vue'
  import CaseFormDialog from './CaseFormDialog.vue'
  import PublishDialog from './PublishDialog.vue'
  import '@/style/blog-admin.scss'
  const props = defineProps<{ kind: 'article' | 'case' }>()
  const isArticle = computed(() => props.kind === 'article')
  const title = computed(() => (isArticle.value ? '文章管理' : '案例管理'))
  const rows = ref<Array<AdminArticle | AdminCaseStudy>>([])
  const page = ref(1)
  const pageSize = ref(10)
  const total = ref(0)
  const status = ref<PublicationStatus | ''>('')
  const loading = ref(false)
  const busy = ref(false)
  const error = ref(false)
  const editOpen = ref(false)
  const publishOpen = ref(false)
  const selectedArticle = ref<AdminArticle>()
  const selectedCase = ref<AdminCaseStudy>()
  const selected = ref<AdminArticle | AdminCaseStudy>()
  async function load() {
    loading.value = true
    error.value = false
    try {
      const response = isArticle.value
        ? await api.getAdminArticles({
            page: page.value,
            pageSize: pageSize.value,
            status: status.value
          })
        : await api.getAdminCases({
            page: page.value,
            pageSize: pageSize.value,
            status: status.value
          })
      if (response.code !== 0) throw new Error()
      rows.value = response.data.list ?? []
      total.value = response.data.total
      if (!rows.value.length && page.value > 1 && total.value > 0) {
        page.value--
        await load()
      }
    } catch {
      error.value = true
    } finally {
      loading.value = false
    }
  }
  async function edit(row?: AdminArticle | AdminCaseStudy) {
    if (busy.value) return
    if (!row) {
      selectedArticle.value = undefined
      selectedCase.value = undefined
      editOpen.value = true
      return
    }
    busy.value = true
    try {
      if (isArticle.value) {
        const r = await api.getAdminArticle(row.id)
        if (r.code !== 0) return
        selectedArticle.value = r.data
      } else {
        const r = await api.getAdminCase(row.id)
        if (r.code !== 0) return
        selectedCase.value = r.data
      }
      editOpen.value = true
    } catch {
      ElMessage.error('内容加载失败，请重试')
    } finally {
      busy.value = false
    }
  }
  async function action(run: () => Promise<ApiResponse>, message: string) {
    if (busy.value) return
    busy.value = true
    try {
      const r = await run()
      if (r.code === 0) {
        ElMessage.success(message)
        await load()
      }
    } catch {
      ElMessage.error('操作失败，请重试')
    } finally {
      busy.value = false
    }
  }
  async function remove(row: AdminArticle | AdminCaseStudy) {
    try {
      await ElMessageBox.confirm(
        `删除「${row.title || row.slug}」后，该内容不再公开。是否继续？`,
        '删除内容',
        { type: 'warning' }
      )
    } catch {
      return
    }
    await action(
      () =>
        isArticle.value ? api.deleteArticle(row.id) : api.deleteCase(row.id),
      '已删除'
    )
  }
  async function offline(row: AdminArticle | AdminCaseStudy) {
    try {
      await ElMessageBox.confirm(
        `下线「${row.title || row.slug}」后，访客将无法查看。内容会保留为草稿。`,
        '下线内容',
        { type: 'warning' }
      )
    } catch {
      return
    }
    await action(
      () =>
        isArticle.value ? api.offlineArticle(row.id) : api.offlineCase(row.id),
      '已下线'
    )
  }
  const saveOrder = (row: AdminCaseStudy) =>
    action(() => api.updateCase(row.id, casePayload(row)), '排序已保存')
  const date = (value: string | null) =>
    value ? new Date(value).toLocaleString('zh-CN') : '—'
  function resetPage() {
    page.value = 1
    void load()
  }
  function preparePublish(row: AdminArticle | AdminCaseStudy) {
    selected.value = row
    publishOpen.value = true
  }
  onMounted(load)
</script>
<template>
  <div class="blog-admin">
    <div class="blog-admin-heading">
      <div>
        <h1>{{ title }}</h1>
        <p>
          {{
            isArticle
              ? '维护技术文章，使用 Markdown 记录工程实践。'
              : '维护项目案例、展示顺序及首页精选。'
          }}
        </p>
      </div>
      <a href="/" target="_blank" rel="noopener noreferrer">查看公开网站 ↗</a>
    </div>
    <div class="gva-table-box">
      <div class="blog-toolbar">
        <el-button type="primary" :disabled="busy" @click="edit()">{{
          isArticle ? '新建文章' : '新建案例'
        }}</el-button
        ><el-select
          v-model="status"
          placeholder="全部状态"
          style="width: 150px"
          @change="resetPage"
          ><el-option label="全部状态" value="" /><el-option
            label="草稿"
            value="draft" /><el-option
            label="已发布"
            value="published" /></el-select
        ><el-button :loading="loading" @click="load">刷新</el-button>
      </div>
      <el-alert
        v-if="error"
        title="内容加载失败，请点击刷新重试。"
        type="error"
        :closable="false"
      /><el-table
        v-loading="loading"
        :data="rows"
        row-key="id"
        empty-text="还没有内容，可以创建第一篇草稿。"
        ><el-table-column
          prop="title"
          label="标题"
          min-width="170"
          show-overflow-tooltip
        /><el-table-column
          prop="slug"
          label="Slug"
          min-width="160"
          show-overflow-tooltip
        /><el-table-column label="状态" width="90"
          ><template #default="{ row }"
            ><el-tag :type="row.status === 'published' ? 'success' : 'info'">{{
              row.status === 'published' ? '已发布' : '草稿'
            }}</el-tag></template
          ></el-table-column
        ><el-table-column label="精选" width="70"
          ><template #default="{ row }">{{
            row.featured ? '是' : '否'
          }}</template></el-table-column
        ><el-table-column v-if="!isArticle" label="排序" width="190"
          ><template #default="{ row }"
            ><el-input-number
              v-model="row.sortOrder"
              size="small"
              :min="-100000"
              :max="100000"
              style="width: 105px"
            /><el-button
              link
              type="primary"
              :disabled="busy"
              @click="saveOrder(row)"
              >保存</el-button
            ></template
          ></el-table-column
        ><el-table-column label="发布时间" min-width="170"
          ><template #default="{ row }">{{
            date(row.publishedAt)
          }}</template></el-table-column
        ><el-table-column label="更新时间" min-width="170"
          ><template #default="{ row }">{{
            date(row.updatedAt)
          }}</template></el-table-column
        ><el-table-column label="操作" width="240" fixed="right"
          ><template #default="{ row }"
            ><el-button link type="primary" :disabled="busy" @click="edit(row)"
              >编辑 / 预览</el-button
            ><el-button
              v-if="row.status === 'draft'"
              link
              type="success"
              :disabled="busy"
              @click="preparePublish(row)"
              >发布</el-button
            ><el-button
              v-else
              link
              type="warning"
              :disabled="busy"
              @click="offline(row)"
              >下线</el-button
            ><el-button link type="danger" :disabled="busy" @click="remove(row)"
              >删除</el-button
            ></template
          ></el-table-column
        ></el-table
      >
      <div class="gva-pagination">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :page-sizes="[10, 30, 50, 100]"
          :total="total"
          layout="total, sizes, prev, pager, next"
          @current-change="load"
          @size-change="resetPage"
        />
      </div>
    </div>
    <ArticleFormDialog
      v-if="isArticle"
      v-model="editOpen"
      :article="selectedArticle"
      @saved="load"
    /><CaseFormDialog
      v-else
      v-model="editOpen"
      :item="selectedCase"
      @saved="load"
    /><PublishDialog
      v-model="publishOpen"
      :kind="kind"
      :item="selected"
      @published="load"
    />
  </div>
</template>
