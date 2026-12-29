<script setup lang="ts">
  import { onBeforeUnmount, onMounted, reactive, ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import {
    actOnReconcileItems,
    getReconcileItems,
    getReconcileOverview,
    runReconcile,
    saveReconcileSetting
  } from '@/api/integrationReconcile'
  import type {
    ReconcileActionPayload,
    ReconcileItem,
    ReconcileItemParams,
    ReconcileOverview
  } from '@/types/integrationReconcile'
  import { formatDateTime } from '../labels'
  import { usePagedList } from '../usePagedList'
  import { checkNote, checkTag, kindLabel, kindOptions } from './reconcileView'
  import '../integration.scss'

  defineOptions({ name: 'IntegrationReconcile' })

  const refreshEvery = 5000

  const defaults = { check: '', status: 'open', kind: '', bizKey: '' }
  const filters = reactive({ ...defaults })
  const {
    rows,
    page,
    pageSize,
    total,
    loading,
    error,
    load,
    search,
    changePage,
    changeSize
  } = usePagedList<ReconcileItem, ReconcileItemParams>(
    getReconcileItems,
    () => ({ ...filters })
  )

  const overview = ref<ReconcileOverview>()
  const failed = ref(false)
  const setting = reactive({ enabled: false, runAt: '06:30' })
  const saving = ref(false)
  const busy = ref(false)
  const selected = ref<ReconcileItem[]>([])
  let timer: ReturnType<typeof setTimeout> | undefined
  let left = false

  // While a run is on, it looks again every few seconds and then reloads the
  // list. An edit of the setting that is not saved yet stays.
  async function loadOverview(withSetting = false) {
    clearTimeout(timer)
    const wasRunning = overview.value?.running
    try {
      const response = await getReconcileOverview()
      if (response.code !== 0) throw new Error(response.msg)
      overview.value = response.data
      failed.value = false
      if (withSetting) {
        setting.enabled = response.data.enabled
        setting.runAt = response.data.runAt
      }
    } catch {
      failed.value = true
    }
    if (left) return
    if (overview.value?.running) {
      timer = setTimeout(() => void loadOverview(), refreshEvery)
    } else if (wasRunning) {
      void load()
    }
  }

  async function save() {
    saving.value = true
    try {
      const response = await saveReconcileSetting({ ...setting })
      if (response.code !== 0) return
      ElMessage.success('设置已保存')
      await loadOverview(true)
    } catch {
      ElMessage.error('保存失败，请重试')
    } finally {
      saving.value = false
    }
  }

  async function runNow() {
    busy.value = true
    try {
      const response = await runReconcile()
      if (response.code !== 0) return
      ElMessage.success('1 分钟内开始对账，完成后自动刷新')
      await loadOverview()
    } catch {
      ElMessage.error('操作失败，请重试')
    } finally {
      busy.value = false
    }
  }

  function show(check: string, status: string) {
    Object.assign(filters, defaults, { check, status })
    void search()
  }

  function reset() {
    Object.assign(filters, defaults)
    void search()
  }

  async function askReason(count: number) {
    try {
      const { value } = await ElMessageBox.prompt(
        `忽略后不再提醒这 ${count} 条差异。差异消失后又重新出现时，会再次提醒。`,
        '忽略差异',
        {
          confirmButtonText: '忽略',
          cancelButtonText: '取消',
          inputPlaceholder: '请填写原因，最多 200 字',
          inputValidator: (text: string) => {
            const length = (text ?? '').trim().length
            if (length === 0) return '请填写原因'
            return length <= 200 || '原因最多 200 字'
          }
        }
      )
      return value.trim()
    } catch {
      return undefined
    }
  }

  async function act(
    action: ReconcileActionPayload['action'],
    items: ReconcileItem[]
  ) {
    if (busy.value || items.length === 0) return
    busy.value = true
    try {
      const reason = action === 'ignore' ? await askReason(items.length) : ''
      if (reason === undefined) return
      const ids = items.map((item) => item.ID)
      const response = await actOnReconcileItems({ action, ids, reason })
      if (response.code !== 0) return
      ElMessage.success(`已处理 ${response.data} 条差异`)
      await Promise.all([loadOverview(), load()])
    } catch {
      ElMessage.error('操作请求失败，请检查网络后重试')
    } finally {
      busy.value = false
    }
  }

  const checkTitle = (name: string) =>
    overview.value?.checks.find((check) => check.name === name)?.title ?? name

  onMounted(() => {
    void loadOverview(true)
    void load()
  })
  onBeforeUnmount(() => {
    left = true
    clearTimeout(timer)
  })
</script>

<template>
  <div class="integration-page">
    <div class="integration-heading">
      <h1>每日对账</h1>
      <p>
        每天把飞书、北森、领星的数据与金蝶核对一次，列出两边不一致的地方。只读取数据，不会自动修改；请人工核对后，在原系统或“流程任务”中处理。
      </p>
    </div>

    <el-alert
      v-if="failed"
      title="对账结果加载失败，请刷新页面重试。"
      type="error"
      :closable="false"
      class="integration-alert"
    />

    <div class="gva-table-box reconcile-box">
      <div class="integration-toolbar">
        <div class="reconcile-setting">
          <el-switch
            v-model="setting.enabled"
            aria-label="每天自动对账"
            active-text="每天自动对账"
          />
          <el-time-picker
            v-model="setting.runAt"
            format="HH:mm"
            value-format="HH:mm"
            :clearable="false"
            aria-label="开始时间"
            style="width: 110px"
          />
          <span class="integration-muted">北京时间</span>
          <el-button :loading="saving" :disabled="!overview" @click="save">
            保存
          </el-button>
        </div>
        <div class="reconcile-setting">
          <span class="integration-muted">
            上次完成：{{ formatDateTime(overview?.lastRunAt) }}
          </span>
          <el-button
            type="primary"
            :loading="overview?.running"
            :disabled="busy || !overview"
            @click="runNow"
          >
            {{ overview?.running ? '正在对账' : '立即对账' }}
          </el-button>
        </div>
      </div>

      <el-table :data="overview?.checks ?? []" row-key="name" size="small">
        <el-table-column label="对账项目" prop="title" min-width="200" />
        <el-table-column label="结果" width="110">
          <template #default="{ row }">
            <el-tag :type="checkTag(row).type" size="small">
              {{ checkTag(row).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="待处理" width="80">
          <template #default="{ row }">
            <el-button
              v-if="row.open"
              link
              type="danger"
              @click="show(row.name, 'open')"
            >
              {{ row.open }}
            </el-button>
            <span v-else class="integration-muted">0</span>
          </template>
        </el-table-column>
        <el-table-column label="已忽略" width="80">
          <template #default="{ row }">
            <el-button
              v-if="row.ignored"
              link
              @click="show(row.name, 'ignored')"
            >
              {{ row.ignored }}
            </el-button>
            <span v-else class="integration-muted">0</span>
          </template>
        </el-table-column>
        <el-table-column label="说明" min-width="260">
          <template #default="{ row }">
            <span class="integration-muted">{{ checkNote(row) }}</span>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <div class="gva-table-box">
      <el-form :inline="true" :model="filters" @submit.prevent="search">
        <el-form-item label="项目">
          <el-select
            v-model="filters.check"
            clearable
            placeholder="全部"
            style="width: 230px"
          >
            <el-option
              v-for="check in overview?.checks ?? []"
              :key="check.name"
              :label="check.title"
              :value="check.name"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="差异">
          <el-select
            v-model="filters.kind"
            clearable
            placeholder="全部"
            style="width: 150px"
          >
            <el-option
              v-for="option in kindOptions"
              :key="option.value"
              :label="option.label"
              :value="option.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="filters.status" style="width: 110px">
            <el-option label="待处理" value="open" />
            <el-option label="已忽略" value="ignored" />
          </el-select>
        </el-form-item>
        <el-form-item label="业务键">
          <el-input
            v-model="filters.bizKey"
            clearable
            placeholder="输入开头几位"
            style="width: 160px"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="search" native-type="submit">
            查询
          </el-button>
          <el-button icon="refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>

      <div class="integration-toolbar">
        <el-button
          :disabled="busy || !selected.length"
          @click="act('ignore', selected)"
        >
          忽略
        </el-button>
        <span class="integration-muted">
          处理好的差异，下次对账后会自动消失
        </span>
      </div>

      <el-alert
        v-if="error"
        title="差异加载失败，请点击查询重试。"
        type="error"
        :closable="false"
        class="integration-alert"
      />
      <el-table
        v-loading="loading"
        :data="rows"
        row-key="ID"
        empty-text="没有符合条件的差异"
        @selection-change="(value: ReconcileItem[]) => (selected = value)"
      >
        <el-table-column
          type="selection"
          width="44"
          :selectable="(row: ReconcileItem) => row.status === 'open'"
        />
        <el-table-column label="项目" min-width="170">
          <template #default="{ row }">{{ checkTitle(row.check) }}</template>
        </el-table-column>
        <el-table-column label="业务键" min-width="160">
          <template #default="{ row }">
            <span class="integration-mono">{{ row.bizKey }}</span>
          </template>
        </el-table-column>
        <el-table-column label="差异" min-width="280">
          <template #default="{ row }">
            <strong class="integration-block">{{ kindLabel(row.kind) }}</strong>
            <span class="integration-muted">{{ row.detail }}</span>
            <span v-if="row.reason" class="integration-block">
              忽略原因：{{ row.reason }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="首次发现" width="170">
          <template #default="{ row }">
            {{ formatDateTime(row.firstSeenAt) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="90" fixed="right">
          <template #default="{ row }">
            <el-button
              v-if="row.status === 'open'"
              link
              type="primary"
              :disabled="busy"
              @click="act('ignore', [row])"
            >
              忽略
            </el-button>
            <el-button
              v-else
              link
              type="primary"
              :disabled="busy"
              @click="act('restore', [row])"
            >
              恢复
            </el-button>
          </template>
        </el-table-column>
      </el-table>
      <div class="gva-pagination">
        <el-pagination
          :current-page="page"
          :page-size="pageSize"
          :page-sizes="[10, 30, 50, 100]"
          :total="total"
          layout="total, sizes, prev, pager, next"
          @current-change="changePage"
          @size-change="changeSize"
        />
      </div>
    </div>
  </div>
</template>

<style lang="scss">
  .reconcile-box {
    margin-bottom: 16px;
  }

  .reconcile-setting {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
  }
</style>
