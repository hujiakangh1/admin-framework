<script setup lang="ts">
  import { onBeforeUnmount, onMounted, ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import { getHubFlows, runHubFlow, updateHubFlow } from '@/api/integrationHub'
  import type { HubFlow, HubOverview } from '@/types/integrationHub'
  import { formatDateTime, intervalLabel, runStatusTag } from '../labels'
  import { startAutoRefresh } from '../sync/autoSync'
  import { hubStatusTag, usageText } from './hubView'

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
  let stopRefresh: (() => void) | undefined
  let unmounted = false

  // Resolves false when the flows could not be loaded.
  async function load() {
    loading.value = !overview.value
    try {
      const response = await getHubFlows()
      if (response.code !== 0) throw new Error(response.msg)
      overview.value = response.data
      failed.value = false
      emit('loaded', response.data)
      return true
    } catch {
      failed.value = true
      return false
    } finally {
      loading.value = false
    }
  }

  // Refreshing starts after a successful load and stops at a failed one, so a
  // missing permission shows one error instead of one every minute.
  async function start() {
    stopRefresh?.()
    stopRefresh = undefined
    if ((await load()) && !unmounted) {
      stopRefresh = startAutoRefresh(load, REFRESH_MS)
    }
  }

  // Runs one change and reloads. The request layer shows a rejected request.
  async function change(
    flow: HubFlow,
    send: () => Promise<{ code: number }>,
    message: string
  ) {
    saving.value = flow.flow
    try {
      if ((await send()).code !== 0) return false
      ElMessage.success(message)
      await load()
      return true
    } catch {
      return false
    } finally {
      saving.value = undefined
    }
  }

  const save = (flow: HubFlow, enabled: boolean, intervalMinutes: number) =>
    change(
      flow,
      () => updateHubFlow({ flow: flow.flow, enabled, intervalMinutes }),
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
          '开启后系统会自动处理任务，可能在金蝶新增或修改单据。请确认已完成联调和映射配置。',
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

  onMounted(start)
  onBeforeUnmount(() => {
    unmounted = true
    stopRefresh?.()
  })

  defineExpose({ load })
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
      <el-button link type="primary" @click="start">重试</el-button>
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
            :type="
              flow.counts[status] ? hubStatusTag(status).type : 'default'
            "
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

  .hub-card__alerts {
    margin: 0;
    padding: 8px 10px 8px 24px;
    border-radius: 6px;
    background: var(--el-color-warning-light-9);
    font-size: 12px;
    line-height: 1.6;
    overflow-wrap: anywhere;
  }
</style>
