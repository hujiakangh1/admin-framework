<script setup lang="ts">
  import { onBeforeUnmount, onMounted, ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import {
    approveHubFlow,
    getHubFlows,
    runHubFlow,
    updateHubFlow
  } from '@/api/integrationHub'
  import type { HubFlow, HubOverview } from '@/types/integrationHub'
  import { formatDateTime, intervalLabel, runStatusTag } from '../labels'
  import {
    approvalText,
    enableQuestion,
    heldItemsText,
    hubStatusTag,
    usageText
  } from './hubView'
  import { createRefresher } from './refresher'

  defineOptions({ name: 'HubFlowCards' })

  const emit = defineEmits<{
    loaded: [overview: HubOverview]
    filter: [flow: string, status: string]
  }>()

  const REFRESH_MS = 60_000
  const shownCounts = ['pending', 'retrying', 'manual']

  const overview = ref<HubOverview>()
  const loading = ref(false)
  const failed = ref(false)
  // The flow with a request in progress.
  const saving = ref<string>()

  async function fetchOverview() {
    loading.value = !overview.value
    const response = await getHubFlows()
    if (response.code !== 0) throw new Error(response.msg)
    return response.data
  }

  const { refresh, stop } = createRefresher(
    fetchOverview,
    (result) => {
      loading.value = false
      failed.value = !result
      if (!result) return
      overview.value = result
      emit('loaded', result)
    },
    REFRESH_MS
  )

  // Runs one change and reloads, also when it is refused: someone else may
  // have changed the flow. The request layer shows a rejected request.
  async function change(
    flow: HubFlow,
    send: () => Promise<{ code: number }>,
    message: string
  ) {
    saving.value = flow.flow
    try {
      const done = (await send()).code === 0
      if (done) ElMessage.success(message)
      await refresh()
      return done
    } catch {
      return false
    } finally {
      saving.value = undefined
    }
  }

  const save = (flow: HubFlow, enabled: boolean, intervalMinutes: number) =>
    change(
      flow,
      () =>
        updateHubFlow({
          flow: flow.flow,
          enabled,
          intervalMinutes,
          wasEnabled: flow.enabled
        }),
      enabled === flow.enabled
        ? '频率已保存'
        : enabled
          ? '流程已开启'
          : '流程已关闭'
    )

  // Runs before the switch flips: it flips only if this resolves true.
  async function beforeToggle(flow: HubFlow) {
    if (!flow.enabled) {
      try {
        await ElMessageBox.confirm(
          enableQuestion(flow.flow),
          `开启“${flow.title}”`,
          {
            type: 'warning',
            confirmButtonText: '开启',
            cancelButtonText: '取消'
          }
        )
      } catch {
        return false
      }
    }
    return save(flow, !flow.enabled, flow.intervalMinutes)
  }

  const pollNow = (flow: HubFlow) =>
    change(flow, () => runHubFlow(flow.flow), '已安排，1 分钟内开始拉取')

  async function approve(flow: HubFlow) {
    // Automatic refreshing may change the card while the question is open.
    const count = flow.pendingRemovals
    try {
      await ElMessageBox.confirm(
        `${approvalText(flow)}请先在北森核对这些变化。`,
        '确认处理',
        {
          type: 'warning',
          confirmButtonText: '确认处理',
          cancelButtonText: '取消'
        }
      )
    } catch {
      return
    }
    await change(
      flow,
      () => approveHubFlow(flow.flow, count),
      '已确认，1 分钟内开始处理'
    )
  }

  onMounted(refresh)
  onBeforeUnmount(stop)

  defineExpose({ load: refresh })
</script>

<template>
  <section v-loading="loading" class="hub-flows">
    <div v-if="overview?.usage" class="hub-flows__usage">
      <span
        :class="overview.usage.warning ? 'hub-warning' : 'integration-muted'"
      >
        {{ usageText(overview.usage) }}
      </span>
    </div>
    <el-alert
      v-if="failed"
      type="error"
      :closable="false"
      class="integration-alert"
    >
      流程加载失败，已停止自动刷新。
      <el-button link type="primary" @click="refresh">重试</el-button>
    </el-alert>
    <el-empty
      v-if="overview && overview.flows.length === 0"
      description="还没有可用的流程"
      :image-size="72"
    />
    <div v-else class="integration-cards">
      <article
        v-for="flow in overview?.flows"
        :key="flow.flow"
        class="integration-card"
      >
        <div class="integration-card__head hub-card__head">
          <h2>{{ flow.title }}</h2>
          <el-switch
            :model-value="flow.enabled"
            :loading="saving === flow.flow"
            :before-change="() => beforeToggle(flow)"
            :aria-label="`${flow.title}开关`"
          />
        </div>
        <div v-if="flow.polls" class="hub-card__poll">
          <el-select
            :model-value="flow.intervalMinutes"
            size="small"
            style="width: 120px"
            :disabled="saving === flow.flow"
            :aria-label="`${flow.title}频率`"
            @change="(value: number) => save(flow, flow.enabled, value)"
          >
            <el-option
              v-for="minutes in overview?.intervals"
              :key="minutes"
              :label="intervalLabel(minutes)"
              :value="minutes"
            />
          </el-select>
          <el-button
            size="small"
            :disabled="!flow.enabled || saving === flow.flow"
            @click="pollNow(flow)"
          >
            立即拉取
          </el-button>
        </div>
        <div v-if="flow.polls" class="hub-card__last">
          <template v-if="flow.lastPollAt">
            <span class="integration-muted">
              上次拉取 {{ formatDateTime(flow.lastPollAt) }}
            </span>
            <el-tag size="small" :type="runStatusTag(flow.lastPollStatus).type">
              {{ runStatusTag(flow.lastPollStatus).label }}
            </el-tag>
            <div v-if="flow.lastPollStatus === 'failed'">
              {{ flow.lastPollMessage }}
            </div>
          </template>
          <span v-else class="integration-muted">还没有拉取过</span>
        </div>
        <div v-else class="integration-muted hub-card__last">由来源推送</div>
        <div class="hub-card__counts">
          <el-button
            v-for="status in shownCounts"
            :key="status"
            link
            :type="flow.counts[status] ? hubStatusTag(status).type : 'default'"
            @click="emit('filter', flow.flow, status)"
          >
            {{ hubStatusTag(status).label }} {{ flow.counts[status] ?? 0 }}
          </el-button>
        </div>
        <ul v-if="flow.alerts.length" class="hub-card__alerts">
          <li v-for="alert in flow.alerts" :key="alert.code">
            {{ alert.message }}
          </li>
        </ul>
        <div
          v-if="flow.enabled && flow.pendingItems.length"
          class="integration-muted hub-card__last"
        >
          {{ heldItemsText(flow) }}
        </div>
        <el-button
          v-if="flow.enabled && flow.pendingRemovals > 0"
          type="warning"
          size="small"
          class="hub-card__approve"
          :disabled="saving === flow.flow"
          @click="approve(flow)"
        >
          确认处理
        </el-button>
      </article>
    </div>
  </section>
</template>

<style lang="scss" scoped>
  .hub-flows {
    min-height: 80px;
  }

  .hub-flows__usage {
    margin-bottom: 8px;
    text-align: right;
    font-size: 13px;
  }

  .hub-warning {
    color: var(--el-color-warning);
    font-weight: 600;
  }

  .hub-card__head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;

    h2 {
      margin: 0;
    }
  }

  .hub-card__poll {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .hub-card__last {
    font-size: 12px;
    line-height: 1.6;
    overflow-wrap: anywhere;

    .el-tag {
      margin-left: 6px;
    }
  }

  .hub-card__counts {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 12px;

    .el-button {
      margin: 0;
    }
  }

  .hub-card__approve {
    align-self: flex-start;
  }

  .hub-card__alerts {
    margin: 0;
    padding: 8px 10px;
    border-radius: 6px;
    background: var(--el-color-warning-light-9);
    font-size: 12px;
    line-height: 1.6;
    overflow-wrap: anywhere;
  }
</style>
