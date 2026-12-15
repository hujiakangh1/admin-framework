<script setup lang="ts">
  import { ref, watch } from 'vue'
  import { getSyncRecord } from '@/api/integration'
  import type { SyncRecord } from '@/types/integration'
  import {
    errorCodeLabel,
    formatDateTime,
    syncStatusTag,
    syncTypeLabel,
    systemLabel
  } from '../labels'

  const props = defineProps<{ recordId?: number; retrying: boolean }>()
  const open = defineModel<boolean>({ required: true })
  const emit = defineEmits<{ retry: [record: SyncRecord] }>()

  const record = ref<SyncRecord>()
  const loading = ref(false)
  const failed = ref(false)

  async function load() {
    if (!props.recordId) return
    loading.value = true
    failed.value = false
    try {
      const response = await getSyncRecord(props.recordId)
      if (response.code !== 0) throw new Error(response.msg)
      record.value = response.data
    } catch {
      failed.value = true
    } finally {
      loading.value = false
    }
  }

  watch(open, (value) => {
    if (value) {
      record.value = undefined
      void load()
    }
  })

  defineExpose({ load })

  const canRetry = (status: string) =>
    status === 'failed' || status === 'retrying'
</script>

<template>
  <el-drawer
    v-model="open"
    title="同步记录详情"
    size="520px"
    class="integration-drawer"
  >
    <div v-loading="loading">
      <el-alert
        v-if="failed"
        title="记录加载失败，请关闭后重试。"
        type="error"
        :closable="false"
      />
      <template v-if="record">
        <el-descriptions :column="1" border>
          <el-descriptions-item label="状态">
            <el-tag :type="syncStatusTag(record.status).type" size="small">
              {{ syncStatusTag(record.status).label }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="同步类型">
            {{ syncTypeLabel(record.syncType) }}
          </el-descriptions-item>
          <el-descriptions-item label="来源单号">
            {{ systemLabel(record.sourceSystem) }} ·
            <span class="integration-mono">{{ record.sourceBizNo }}</span>
          </el-descriptions-item>
          <el-descriptions-item label="目标单号">
            <span v-if="record.targetBizNo">
              {{ systemLabel(record.targetSystem) }} ·
              <span class="integration-mono">{{ record.targetBizNo }}</span>
            </span>
            <span v-else class="integration-muted">尚未生成</span>
          </el-descriptions-item>
          <el-descriptions-item label="来源更新时间">
            {{ formatDateTime(record.sourceUpdatedAt) }}
          </el-descriptions-item>
          <el-descriptions-item label="重试次数">
            {{ record.retryCount }}
          </el-descriptions-item>
          <el-descriptions-item label="下次自动重试">
            {{
              canRetry(record.status) ? formatDateTime(record.nextRetryAt) : '—'
            }}
          </el-descriptions-item>
          <el-descriptions-item label="错误类型">
            {{ errorCodeLabel(record.lastErrorCode) || '—' }}
          </el-descriptions-item>
          <el-descriptions-item label="错误信息">
            <span class="integration-error">
              {{ record.lastErrorMessage || '—' }}
            </span>
          </el-descriptions-item>
          <el-descriptions-item label="请求摘要">
            <span class="integration-mono">
              {{ record.lastPayloadSnapshot || '—' }}
            </span>
          </el-descriptions-item>
          <el-descriptions-item label="运行批次">
            <span class="integration-mono">{{ record.runId }}</span>
          </el-descriptions-item>
          <el-descriptions-item label="幂等键">
            <span class="integration-mono">{{ record.idempotencyKey }}</span>
          </el-descriptions-item>
        </el-descriptions>
        <div v-if="canRetry(record.status)" class="integration-drawer-actions">
          <el-button
            type="primary"
            :loading="retrying"
            @click="emit('retry', record)"
          >
            立即重试
          </el-button>
        </div>
      </template>
    </div>
  </el-drawer>
</template>
