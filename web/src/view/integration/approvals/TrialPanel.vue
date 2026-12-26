<script setup lang="ts">
  import { computed, ref, watch } from 'vue'
  import { ElMessage } from 'element-plus'
  import {
    getRecentApprovals,
    runApprovalTrial
  } from '@/api/integrationApproval'
  import type {
    ApprovalConfig,
    ApprovalTrial,
    RecentApproval
  } from '@/types/integrationApproval'
  import { formatDateTime } from '../labels'

  // config is what would be saved now, so an unsaved form can be tried.
  const props = defineProps<{ approvalCode: string; config: ApprovalConfig }>()

  const recent = ref<RecentApproval[]>()
  const instanceCode = ref('')
  const loading = ref(false)
  const running = ref(false)
  const trial = ref<ApprovalTrial>()
  const triedConfig = ref('')
  // Replies for an earlier approval code are dropped.
  let generation = 0

  const outdated = computed(
    () =>
      Boolean(trial.value) && triedConfig.value !== JSON.stringify(props.config)
  )

  watch(
    () => props.approvalCode,
    () => {
      generation += 1
      recent.value = undefined
      instanceCode.value = ''
      trial.value = undefined
      loading.value = false
      running.value = false
    }
  )

  // Runs a request and reports whether its reply is still wanted.
  async function current<T>(
    busy: typeof loading,
    run: () => Promise<{ code: number; data: T }>,
    done: (_data: T) => void
  ) {
    const mine = generation
    busy.value = true
    try {
      const response = await run()
      if (mine === generation && response.code === 0) done(response.data)
    } catch {
      if (mine === generation) ElMessage.error('请求失败，请重试')
    } finally {
      if (mine === generation) busy.value = false
    }
  }

  const loadRecent = () =>
    current(
      loading,
      () => getRecentApprovals(props.approvalCode),
      (list) => {
        recent.value = list
        const known = list.some(
          (item) => item.instanceCode === instanceCode.value
        )
        if (!known) instanceCode.value = list[0]?.instanceCode ?? ''
      }
    )

  const run = () => {
    const config = JSON.stringify(props.config)
    return current(
      running,
      () =>
        runApprovalTrial({
          approvalCode: props.approvalCode,
          instanceCode: instanceCode.value,
          config: JSON.parse(config)
        }),
      (result) => {
        trial.value = result
        triedConfig.value = config
      }
    )
  }

  // A result must not be read as the result of another approval.
  watch(instanceCode, () => {
    trial.value = undefined
  })

  const place = (row: number) => (row === 0 ? '表头' : `第 ${row} 行`)
</script>

<template>
  <section class="approval-trial">
    <h3>试算</h3>
    <p class="integration-muted">
      用一张已通过的审批，看将要写入金蝶的内容和缺少的资料。只读取，不会写入金蝶；结果不保存。
    </p>
    <div class="approval-trial__bar">
      <el-button
        v-if="!recent"
        :loading="loading"
        :disabled="!approvalCode"
        @click="loadRecent"
      >
        选择审批
      </el-button>
      <template v-else>
        <el-select
          v-model="instanceCode"
          :disabled="running"
          placeholder="最近 90 天没有已通过的审批"
          aria-label="试算的审批"
          style="width: 380px"
        >
          <el-option
            v-for="item in recent"
            :key="item.instanceCode"
            :label="`${item.serialNumber || item.instanceCode} · ${formatDateTime(item.endedAt)}`"
            :value="item.instanceCode"
          />
        </el-select>
        <el-button
          type="primary"
          :loading="running"
          :disabled="!instanceCode"
          @click="run"
        >
          试算
        </el-button>
        <el-button link type="primary" :loading="loading" @click="loadRecent">
          刷新列表
        </el-button>
      </template>
    </div>
    <template v-if="trial">
      <el-alert
        v-if="outdated"
        title="配置已改动，请重新试算。下面是改动前的结果。"
        type="info"
        :closable="false"
      />
      <el-alert
        v-if="trial.problems.length"
        :title="`有 ${trial.problems.length} 处要处理`"
        type="warning"
        :closable="false"
      >
        <ul class="approval-trial__problems">
          <li v-for="problem in trial.problems" :key="problem.message">
            {{ problem.message }}
          </li>
        </ul>
      </el-alert>
      <el-alert
        v-else
        title="可以生成"
        description="基础资料都找到了。金蝶保存时还会做自己的校验，所以上线前仍要在测试账套核对一次。"
        type="success"
        :closable="false"
      />
      <el-table :data="trial.lines" size="small" max-height="360">
        <el-table-column label="位置" width="80">
          <template #default="{ row }">{{ place(row.row) }}</template>
        </el-table-column>
        <el-table-column label="金蝶字段" min-width="220">
          <template #default="{ row }">
            {{ row.title }}
            <span class="integration-mono integration-muted">{{
              row.key
            }}</span>
          </template>
        </el-table-column>
        <el-table-column label="写入的值" prop="value" min-width="200" />
        <el-table-column label="飞书内容" min-width="160">
          <template #default="{ row }">{{ row.from || '—' }}</template>
        </el-table-column>
      </el-table>
    </template>
  </section>
</template>

<style scoped lang="scss">
  .approval-trial {
    display: flex;
    flex-direction: column;
    gap: 12px;
    margin-top: 20px;
    padding-top: 16px;
    border-top: 1px solid var(--el-border-color-lighter);

    h3,
    p {
      margin: 0;
    }

    h3 {
      font-size: 15px;
      font-weight: 600;
    }
  }

  .approval-trial__bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }

  .approval-trial__problems {
    margin: 4px 0 0;
    padding-left: 18px;
    line-height: 1.7;
  }
</style>
