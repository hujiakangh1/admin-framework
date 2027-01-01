<script setup lang="ts">
  import { ref, watch } from 'vue'
  import { getShortage } from '@/api/shortage'
  import type {
    ShortageAllocation,
    ShortageKey,
    ShortageLine
  } from '@/types/shortage'
  import {
    describeEvidence,
    describePlace,
    evidenceName,
    formatQty
  } from './shortage'

  const props = defineProps<{ target?: ShortageKey; baseDate: string }>()
  const open = defineModel<boolean>({ required: true })

  const line = ref<ShortageLine>()
  const problem = ref('')

  async function load(key: ShortageKey) {
    line.value = undefined
    problem.value = ''
    let found: ShortageLine | undefined
    let message = '加载失败，请重试'
    try {
      const reply = await getShortage(key)
      if (reply.code === 0) found = reply.data
      else message = reply.msg || message
    } catch {
      // the message says it
    }
    if (props.target !== key) return
    line.value = found
    problem.value = found ? '' : message
  }
  watch(
    () => (open.value ? props.target : undefined),
    (key) => key && load(key),
    { immediate: true }
  )

  const origin = (one: ShortageAllocation) =>
    one.kind === 'stock' ? '可用库存' : '采购在途'
</script>

<template>
  <el-drawer
    v-model="open"
    :title="line ? `${line.order} 缺 ${line.materialName}` : '缺料依据'"
    size="min(760px, 100vw)"
  >
    <el-alert
      v-if="problem"
      :title="problem"
      type="error"
      :closable="false"
      class="integration-alert"
    />
    <div v-else v-loading="!line" class="shortage-detail">
      <template v-if="line">
        <p class="shortage-line">
          产品 {{ line.product }} {{ line.productName }}；物料
          {{ line.material }} {{ line.materialName }}；用料清单
          {{ line.list }} 第 {{ line.line }} 行
        </p>
        <p class="shortage-line">
          需求日期 {{ line.needDate }}
          <el-tag v-if="line.overdue" type="danger" size="small">已逾期</el-tag>
        </p>
        <dl class="shortage-sums">
          <div>
            <dt>应发</dt>
            <dd>{{ formatQty(line.required) }}</dd>
          </div>
          <div>
            <dt>已领</dt>
            <dd>{{ formatQty(line.issued) }}</dd>
          </div>
          <div>
            <dt>未领需求</dt>
            <dd>{{ formatQty(line.demand) }}</dd>
          </div>
          <div>
            <dt>已分配</dt>
            <dd>{{ formatQty(line.allocated) }}</dd>
          </div>
          <div class="shortage-sums__short">
            <dt>缺料</dt>
            <dd>{{ formatQty(line.short, line.unit) }}</dd>
          </div>
        </dl>

        <h3 class="shortage-heading">已分配的供应</h3>
        <el-table :data="line.allocations ?? []" empty-text="没有分配到供应">
          <el-table-column label="来源" width="100">
            <template #default="{ row }">{{ origin(row) }}</template>
          </el-table-column>
          <el-table-column label="单据或位置" min-width="200">
            <template #default="{ row }">
              {{
                row.number
                  ? `${row.number} 第 ${row.line} 行`
                  : describePlace(row)
              }}
            </template>
          </el-table-column>
          <el-table-column label="到货日期" width="120">
            <template #default="{ row }">{{ row.date || '—' }}</template>
          </el-table-column>
          <el-table-column label="数量" width="110" align="right">
            <template #default="{ row }">{{ formatQty(row.qty) }}</template>
          </el-table-column>
        </el-table>

        <h3 class="shortage-heading">原因和依据</h3>
        <p v-if="!line.reasons?.length" class="shortage-sub">不缺料。</p>
        <section
          v-for="reason in line.reasons ?? []"
          :key="reason.code"
          class="shortage-reason"
        >
          <p class="shortage-line">
            <el-tag :type="reason.primary ? 'danger' : 'info'" size="small">
              {{ reason.primary ? '主要原因' : '次要原因' }}
            </el-tag>
            <strong>{{ reason.name }}</strong>
            <span
              v-if="reason.code !== 'unknown' && reason.covers"
              class="shortage-sub"
            >
              能解释其中 {{ formatQty(reason.covers, line.unit) }}
            </span>
          </p>
          <ul v-if="reason.evidence?.length">
            <li v-for="(one, index) in reason.evidence" :key="index">
              {{ evidenceName(one.kind) }}
              <span class="integration-mono">
                {{ one.number || '（无单据号）' }}
              </span>
              {{ one.line ? `第 ${one.line} 行` : '' }}
              <span class="shortage-sub">
                {{ describeEvidence(one, line.unit, baseDate) }}
              </span>
            </li>
          </ul>
          <p v-else class="shortage-sub">没有查到单据依据。</p>
          <p class="shortage-line">建议：{{ reason.advice }}</p>
        </section>
      </template>
    </div>
  </el-drawer>
</template>
