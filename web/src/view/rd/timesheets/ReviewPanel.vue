<script setup lang="ts">
  import { computed, onMounted, ref, watch } from 'vue'
  import { ElMessage } from 'element-plus'
  import { getRdReviews, reviewRdTimesheets } from '@/api/rdProject'
  import type { RdReviewItem } from '@/types/rdProject'
  import { askReturnReason, reviewInput } from '../review'

  const status = ref('submitted')
  const onlyMine = ref(true)
  const items = ref<RdReviewItem[]>([])
  const selected = ref<RdReviewItem[]>([])
  const loading = ref(false)
  const failed = ref(false)
  const busy = ref(false)

  const shown = computed(() =>
    onlyMine.value ? items.value.filter((one) => one.needsAdmin) : items.value
  )
  const keyOf = (row: RdReviewItem) =>
    `${row.employeeNo}|${row.monday}|${row.target}`

  async function load() {
    loading.value = true
    try {
      const reply = await getRdReviews(status.value)
      if (reply.code !== 0) throw new Error()
      items.value = reply.data
      failed.value = false
    } catch {
      failed.value = true
    } finally {
      loading.value = false
    }
  }

  async function act(action: 'confirm' | 'return', list: RdReviewItem[]) {
    const reason = action === 'return' ? await askReturnReason() : ''
    if (reason === undefined) return
    busy.value = true
    try {
      const reply = await reviewRdTimesheets(
        reviewInput(action, status.value, reason, list)
      )
      if (reply.code === 0) {
        ElMessage.success(action === 'confirm' ? '已确认' : '已退回')
      }
    } catch {
      ElMessage.error('操作失败，请重试')
    } finally {
      busy.value = false
    }
    await load()
  }

  onMounted(load)
  watch(status, load)
</script>

<template>
  <div class="integration-toolbar">
    <div class="integration-toolbar__actions">
      <el-radio-group v-model="status">
        <el-radio-button value="submitted">待确认</el-radio-button>
        <el-radio-button value="confirmed">最近已确认</el-radio-button>
      </el-radio-group>
      <el-checkbox v-model="onlyMine">只看要管理员确认的</el-checkbox>
    </div>
    <div class="integration-toolbar__actions">
      <el-button
        :disabled="busy || !selected.length"
        @click="act('return', selected)"
      >
        退回
      </el-button>
      <el-button
        v-if="status === 'submitted'"
        type="primary"
        :disabled="busy || !selected.length"
        @click="act('confirm', selected)"
      >
        确认
      </el-button>
    </div>
  </div>
  <el-alert
    v-if="failed"
    title="加载失败，请重试。"
    type="error"
    :closable="false"
    class="integration-alert"
  />
  <el-table
    v-loading="loading"
    :data="shown"
    :row-key="keyOf"
    empty-text="没有工时"
    @selection-change="(value: RdReviewItem[]) => (selected = value)"
  >
    <el-table-column type="selection" width="44" />
    <el-table-column label="姓名" min-width="130">
      <template #default="{ row }">
        {{ row.name }}（{{ row.employeeNo }}）
      </template>
    </el-table-column>
    <el-table-column label="周一" prop="monday" width="110" />
    <el-table-column label="去向" prop="label" min-width="180" />
    <el-table-column label="合计" width="80">
      <template #default="{ row }">{{ row.hours }}</template>
    </el-table-column>
    <el-table-column label="每天" min-width="240">
      <template #default="{ row }">
        <span v-for="one in row.days" :key="one.date" class="integration-block">
          {{ one.date.slice(5) }}：{{ one.hours }} 小时
          <span class="integration-muted">{{ one.note }}</span>
        </span>
      </template>
    </el-table-column>
  </el-table>
</template>
