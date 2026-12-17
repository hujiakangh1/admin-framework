<script setup lang="ts">
  import { onMounted, reactive, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import {
    getSyncLogList,
    getSyncRecordList,
    retrySync,
    runSync
  } from '@/api/integration'
  import type {
    RecordParams,
    RetryPayload,
    RunLog,
    RunLogParams,
    SyncRecord,
    SyncRun,
    SyncType
  } from '@/types/integration'
  import {
    errorCodeLabel,
    formatDateTime,
    runStatusOptions,
    runStatusTag,
    syncStatusOptions,
    syncStatusTag,
    syncTypeLabel,
    syncTypeOptions,
    triggerTypeLabel,
    triggerTypeOptions
  } from '../labels'
  import { usePagedList } from '../usePagedList'
  import RecordDrawer from './RecordDrawer.vue'
  import AutoSyncPanel from './AutoSyncPanel.vue'
  import type { LogFilter } from './autoSync'
  import '../integration.scss'

  defineOptions({ name: 'IntegrationSync' })

  interface SyncCard {
    type: SyncType
    title: string
    description: string
    supportsRange: boolean
  }

  const cards: SyncCard[] = [
    {
      type: 'sales_order_lingxing_to_kingdee',
      title: '销售订单',
      description: '领星已发货/已完成订单 → 金蝶销售订单',
      supportsRange: true
    },
    {
      type: 'warehouse_kingdee_to_lingxing',
      title: '仓库',
      description: '金蝶启用的普通仓库 → 领星仓库',
      supportsRange: false
    },
    {
      type: 'material_kingdee_to_lingxing',
      title: '物料',
      description: '金蝶可销售普通物料 → 领星产品/SKU',
      supportsRange: false
    }
  ]

  const options = reactive<
    Record<SyncType, { range: [string, string] | null; fullSync: boolean }>
  >({
    sales_order_lingxing_to_kingdee: { range: null, fullSync: false },
    warehouse_kingdee_to_lingxing: { range: null, fullSync: false },
    material_kingdee_to_lingxing: { range: null, fullSync: false }
  })
  const running = ref<SyncType>()
  const lastRuns = ref<Partial<Record<SyncType, SyncRun>>>({})
  const lastMessages = ref<Partial<Record<SyncType, string>>>({})

  const activeTab = ref<'records' | 'logs'>('records')
  const recordFilters = reactive({
    syncType: '',
    status: '',
    sourceBizNo: '',
    runId: ''
  })
  const logFilters = reactive({ syncType: '', triggerType: '', status: '' })
  const records = usePagedList<SyncRecord, RecordParams>(
    getSyncRecordList,
    () => ({ ...recordFilters })
  )
  const logs = usePagedList<RunLog, RunLogParams>(getSyncLogList, () => ({
    ...logFilters
  }))

  const drawerOpen = ref(false)
  const drawerRecordId = ref<number>()
  const drawer = ref<InstanceType<typeof RecordDrawer>>()
  const retrying = ref(false)

  const refreshAll = () => Promise.all([records.load(), logs.load()])

  async function trigger(card: SyncCard) {
    if (running.value) return
    const option = options[card.type]
    running.value = card.type
    try {
      const response = await runSync(card.type, {
        startTime: option.range?.[0],
        endTime: option.range?.[1],
        fullSync: card.supportsRange ? undefined : option.fullSync
      })
      lastMessages.value[card.type] = response.msg
      if (response.data) lastRuns.value[card.type] = response.data
      if (response.code === 0) ElMessage.success(response.msg)
      await refreshAll()
    } catch {
      ElMessage.error('同步请求失败，请检查网络后重试')
    } finally {
      running.value = undefined
    }
  }

  async function retry(payload: RetryPayload) {
    if (retrying.value) return
    retrying.value = true
    try {
      const response = await retrySync(payload)
      for (const run of response.data?.runs ?? []) {
        lastRuns.value[run.syncType] = run
        lastMessages.value[run.syncType] = response.msg
      }
      if (response.code === 0) ElMessage.success(response.msg)
      await refreshAll()
      if (drawerOpen.value) await drawer.value?.load()
    } catch {
      ElMessage.error('重试请求失败，请检查网络后重试')
    } finally {
      retrying.value = false
    }
  }

  function showRecord(row: SyncRecord) {
    drawerRecordId.value = row.ID
    drawerOpen.value = true
  }

  function showRunRecords(row: RunLog) {
    recordFilters.runId = row.runId
    recordFilters.status = ''
    recordFilters.syncType = ''
    recordFilters.sourceBizNo = ''
    activeTab.value = 'records'
    void records.search()
  }

  function resetRecordFilters() {
    recordFilters.syncType = ''
    recordFilters.status = ''
    recordFilters.sourceBizNo = ''
    recordFilters.runId = ''
    void records.search()
  }

  function showScheduleLogs(filter: LogFilter) {
    logFilters.syncType = filter.syncType ?? ''
    logFilters.triggerType = filter.triggerType
    logFilters.status = ''
    activeTab.value = 'logs'
    void logs.search()
  }

  const canRetry = (status: string) =>
    status === 'failed' || status === 'retrying'

  onMounted(refreshAll)
</script>

<template>
  <div class="integration-page">
    <div class="integration-heading">
      <h1>同步中心</h1>
      <p>
        手动触发同步、查看每条单据的结果并处理失败。同步使用“连接配置”中启用的默认连接；失败的单据会按退避时间自动等待重试，也可以在这里立即重试。
      </p>
    </div>

    <AutoSyncPanel @show-logs="showScheduleLogs" />

    <div class="integration-cards">
      <div v-for="card in cards" :key="card.type" class="integration-card">
        <div class="integration-card__head">
          <h2>{{ card.title }}</h2>
          <span class="integration-muted">{{ card.description }}</span>
        </div>
        <div class="integration-card__options">
          <el-date-picker
            v-if="card.supportsRange"
            v-model="options[card.type].range"
            type="datetimerange"
            value-format="YYYY-MM-DDTHH:mm:ssZ"
            start-placeholder="开始时间（可选）"
            end-placeholder="结束时间"
            size="small"
          />
          <el-checkbox v-else v-model="options[card.type].fullSync">
            全量同步（忽略上次进度）
          </el-checkbox>
        </div>
        <el-button
          type="primary"
          :loading="running === card.type"
          :disabled="Boolean(running) && running !== card.type"
          @click="trigger(card)"
        >
          立即同步
        </el-button>
        <div
          v-if="lastMessages[card.type]"
          class="integration-card__result"
          :class="
            lastRuns[card.type]?.status === 'success'
              ? 'integration-card__result--ok'
              : 'integration-card__result--bad'
          "
        >
          <div>{{ lastMessages[card.type] }}</div>
          <div v-if="lastRuns[card.type]" class="integration-muted">
            共 {{ lastRuns[card.type]?.totalCount }} 条 · 成功
            {{ lastRuns[card.type]?.successCount }} · 失败
            {{ lastRuns[card.type]?.failedCount }} · 跳过
            {{ lastRuns[card.type]?.skippedCount }}
          </div>
        </div>
      </div>
    </div>

    <div class="gva-table-box">
      <el-tabs v-model="activeTab">
        <el-tab-pane label="同步记录" name="records">
          <el-form
            :inline="true"
            :model="recordFilters"
            @submit.prevent="records.search"
          >
            <el-form-item label="类型">
              <el-select
                v-model="recordFilters.syncType"
                clearable
                placeholder="全部"
                style="width: 190px"
              >
                <el-option
                  v-for="option in syncTypeOptions"
                  :key="option.value"
                  :label="option.label"
                  :value="option.value"
                />
              </el-select>
            </el-form-item>
            <el-form-item label="状态">
              <el-select
                v-model="recordFilters.status"
                clearable
                placeholder="全部"
                style="width: 110px"
              >
                <el-option
                  v-for="option in syncStatusOptions"
                  :key="option.value"
                  :label="option.label"
                  :value="option.value"
                />
              </el-select>
            </el-form-item>
            <el-form-item label="来源单号">
              <el-input
                v-model="recordFilters.sourceBizNo"
                clearable
                placeholder="支持模糊搜索"
              />
            </el-form-item>
            <el-form-item v-if="recordFilters.runId" label="运行批次">
              <el-tag closable @close="resetRecordFilters">
                {{ recordFilters.runId.slice(0, 8) }}
              </el-tag>
            </el-form-item>
            <el-form-item>
              <el-button type="primary" icon="search" @click="records.search">
                查询
              </el-button>
              <el-button icon="refresh" @click="resetRecordFilters">
                重置
              </el-button>
              <el-button :loading="retrying" @click="retry({})">
                重试所有到期失败记录
              </el-button>
            </el-form-item>
          </el-form>
          <el-alert
            v-if="records.error.value"
            title="同步记录加载失败，请点击查询重试。"
            type="error"
            :closable="false"
            class="integration-alert"
          />
          <el-table
            v-loading="records.loading.value"
            :data="records.rows.value"
            row-key="ID"
            empty-text="暂无同步记录"
          >
            <el-table-column label="状态" width="90">
              <template #default="{ row }">
                <el-tag :type="syncStatusTag(row.status).type" size="small">
                  {{ syncStatusTag(row.status).label }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="类型" min-width="170">
              <template #default="{ row }">
                {{ syncTypeLabel(row.syncType) }}
              </template>
            </el-table-column>
            <el-table-column label="来源单号" min-width="150">
              <template #default="{ row }">
                <span class="integration-mono">{{ row.sourceBizNo }}</span>
              </template>
            </el-table-column>
            <el-table-column label="目标单号" min-width="140">
              <template #default="{ row }">
                <span class="integration-mono">
                  {{ row.targetBizNo || '—' }}
                </span>
              </template>
            </el-table-column>
            <el-table-column label="失败原因" min-width="220">
              <template #default="{ row }">
                <span v-if="row.lastErrorCode || row.lastErrorMessage">
                  <strong class="integration-block">
                    {{ errorCodeLabel(row.lastErrorCode) }}
                  </strong>
                  <span class="integration-muted">
                    {{ row.lastErrorMessage }}
                  </span>
                </span>
                <span v-else class="integration-muted">—</span>
              </template>
            </el-table-column>
            <el-table-column label="重试" width="70" prop="retryCount" />
            <el-table-column label="更新时间" width="170">
              <template #default="{ row }">
                {{ formatDateTime(row.UpdatedAt) }}
              </template>
            </el-table-column>
            <el-table-column label="操作" width="130" fixed="right">
              <template #default="{ row }">
                <el-button link type="primary" @click="showRecord(row)">
                  详情
                </el-button>
                <el-button
                  v-if="canRetry(row.status)"
                  link
                  type="primary"
                  :disabled="retrying"
                  @click="retry({ recordId: row.ID })"
                >
                  重试
                </el-button>
              </template>
            </el-table-column>
          </el-table>
          <div class="gva-pagination">
            <el-pagination
              :current-page="records.page.value"
              :page-size="records.pageSize.value"
              :page-sizes="[10, 30, 50, 100]"
              :total="records.total.value"
              layout="total, sizes, prev, pager, next"
              @current-change="records.changePage"
              @size-change="records.changeSize"
            />
          </div>
        </el-tab-pane>

        <el-tab-pane label="运行日志" name="logs">
          <el-form :inline="true" :model="logFilters">
            <el-form-item label="类型">
              <el-select
                v-model="logFilters.syncType"
                clearable
                placeholder="全部"
                style="width: 190px"
              >
                <el-option
                  v-for="option in syncTypeOptions"
                  :key="option.value"
                  :label="option.label"
                  :value="option.value"
                />
              </el-select>
            </el-form-item>
            <el-form-item label="触发方式">
              <el-select
                v-model="logFilters.triggerType"
                clearable
                placeholder="全部"
                style="width: 110px"
              >
                <el-option
                  v-for="option in triggerTypeOptions"
                  :key="option.value"
                  :label="option.label"
                  :value="option.value"
                />
              </el-select>
            </el-form-item>
            <el-form-item label="结果">
              <el-select
                v-model="logFilters.status"
                clearable
                placeholder="全部"
                style="width: 120px"
              >
                <el-option
                  v-for="option in runStatusOptions"
                  :key="option.value"
                  :label="option.label"
                  :value="option.value"
                />
              </el-select>
            </el-form-item>
            <el-form-item>
              <el-button type="primary" icon="search" @click="logs.search">
                查询
              </el-button>
            </el-form-item>
          </el-form>
          <el-alert
            v-if="logs.error.value"
            title="运行日志加载失败，请点击查询重试。"
            type="error"
            :closable="false"
            class="integration-alert"
          />
          <el-table
            v-loading="logs.loading.value"
            :data="logs.rows.value"
            row-key="ID"
            empty-text="暂无运行日志"
          >
            <el-table-column label="开始时间" width="170">
              <template #default="{ row }">
                {{ formatDateTime(row.startedAt) }}
              </template>
            </el-table-column>
            <el-table-column label="类型" min-width="170">
              <template #default="{ row }">
                {{ syncTypeLabel(row.syncType) }}
              </template>
            </el-table-column>
            <el-table-column label="触发" width="70">
              <template #default="{ row }">
                {{ triggerTypeLabel(row.triggerType) }}
              </template>
            </el-table-column>
            <el-table-column label="结果" width="100">
              <template #default="{ row }">
                <el-tag :type="runStatusTag(row.status).type" size="small">
                  {{ runStatusTag(row.status).label }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="总数/成功/失败/跳过" width="160">
              <template #default="{ row }">
                {{ row.totalCount }} / {{ row.successCount }} /
                {{ row.failedCount }} / {{ row.skippedCount }}
              </template>
            </el-table-column>
            <el-table-column
              prop="summary"
              label="摘要"
              min-width="240"
              show-overflow-tooltip
            />
            <el-table-column label="操作" width="190" fixed="right">
              <template #default="{ row }">
                <el-button link type="primary" @click="showRunRecords(row)">
                  查看记录
                </el-button>
                <el-button
                  v-if="row.failedCount > 0"
                  link
                  type="primary"
                  :disabled="retrying"
                  @click="retry({ runId: row.runId })"
                >
                  重试本批失败
                </el-button>
              </template>
            </el-table-column>
          </el-table>
          <div class="gva-pagination">
            <el-pagination
              :current-page="logs.page.value"
              :page-size="logs.pageSize.value"
              :page-sizes="[10, 30, 50, 100]"
              :total="logs.total.value"
              layout="total, sizes, prev, pager, next"
              @current-change="logs.changePage"
              @size-change="logs.changeSize"
            />
          </div>
        </el-tab-pane>
      </el-tabs>
    </div>

    <RecordDrawer
      ref="drawer"
      v-model="drawerOpen"
      :record-id="drawerRecordId"
      :retrying="retrying"
      @retry="(record) => retry({ recordId: record.ID })"
    />
  </div>
</template>
