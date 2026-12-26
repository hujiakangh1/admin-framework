<script setup lang="ts">
  import { onMounted, ref } from 'vue'
  import { getApprovalForms } from '@/api/integrationApproval'
  import type { ApprovalForm, ApprovalForms } from '@/types/integrationApproval'
  import { formatDateTime } from '../labels'
  import FormDialog from './FormDialog.vue'
  import '../integration.scss'

  defineOptions({ name: 'IntegrationApprovals' })

  const forms = ref<ApprovalForms>()
  const loading = ref(false)
  const failed = ref(false)
  const dialogOpen = ref(false)
  const editing = ref<ApprovalForm>()

  async function load() {
    loading.value = true
    failed.value = false
    try {
      const response = await getApprovalForms()
      if (response.code === 0) forms.value = response.data
      else failed.value = true
    } catch {
      failed.value = true
    } finally {
      loading.value = false
    }
  }

  function openDialog(row?: ApprovalForm) {
    editing.value = row
    dialogOpen.value = true
  }

  const purposeTitle = (purpose: string) =>
    forms.value?.documents.find((item) => item.purpose === purpose)?.title ??
    purpose

  onMounted(load)
</script>

<template>
  <div class="integration-page">
    <div class="integration-heading">
      <h1>审批表单</h1>
      <p>
        把飞书审批表单的栏位对应到金蝶单据。现在只能配置和试算，还不会自动生成单据。
      </p>
    </div>
    <div class="gva-table-box">
      <div class="integration-toolbar">
        <span class="integration-muted">
          要先在“连接配置”里建好飞书和金蝶的默认连接。
        </span>
        <div class="integration-toolbar__actions">
          <el-button icon="refresh" :loading="loading" @click="load">
            刷新
          </el-button>
          <el-button
            type="primary"
            icon="plus"
            :disabled="!forms"
            @click="openDialog()"
          >
            新建审批表单
          </el-button>
        </div>
      </div>
      <el-alert
        v-if="failed"
        title="审批表单加载失败，请点击刷新重试。"
        type="error"
        :closable="false"
        class="integration-alert"
      />
      <el-table
        v-loading="loading"
        :data="forms?.list ?? []"
        row-key="ID"
        empty-text="暂无审批表单"
      >
        <el-table-column label="表单名称" min-width="180">
          <template #default="{ row }">{{ row.name || '—' }}</template>
        </el-table-column>
        <el-table-column label="用途" min-width="180">
          <template #default="{ row }">{{
            purposeTitle(row.purpose)
          }}</template>
        </el-table-column>
        <el-table-column label="审批定义代码" min-width="300">
          <template #default="{ row }">
            <span class="integration-mono">{{ row.approvalCode }}</span>
          </template>
        </el-table-column>
        <el-table-column label="更新时间" width="170">
          <template #default="{ row }">
            {{ formatDateTime(row.updatedAt) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="90" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openDialog(row)">
              编辑
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>
    <FormDialog
      v-if="forms"
      v-model="dialogOpen"
      :documents="forms.documents"
      :widget-types="forms.widgetTypes"
      :row="editing"
      @saved="load"
    />
  </div>
</template>
