<template>
  <div class="gva-table-box">
    <div class="gva-btn-list">
      <el-button type="primary" @click="openCreate">新建案例</el-button>
    </div>
    <el-table v-loading="loading" :data="caseStudies" style="width: 100%">
      <el-table-column label="标题" min-width="160" prop="title" />
      <el-table-column label="Slug" min-width="140" prop="slug" />
      <el-table-column label="状态" width="100">
        <template #default="{ row }">
          <el-tag :type="row.status === 'published' ? 'success' : 'info'">
            {{ row.status === 'published' ? '已发布' : '草稿' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="排序" width="150">
        <template #default="{ row }">
          <el-input-number v-model="row.sortOrder" :min="0" size="small" />
          <el-button link type="primary" @click="saveSortOrder(row)">
            保存
          </el-button>
        </template>
      </el-table-column>
      <el-table-column label="精选" width="80">
        <template #default="{ row }">
          {{ row.featured ? '是' : '否' }}
        </template>
      </el-table-column>
      <el-table-column label="发布时间" min-width="170" prop="publishedAt" />
      <el-table-column label="更新时间" min-width="170" prop="updatedAt" />
      <el-table-column align="right" label="操作" min-width="220">
        <template #default="{ row }">
          <el-button link type="primary" @click="openEdit(row)">编辑</el-button>
          <el-button
            v-if="row.status === 'draft'"
            link
            type="success"
            @click="openPublish(row)"
          >
            发布
          </el-button>
          <el-button v-else link type="warning" @click="offline(row)">
            下线
          </el-button>
          <el-button link type="danger" @click="remove(row)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>
    <div class="gva-pagination">
      <el-pagination
        :current-page="page"
        :page-size="pageSize"
        :page-sizes="[10, 30, 50, 100]"
        :total="total"
        layout="total, sizes, prev, pager, next, jumper"
        @current-change="changePage"
        @size-change="changePageSize"
      />
    </div>
    <CaseFormDialog v-model="formVisible" :case-study="selectedCase" @saved="load" />
    <PublishDialog
      v-model="publishVisible"
      :publish="publishSelected"
      :resource-title="selectedCase?.title ?? ''"
      :validate-before-publish="validateSelectedCase"
      resource-type="case"
      @published="load"
    />
  </div>
</template>

<script setup lang="ts">
  import { onMounted, ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import {
    deleteAdminCase,
    getAdminCases,
    offlineAdminCase,
    publishAdminCase,
    updateAdminCase
  } from '@/api/blog/admin'
  import type { AdminCaseStudy, PublishPayload, SaveCaseStudyPayload } from '@/types/blog'
  import { getMissingCaseFields } from '../components/articlePublishing'
  import CaseFormDialog from '../components/CaseFormDialog.vue'
  import PublishDialog from '../components/PublishDialog.vue'

  defineOptions({ name: 'BlogCases' })

  const caseStudies = ref<AdminCaseStudy[]>([])
  const loading = ref(false)
  const page = ref(1)
  const pageSize = ref(10)
  const total = ref(0)
  const formVisible = ref(false)
  const publishVisible = ref(false)
  const selectedCase = ref<AdminCaseStudy>()

  const load = async () => {
    loading.value = true
    try {
      const response = await getAdminCases({
        page: page.value,
        pageSize: pageSize.value
      })
      if (response.code === 0) {
        const data = response.data
        caseStudies.value = data.list ?? []
        total.value = data.total ?? 0
        page.value = data.page ?? page.value
        pageSize.value = data.pageSize ?? pageSize.value
      }
    } finally {
      loading.value = false
    }
  }

  const toSavePayload = (caseStudy: AdminCaseStudy): SaveCaseStudyPayload => ({
    title: caseStudy.title,
    slug: caseStudy.slug,
    scenario: caseStudy.scenario,
    resultSummary: caseStudy.resultSummary,
    painPoints: caseStudy.painPoints,
    solution: caseStudy.solution,
    technicalImplementation: caseStudy.technicalImplementation,
    resultMetrics: caseStudy.resultMetrics,
    technologyStack: caseStudy.technologyStack,
    coverImageUrl: caseStudy.coverImageUrl,
    sortOrder: caseStudy.sortOrder,
    featured: caseStudy.featured
  })

  const changePage = (value: number) => {
    page.value = value
    load()
  }

  const changePageSize = (value: number) => {
    pageSize.value = value
    page.value = 1
    load()
  }

  const openCreate = () => {
    selectedCase.value = undefined
    formVisible.value = true
  }

  const openEdit = (caseStudy: AdminCaseStudy) => {
    selectedCase.value = caseStudy
    formVisible.value = true
  }

  const saveSortOrder = async (caseStudy: AdminCaseStudy) => {
    const response = await updateAdminCase(caseStudy.id, toSavePayload(caseStudy))
    if (response.code === 0) {
      ElMessage.success('排序已保存')
      load()
    }
  }

  const openPublish = (caseStudy: AdminCaseStudy) => {
    selectedCase.value = caseStudy
    publishVisible.value = true
  }

  const validateSelectedCase = async (): Promise<boolean> => {
    if (!selectedCase.value) return false
    return getMissingCaseFields(selectedCase.value).length === 0
  }

  const publishSelected = async (data?: PublishPayload): Promise<boolean> => {
    if (!selectedCase.value) return false
    const response = await publishAdminCase(selectedCase.value.id, data)
    return response.code === 0
  }

  const offline = async (caseStudy: AdminCaseStudy) => {
    const response = await offlineAdminCase(caseStudy.id)
    if (response.code === 0) {
      ElMessage.success('案例已下线')
      load()
    }
  }

  const remove = async (caseStudy: AdminCaseStudy) => {
    await ElMessageBox.confirm(`确认删除案例《${caseStudy.title}》吗？`, '删除确认', {
      type: 'warning'
    })
    const response = await deleteAdminCase(caseStudy.id)
    if (response.code === 0) {
      ElMessage.success('案例已删除')
      if (caseStudies.value.length === 1 && page.value > 1) page.value--
      load()
    }
  }

  onMounted(load)
</script>
