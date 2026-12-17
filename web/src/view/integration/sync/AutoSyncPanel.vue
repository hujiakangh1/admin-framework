<script setup lang="ts">
  import { onBeforeUnmount, onMounted, ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import { getScheduleList, updateSchedule } from '@/api/integration'
  import type { Schedule } from '@/types/integration'
  import {
    formatDateTime,
    intervalLabel,
    scheduleStatusTag,
    scheduleTypeLabel
  } from '../labels'
  import {
    logFilterFor,
    confirmFor,
    needsConfirm,
    startAutoRefresh,
    type LogFilter
  } from './autoSync'

  defineOptions({ name: 'AutoSyncPanel' })

  const emit = defineEmits<{ 'show-logs': [filter: LogFilter] }>()

  const REFRESH_MS = 60_000

  const schedules = ref<Schedule[]>([])
  const intervals = ref<number[]>([])
  const loading = ref(false)
  const saving = ref<string>()
  let stopRefresh: (() => void) | undefined

  // Resolves false when the list could not be loaded; the request layer has
  // already shown the error.
  async function load() {
    loading.value = schedules.value.length === 0
    try {
      const response = await getScheduleList()
      if (response.code !== 0 || !response.data) return false
      schedules.value = response.data.list
      intervals.value = response.data.intervals
      return true
    } catch {
      return false
    } finally {
      loading.value = false
    }
  }

  async function save(row: Schedule, enabled: boolean, interval: number) {
    saving.value = row.scheduleType
    try {
      const response = await updateSchedule({
        scheduleType: row.scheduleType,
        enabled,
        intervalMinutes: interval
      })
      // A non-zero code was already shown by the request layer.
      if (response.code !== 0 || !response.data) return false
      Object.assign(row, response.data)
      ElMessage.success(enabled ? '已开启自动同步' : '已关闭自动同步')
      return true
    } catch {
      return false
    } finally {
      saving.value = undefined
    }
  }

  // Runs before the switch flips: it flips only if this resolves true.
  async function beforeToggle(row: Schedule) {
    const enabling = !row.enabled
    if (needsConfirm(row.scheduleType, enabling)) {
      const confirm = confirmFor(
        row.scheduleType as 'sales_order_lingxing_to_kingdee' | 'retry'
      )
      try {
        await ElMessageBox.confirm(confirm.message, confirm.title, {
          type: 'warning',
          confirmButtonText: '开启',
          cancelButtonText: '取消'
        })
      } catch {
        return false
      }
    }
    // The switch is bound one-way; save() copies the server's row, so the
    // switch shows the stored state whatever this returns.
    return save(row, enabling, row.intervalMinutes)
  }

  async function changeInterval(row: Schedule, interval: number) {
    const previous = row.intervalMinutes
    row.intervalMinutes = interval
    if (!(await save(row, row.enabled, interval))) {
      row.intervalMinutes = previous
    }
  }

  onMounted(async () => {
    // Refresh only after a successful first load, so a missing permission
    // shows one error instead of one every minute.
    if (await load()) stopRefresh = startAutoRefresh(load, REFRESH_MS)
  })
  onBeforeUnmount(() => stopRefresh?.())

  defineExpose({ load })
</script>

<template>
  <div class="gva-table-box integration-auto">
    <div class="integration-auto__head">
      <h2>自动同步</h2>
      <span class="integration-muted">所有自动同步默认关闭</span>
    </div>
    <el-table v-loading="loading" :data="schedules" row-key="scheduleType">
      <el-table-column label="项目" min-width="110">
        <template #default="{ row }">
          {{ scheduleTypeLabel(row.scheduleType) }}
        </template>
      </el-table-column>
      <el-table-column label="开关" width="90">
        <template #default="{ row }">
          <el-switch
            :model-value="row.enabled"
            :loading="saving === row.scheduleType"
            :before-change="() => beforeToggle(row)"
          />
        </template>
      </el-table-column>
      <el-table-column label="频率" width="150">
        <template #default="{ row }">
          <el-select
            :model-value="row.intervalMinutes"
            size="small"
            style="width: 120px"
            :disabled="saving === row.scheduleType"
            @change="(value: number) => changeInterval(row, value)"
          >
            <el-option
              v-for="minutes in intervals"
              :key="minutes"
              :label="intervalLabel(minutes)"
              :value="minutes"
            />
          </el-select>
        </template>
      </el-table-column>
      <el-table-column label="上次运行" min-width="320">
        <template #default="{ row }">
          <template v-if="row.lastRunAt">
            <div class="integration-auto__last">
              <span>{{ formatDateTime(row.lastRunAt) }}</span>
              <el-tag
                size="small"
                :type="scheduleStatusTag(row.lastStatus).type"
              >
                {{ scheduleStatusTag(row.lastStatus).label }}
              </el-tag>
              <el-button
                link
                type="primary"
                size="small"
                @click="emit('show-logs', logFilterFor(row.scheduleType))"
              >
                查看日志
              </el-button>
            </div>
            <div v-if="row.lastMessage" class="integration-muted">
              {{ row.lastMessage }}
            </div>
          </template>
          <span v-else>—</span>
        </template>
      </el-table-column>
      <el-table-column label="下次运行" width="170">
        <template #default="{ row }">
          {{ row.enabled ? formatDateTime(row.nextRunAt) : '—' }}
        </template>
      </el-table-column>
    </el-table>
  </div>
</template>
