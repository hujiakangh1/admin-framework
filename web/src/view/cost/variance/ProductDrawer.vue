<script setup lang="ts">
  import { ref, watch } from 'vue'
  import { ElMessage } from 'element-plus'
  import { getCostProduct, saveCostNote } from '@/api/cost'
  import type { CostDetail, CostItem, CostProduct } from '@/types/cost'
  import { formatDateTime } from '../../integration/labels'
  import {
    formatDiff,
    formatMoney,
    formatNumber,
    formatPercent,
    itemLabel,
    itemOwner
  } from './variance'

  const props = defineProps<{
    month: string
    product?: CostProduct
    closed: boolean
  }>()
  const open = defineModel<boolean>({ required: true })
  const emit = defineEmits<{ saved: [] }>()

  const detail = ref<CostDetail>()
  const failed = ref(false)
  const editing = ref<CostItem>()
  const reason = ref('')
  const busy = ref(false)

  async function load(id: number) {
    detail.value = undefined
    failed.value = false
    try {
      const reply = await getCostProduct(id)
      if (props.product?.id !== id) return
      if (reply.code === 0) detail.value = reply.data
      else failed.value = true
    } catch {
      if (props.product?.id === id) failed.value = true
    }
  }
  watch(
    () => open.value && props.product?.id,
    (id) => {
      if (id) load(id)
    },
    { immediate: true }
  )

  function edit(item: CostItem) {
    editing.value = item
    reason.value = item.reason
  }

  async function save() {
    if (!editing.value || !props.product) return
    if (!reason.value.trim()) {
      ElMessage.warning('请填写原因')
      return
    }
    busy.value = true
    try {
      const reply = await saveCostNote({
        month: props.month,
        productCode: props.product.code,
        item: editing.value.item,
        amount: editing.value.amount,
        reason: reason.value
      })
      if (reply.code !== 0) return
      ElMessage.success('已保存')
      editing.value = undefined
      emit('saved')
    } catch {
      ElMessage.error('保存失败，请重试')
    } finally {
      busy.value = false
    }
  }
</script>

<template>
  <el-drawer
    v-model="open"
    :title="product ? `${product.code} ${product.name}` : ''"
    size="min(920px, 100vw)"
  >
    <template v-if="product">
      <p class="cost-line">
        完工 {{ formatNumber(product.output) }}；标准成本
        {{ formatMoney(product.standard) }} 元，实际成本
        {{ formatMoney(product.actual) }} 元，差异
        <strong>{{ formatDiff(product.amount) }}</strong> 元
      </p>
      <el-table :data="product.items" row-key="item">
        <el-table-column label="差异" min-width="120">
          <template #default="{ row }">
            {{ itemLabel(row.item) }}
            <div class="cost-sub">{{ itemOwner(row.item) }}</div>
          </template>
        </el-table-column>
        <el-table-column label="金额（元）" width="130" align="right">
          <template #default="{ row }">
            {{ formatDiff(row.amount) }}
            <div class="cost-sub">{{ formatPercent(row) }}</div>
          </template>
        </el-table-column>
        <el-table-column label="原因" min-width="240">
          <template #default="{ row }">
            <el-tag v-if="row.pending" type="warning" size="small">
              {{ row.reason ? '金额已变，请重新确认' : '待写原因' }}
            </el-tag>
            <div v-if="row.reason" class="cost-reason">{{ row.reason }}</div>
            <div v-if="row.reason" class="cost-sub">
              {{ row.author }} {{ formatDateTime(row.updatedAt) }}
            </div>
            <span v-if="!row.pending && !row.reason" class="cost-sub">
              不用写
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="!closed" label="操作" width="90">
          <template #default="{ row }">
            <el-button
              v-if="row.needsReason || row.reason"
              type="primary"
              link
              @click="edit(row)"
            >
              {{ row.reason ? '修改' : '写原因' }}
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <h3 class="cost-heading">材料</h3>
      <el-alert
        v-if="failed"
        title="明细加载失败。数据可能已重新上传，请刷新页面。"
        type="error"
        :closable="false"
      />
      <template v-else>
        <el-table
          v-loading="!detail"
          :data="detail?.materials ?? []"
          row-key="code"
        >
          <el-table-column label="物料" min-width="150">
            <template #default="{ row }">
              {{ row.name }}
              <div class="cost-sub">{{ row.code }}</div>
            </template>
          </el-table-column>
          <el-table-column label="标准用量" min-width="100" align="right">
            <template #default="{ row }">
              {{ formatNumber(row.stdQty) }} {{ row.unit }}
            </template>
          </el-table-column>
          <el-table-column label="实际用量" min-width="100" align="right">
            <template #default="{ row }">
              {{ formatNumber(row.actualQty) }} {{ row.unit }}
            </template>
          </el-table-column>
          <el-table-column label="标准单价" min-width="90" align="right">
            <template #default="{ row }">
              {{ formatNumber(row.stdPrice) }}
            </template>
          </el-table-column>
          <el-table-column label="实际金额" min-width="110" align="right">
            <template #default="{ row }">
              {{ formatMoney(row.actual) }}
            </template>
          </el-table-column>
          <el-table-column label="用量差" min-width="110" align="right">
            <template #default="{ row }">{{ formatDiff(row.usage) }}</template>
          </el-table-column>
          <el-table-column label="价格差" min-width="110" align="right">
            <template #default="{ row }">{{ formatDiff(row.price) }}</template>
          </el-table-column>
        </el-table>
        <template v-if="detail">
          <h3 class="cost-heading">工时和费用</h3>
          <p class="cost-line">
            标准工时 {{ formatNumber(detail.stdHours) }} 小时，实际
            {{ formatNumber(detail.actualHours) }} 小时。
          </p>
          <p class="cost-line">
            人工：标准每小时 {{ formatNumber(detail.laborRate) }} 元，实际合计
            {{ formatMoney(detail.actualLabor) }} 元。
          </p>
          <p class="cost-line">
            制造费用：标准每小时
            {{ formatNumber(detail.overheadRate) }} 元，实际合计
            {{ formatMoney(detail.actualOverhead) }} 元。
          </p>
        </template>
      </template>
    </template>

    <el-dialog
      :model-value="Boolean(editing)"
      :title="editing ? `${itemLabel(editing.item)}差异的原因` : ''"
      width="min(480px, 94vw)"
      append-to-body
      @update:model-value="editing = undefined"
    >
      <p v-if="editing">
        差异 {{ formatDiff(editing.amount) }} 元（{{ formatPercent(editing) }}）
      </p>
      <el-input
        v-model="reason"
        type="textarea"
        :rows="4"
        maxlength="500"
        show-word-limit
        aria-label="原因"
        placeholder="为什么会有这个差异，准备怎么处理。设计变更造成的请写明变更单号"
      />
      <template #footer>
        <el-button @click="editing = undefined">取消</el-button>
        <el-button type="primary" :loading="busy" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </el-drawer>
</template>
