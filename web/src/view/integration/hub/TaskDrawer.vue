<script setup lang="ts">
  import { computed, ref, watch } from 'vue'
  import { getHubTask } from '@/api/integrationHub'
  import type {
    HubAction,
    HubTask,
    HubTaskDetail
  } from '@/types/integrationHub'
  import { formatDateTime, systemLabel } from '../labels'
  import {
    hubErrorLabel,
    hubResultLabel,
    hubStatusTag,
    operatorName,
    isWaiting,
    retryHint,
    stepStates
  } from './hubView'

  defineOptions({ name: 'HubTaskDrawer' })

  const props = defineProps<{ taskId?: number; busy: boolean }>()
  const open = defineModel<boolean>({ required: true })
  const emit = defineEmits<{ action: [name: HubAction, task: HubTask] }>()

  const detail = ref<HubTaskDetail>()
  const loading = ref(false)
  const failed = ref(false)
  let latest = 0

  const steps = computed(() => (detail.value ? stepStates(detail.value) : []))
  const stepNames = computed(
    () =>
      new Map(detail.value?.steps.map((step) => [step.name, step.title]) ?? [])
  )

  // Only the newest request counts: the drawer may have moved on to another
  // task before an older answer arrives.
  async function load() {
    if (!props.taskId) return
    const request = ++latest
    loading.value = true
    failed.value = false
    try {
      const response = await getHubTask(props.taskId)
      if (response.code !== 0) throw new Error(response.msg)
      if (request === latest) detail.value = response.data
    } catch {
      if (request === latest) failed.value = true
    } finally {
      if (request === latest) loading.value = false
    }
  }

  watch([open, () => props.taskId], ([value]) => {
    if (!value) return
    detail.value = undefined
    void load()
  })

  defineExpose({ load })
</script>

<template>
  <el-drawer
    v-model="open"
    title="任务详情"
    size="min(680px, 100%)"
    class="integration-drawer"
  >
    <div v-loading="loading" class="hub-detail">
      <el-alert
        v-if="failed"
        title="任务加载失败，请关闭后重试。"
        type="error"
        :closable="false"
      />
      <template v-if="detail">
        <el-steps
          v-if="steps.length"
          align-center
          class="hub-detail__steps"
          aria-label="步骤进度"
        >
          <el-step
            v-for="(step, index) in steps"
            :key="index"
            :title="step.title"
            :status="step.status"
          />
        </el-steps>
        <el-alert
          v-else
          :title="`流程已不存在，停在步骤：${detail.task.step || '—'}`"
          type="warning"
          :closable="false"
        />
        <el-descriptions :column="1" border>
          <el-descriptions-item label="业务键">
            <span class="integration-mono">{{ detail.task.bizKey }}</span>
          </el-descriptions-item>
          <el-descriptions-item label="状态">
            <el-tag size="small" :type="hubStatusTag(detail.task.status).type">
              {{ hubStatusTag(detail.task.status).label }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="已失败次数">
            {{ detail.task.attempts }}
          </el-descriptions-item>
          <el-descriptions-item label="下次执行">
            {{
              ['pending', 'retrying'].includes(detail.task.status)
                ? formatDateTime(detail.task.nextRunAt)
                : '—'
            }}
          </el-descriptions-item>
          <el-descriptions-item v-if="detail.task.lastErrorCode" label="错误">
            <strong class="integration-block">
              {{ hubErrorLabel(detail.task.lastErrorCode) }}
            </strong>
            <span class="integration-error">
              {{ detail.task.lastErrorMessage }}
            </span>
          </el-descriptions-item>
          <el-descriptions-item label="对应单据">
            <div v-for="link in detail.links" :key="link.ID">
              {{ systemLabel(link.targetSystem) }} {{ link.targetType }} ·
              <span class="integration-mono">
                {{ link.targetNo || link.targetId }}
              </span>
            </div>
            <span v-if="!detail.links.length" class="integration-muted">
              尚未生成
            </span>
          </el-descriptions-item>
        </el-descriptions>

        <div
          v-if="detail.task.status === 'manual' || isWaiting(detail.task)"
          class="hub-detail__actions"
        >
          <template v-if="detail.task.status === 'manual'">
            <el-button
              type="primary"
              :disabled="busy"
              @click="emit('action', 'retry', detail.task)"
            >
              重试
            </el-button>
            <el-button
              :disabled="busy"
              @click="emit('action', 'restart', detail.task)"
            >
              从头重做
            </el-button>
          </template>
          <el-button
            :disabled="busy"
            @click="emit('action', 'ignore', detail.task)"
          >
            忽略
          </el-button>
          <span class="integration-muted">{{ retryHint(detail) }}</span>
        </div>

        <h3>处理日志</h3>
        <p v-if="!detail.logs.length" class="integration-muted">暂无日志</p>
        <el-timeline v-else>
          <el-timeline-item
            v-for="log in detail.logs"
            :key="log.ID"
            :timestamp="formatDateTime(log.createdAt)"
            placement="top"
          >
            <div>
              <strong>{{ hubResultLabel(log.result) }}</strong>
              <span v-if="log.step">
                · {{ stepNames.get(log.step) ?? log.step }}
              </span>
              <span v-if="log.errorCode">
                · {{ hubErrorLabel(log.errorCode) }}
              </span>
              <span v-if="log.operatorId">
                · {{ operatorName(detail, log.operatorId) }}
              </span>
              <span v-if="log.durationMs" class="integration-muted">
                · {{ log.durationMs }} 毫秒
              </span>
            </div>
            <div v-if="log.message" class="hub-detail__message">
              {{ log.message }}
            </div>
          </el-timeline-item>
        </el-timeline>
      </template>
    </div>
  </el-drawer>
</template>

<style lang="scss" scoped>
  .hub-detail {
    min-height: 120px;

    h3 {
      margin: 24px 0 12px;
      font-size: 15px;
      font-weight: 600;
    }

    .el-timeline {
      padding-left: 2px;
    }
  }

  .hub-detail__steps {
    margin-bottom: 20px;
  }

  .hub-detail__actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin-top: 16px;

    .el-button {
      margin: 0;
    }
  }

  .hub-detail__message {
    margin-top: 4px;
    overflow-wrap: anywhere;
  }
</style>
