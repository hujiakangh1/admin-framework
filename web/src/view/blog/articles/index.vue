<template>
  <div class="gva-table-box">
    <div class="gva-btn-list">
      <el-button type="primary" @click="openCreate">新建文章</el-button>
    </div>
    <el-table v-loading="loading" :data="articles" style="width: 100%">
      <el-table-column label="标题" min-width="160" prop="title" />
      <el-table-column label="Slug" min-width="140" prop="slug" />
      <el-table-column label="状态" width="100">
        <template #default="{ row }">
          <el-tag :type="row.status === 'published' ? 'success' : 'info'">
            {{ row.status === 'published' ? '已发布' : '草稿' }}
          </el-tag>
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
    <ArticleFormDialog v-model="formVisible" :article="selectedArticle" @saved="load" />
    <PublishDialog
      v-model="publishVisible"
      :publish="publishSelected"
      :resource-title="selectedArticle?.title ?? ''"
      :validate-before-publish="validateSelectedArticle"
      resource-type="article"
      @published="load"
    />
  </div>
</template>

<script setup lang="ts">
  import { onMounted, ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import {
    deleteAdminArticle,
    getAdminArticles,
    offlineAdminArticle,
    publishAdminArticle
  } from '@/api/blog/admin'
  import type { AdminArticle, PublishPayload } from '@/types/blog'
  import { getMissingArticleFields } from '../components/articlePublishing'
  import ArticleFormDialog from '../components/ArticleFormDialog.vue'
  import PublishDialog from '../components/PublishDialog.vue'

  defineOptions({ name: 'BlogArticles' })

  const articles = ref<AdminArticle[]>([])
  const loading = ref(false)
  const page = ref(1)
  const pageSize = ref(10)
  const total = ref(0)
  const formVisible = ref(false)
  const publishVisible = ref(false)
  const selectedArticle = ref<AdminArticle>()

  const load = async () => {
    loading.value = true
    try {
      const response = await getAdminArticles({
        page: page.value,
        pageSize: pageSize.value
      })
      if (response.code === 0) {
        const data = response.data
        articles.value = data.list ?? []
        total.value = data.total ?? 0
        page.value = data.page ?? page.value
        pageSize.value = data.pageSize ?? pageSize.value
      }
    } finally {
      loading.value = false
    }
  }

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
    selectedArticle.value = undefined
    formVisible.value = true
  }

  const openEdit = (article: AdminArticle) => {
    selectedArticle.value = article
    formVisible.value = true
  }

  const openPublish = (article: AdminArticle) => {
    selectedArticle.value = article
    publishVisible.value = true
  }

  const validateSelectedArticle = async (): Promise<boolean> => {
    if (!selectedArticle.value) return false
    return getMissingArticleFields(selectedArticle.value).length === 0
  }

  const publishSelected = async (data?: PublishPayload): Promise<boolean> => {
    if (!selectedArticle.value) return false
    const response = await publishAdminArticle(selectedArticle.value.id, data)
    return response.code === 0
  }

  const offline = async (article: AdminArticle) => {
    const response = await offlineAdminArticle(article.id)
    if (response.code === 0) {
      ElMessage.success('文章已下线')
      load()
    }
  }

  const remove = async (article: AdminArticle) => {
    await ElMessageBox.confirm(`确认删除文章《${article.title}》吗？`, '删除确认', {
      type: 'warning'
    })
    const response = await deleteAdminArticle(article.id)
    if (response.code === 0) {
      ElMessage.success('文章已删除')
      if (articles.value.length === 1 && page.value > 1) page.value--
      load()
    }
  }

  onMounted(load)
</script>
