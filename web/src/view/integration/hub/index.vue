<script setup lang="ts">
  import { h, onMounted, reactive, ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import { actOnHubTasks, getHubTasks } from '@/api/integrationHub'
  import type {
    HubAction,
    HubFlow,
    HubTask,
    HubTaskParams
  } from '@/types/integrationHub'
  import { formatDateTime } from '../labels'
  import { usePagedList } from '../usePagedList'
  import AlertDialog from './AlertDialog.vue'
  import FlowCards from './FlowCards.vue'
  import TaskDrawer from './TaskDrawer.vue'
  import {
    flowTitle,
    hubErrorLabel,
    hubStatusOptions,
    hubStatusTag,
    retryNote,
    skippedLines,
    stepTitle
  } from './hubView'
  import '../integration.scss'

  defineOptions({ name: 'IntegrationHub' })

  // What needs a person comes first.
  const defaults = { flow: '', status: 'manual', bizKey: '', errorCode: '' }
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
  } = usePagedList<HubTask, HubTaskParams>(getHubTasks, () => ({ ...filters }))

  const flows = ref<HubFlow[]>([])
  const selected = ref<HubTask[]>([])
  const busy = ref(false)
  const cards = ref<InstanceType<typeof FlowCards>>()
  const drawer = ref<InstanceType<typeof TaskDrawer>>()
  const drawerOpen = ref(false)
  const drawerTaskId = ref<number>()
  const alertsOpen = ref(false)

  function showCount(flow: string, status: string) {
    Object.assign(filters, defaults, { flow, status })
    void search()
  }

  function reset() {
    Object.assign(filters, defaults)
    void search()
  }

  function showTask(task: HubTask) {
    drawerTaskId.value = task.ID
    drawerOpen.value = true
  }

  // Resolves to the reason to send, or undefined when the person cancels.
  async function confirmAction(action: HubAction, count: number) {
    if (action === 'retry') return ''
    try {
      if (action === 'restart') {
        await ElMessageBox.confirm(
          '会从第一步重新执行。已经新增的单据不会重复新增，但可能再次修改。',
          '从头重做',
          {
            type: 'warning',
            confirmButtonText: '从头重做',
            cancelButtonText: '取消'
          }
        )
        return ''
      }
      const { value } = await ElMessageBox.prompt(
        `忽略后不再处理这 ${count} 个任务，除非来源数据再次变化。`,
        '忽略任务',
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

  const refresh = () =>
    Promise.all([
      cards.value?.load(),
      load(),
      drawerOpen.value ? drawer.value?.load() : undefined
    ])

  async function act(action: HubAction, tasks: HubTask[]) {
    if (busy.value || tasks.length === 0) return
    // Set before asking, so that a second click cannot open another dialog.
    busy.value = true
    try {
      const reason = await confirmAction(action, tasks.length)
      if (reason === undefined) return
      const response = await actOnHubTasks({
        action,
        ids: tasks.map((task) => task.ID),
        reason
      })
      // The request layer has already shown a rejected request.
      if (response.code !== 0) return
      const result = response.data
      await refresh()
      const skippedIds = new Set(result.skipped.map((item) => item.id))
      const done = tasks.filter((task) => !skippedIds.has(task.ID))
      const note = action === 'ignore' ? '' : retryNote(done, flows.value)
      report(action, result.done, skippedLines(result, tasks), note)
    } catch {
      ElMessage.error('操作请求失败，请检查网络后重试')
    } finally {
      busy.value = false
    }
  }

  function report(
    action: HubAction,
    done: number,
    skipped: string[],
    note: string
  ) {
    let text = `已处理 ${done} 个任务`
    if (note) text += `。${note}`
    else if (action !== 'ignore' && done > 0) text += '，约 1 分钟内执行'
    if (skipped.length === 0) {
      ElMessage({ message: text, type: note ? 'warning' : 'success' })
      return
    }
    void ElMessageBox.alert(
      h('div', [
        h('p', `${text}。以下 ${skipped.length} 个没有处理：`),
        h(
          'ul',
          { class: 'hub-skipped' },
          skipped.map((line) => h('li', line))
        )
      ]),
      '部分任务没有处理',
      { type: 'warning', confirmButtonText: '知道了' }
    ).catch(() => undefined)
  }

  onMounted(load)
</script>

<template>
  <div class="integration-page">
    <div class="integration-heading hub-heading">
      <div>
        <h1>流程任务</h1>
        <p>
          查看每张单据处理到哪一步，并处理失败的任务。失败会自动重试，仍不成功的转为“待人工”：排除原因后点“重试”，不再需要的点“忽略”。
        </p>
      </div>
      <el-button icon="bell" @click="alertsOpen = true">群提醒</el-button>
    </div>

    <FlowCards
      ref="cards"
      @loaded="(overview) => (flows = overview.flows)"
      @filter="showCount"
    />

    <div class="gva-table-box">
      <el-form :inline="true" :model="filters" @submit.prevent="search">
        <el-form-item label="流程">
          <el-select
            v-model="filters.flow"
            clearable
            placeholder="全部"
            style="width: 170px"
          >
            <el-option
              v-for="flow in flows"
              :key="flow.flow"
              :label="flow.title"
              :value="flow.flow"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select
            v-model="filters.status"
            clearable
            placeholder="全部"
            style="width: 110px"
          >
            <el-option
              v-for="option in hubStatusOptions"
              :key="option.value"
              :label="option.label"
              :value="option.value"
            />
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
        <el-form-item label="错误码">
          <el-input
            v-model="filters.errorCode"
            clearable
            placeholder="如 rejected:11"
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
        <div class="integration-toolbar__actions">
          <el-button
            type="primary"
            :disabled="busy || selected.length === 0"
            @click="act('retry', selected)"
          >
            重试
          </el-button>
          <el-button
            :disabled="busy || selected.length === 0"
            @click="act('ignore', selected)"
          >
            忽略
          </el-button>
        </div>
        <span class="integration-muted">
          {{
            selected.length
              ? `已选 ${selected.length} 个`
              : '只能勾选“待人工”的任务'
          }}
        </span>
      </div>

      <el-alert
        v-if="error"
        title="任务加载失败，请点击查询重试。"
        type="error"
        :closable="false"
        class="integration-alert"
      />
      <el-table
        v-loading="loading"
        :data="rows"
        row-key="ID"
        empty-text="没有符合条件的任务"
        @selection-change="(value: HubTask[]) => (selected = value)"
      >
        <el-table-column
          type="selection"
          width="44"
          :selectable="(row: HubTask) => row.status === 'manual'"
        />
        <el-table-column label="业务键" min-width="150">
          <template #default="{ row }">
            <span class="integration-mono">{{ row.bizKey }}</span>
          </template>
        </el-table-column>
        <el-table-column label="流程" min-width="120">
          <template #default="{ row }">
            {{ flowTitle(flows, row.flow) }}
          </template>
        </el-table-column>
        <el-table-column label="当前步骤" min-width="120">
          <template #default="{ row }">{{ stepTitle(flows, row) }}</template>
        </el-table-column>
        <el-table-column label="状态" width="90">
          <template #default="{ row }">
            <el-tag :type="hubStatusTag(row.status).type" size="small">
              {{ hubStatusTag(row.status).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="错误" min-width="240">
          <template #default="{ row }">
            <template v-if="row.lastErrorCode">
              <strong class="integration-block">
                {{ hubErrorLabel(row.lastErrorCode) }}
              </strong>
              <span class="integration-muted">{{ row.lastErrorMessage }}</span>
            </template>
            <span v-else class="integration-muted">—</span>
          </template>
        </el-table-column>
        <el-table-column label="更新时间" width="170">
          <template #default="{ row }">
            {{ formatDateTime(row.updatedAt) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="80" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="showTask(row)">
              详情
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

    <TaskDrawer
      ref="drawer"
      v-model="drawerOpen"
      :task-id="drawerTaskId"
      :busy="busy"
      @action="(name, task) => act(name, [task])"
    />
    <AlertDialog v-model="alertsOpen" />
  </div>
</template>

<style lang="scss">
  .hub-heading {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
  }

  .hub-skipped {
    max-height: 240px;
    margin: 8px 0 0;
    padding-left: 20px;
    list-style: disc;
    overflow: auto;
    overflow-wrap: anywhere;
  }
</style>
