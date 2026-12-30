<script setup lang="ts">
  import { computed, onMounted, reactive, ref, watch } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import {
    closeCostMonth,
    exportCost,
    getCostLimits,
    getCostMonth,
    getCostTemplate,
    importCost,
    reopenCostMonth,
    saveCostLimits
  } from '@/api/cost'
  import type { CostItem, CostMonth, CostProduct } from '@/types/cost'
  import { saveFile } from '@/utils/excelDownload'
  import { formatDateTime } from '../../integration/labels'
  import { beijingToday, lastMonth } from '../../rd/rdView'
  import ProductDrawer from './ProductDrawer.vue'
  import {
    filterProducts,
    formatDiff,
    formatMoney,
    formatNumber,
    formatPercent,
    itemKeys,
    itemLabel,
    itemOwner,
    type Show
  } from './variance'
  import '../../integration/integration.scss'

  defineOptions({ name: 'CostVariance' })

  const pageSize = 20

  const month = ref(lastMonth())
  const view = ref<CostMonth>()
  const failed = ref(false)
  const busy = ref(false)
  const problems = ref('')
  const picker = ref<HTMLInputElement>()

  const show = ref<Show>('all')
  const item = ref('')
  const keyword = ref('')
  const page = ref(1)
  const openedCode = ref('')
  const drawer = ref(false)

  const limits = reactive({ percent: 5, minAmount: 1000 })
  const limiting = ref(false)

  const rows = computed(() =>
    filterProducts(
      view.value?.products ?? [],
      show.value,
      item.value,
      keyword.value
    )
  )
  const shown = computed(() =>
    rows.value.slice((page.value - 1) * pageSize, page.value * pageSize)
  )
  const opened = computed(() =>
    view.value?.products.find((one) => one.code === openedCode.value)
  )
  watch([show, item, keyword], () => (page.value = 1))

  const notEnded = (day: Date) =>
    `${day.getFullYear()}-${String(day.getMonth() + 1).padStart(2, '0')}` >=
    beijingToday().slice(0, 7)

  async function load() {
    const asked = month.value
    try {
      const reply = await getCostMonth(asked)
      if (asked !== month.value) return
      if (reply.code !== 0) throw new Error()
      view.value = reply.data
      failed.value = false
    } catch {
      if (asked !== month.value) return
      view.value = undefined
      failed.value = true
    }
  }

  function change() {
    view.value = undefined
    problems.value = ''
    drawer.value = false
    page.value = 1
    show.value = 'all'
    load()
  }

  function goTo(other: string) {
    month.value = other
    change()
  }

  async function run(action: () => Promise<unknown>, message: string) {
    busy.value = true
    try {
      await action()
    } catch (error) {
      ElMessage.error((error as Error).message || message)
    } finally {
      busy.value = false
    }
  }

  const template = () =>
    run(
      async () => saveFile(await getCostTemplate(month.value)),
      '下载失败，请重试'
    )
  const download = () =>
    run(async () => saveFile(await exportCost(month.value)), '导出失败，请重试')

  async function choose() {
    if (view.value?.importedAt) {
      try {
        await ElMessageBox.confirm(
          '新文件会替换这个月的全部数据。金额没有变的差异，原因会保留；金额变了的要重新确认。',
          `重新上传 ${month.value}`,
          {
            confirmButtonText: '选择文件',
            cancelButtonText: '取消',
            type: 'warning'
          }
        )
      } catch {
        return
      }
    }
    picker.value?.click()
  }

  async function upload(event: Event) {
    const input = event.target as HTMLInputElement
    const file = input.files?.[0]
    input.value = '' // so the same file can be chosen again
    if (!file) return
    const target = month.value
    problems.value = ''
    busy.value = true
    try {
      const reply = await importCost(target, file)
      if (target !== month.value) return
      if (reply.code !== 0) {
        problems.value = reply.msg
        return
      }
      ElMessage.success('已上传')
      await load()
      show.value = view.value?.pending ? 'pending' : 'all'
    } catch {
      problems.value = '上传失败，请检查网络后重试。'
    } finally {
      busy.value = false
    }
  }

  async function close() {
    try {
      await ElMessageBox.confirm(
        '完成后不能再上传数据和修改原因。需要更正时可以重新打开。',
        `完成 ${month.value}`,
        { confirmButtonText: '完成', cancelButtonText: '取消' }
      )
    } catch {
      return
    }
    await run(async () => {
      const reply = await closeCostMonth(month.value)
      if (reply.code === 0) ElMessage.success('已完成')
      await load()
    }, '操作失败，请重试')
  }

  async function reopen() {
    let reason = ''
    try {
      const answer = await ElMessageBox.prompt(
        '重新打开后可以上传数据和修改原因。',
        `重新打开 ${month.value}`,
        {
          confirmButtonText: '重新打开',
          cancelButtonText: '取消',
          inputPlaceholder: '为什么要重新打开',
          inputValidator: (value) =>
            Boolean(value?.trim()) && value.length <= 500
              ? true
              : '请填写原因，最多 500 个字'
        }
      )
      reason = (answer as { value: string }).value
    } catch {
      return
    }
    await run(async () => {
      const reply = await reopenCostMonth(month.value, reason)
      if (reply.code === 0) ElMessage.success('已重新打开')
      await load()
    }, '操作失败，请重试')
  }

  const startLimiting = () =>
    run(async () => {
      const reply = await getCostLimits()
      if (reply.code !== 0) return
      Object.assign(limits, reply.data)
      limiting.value = true
    }, '加载失败，请重试')

  const saveLimits = () =>
    run(async () => {
      const reply = await saveCostLimits({
        percent: limits.percent ?? 0,
        minAmount: limits.minAmount ?? 0
      })
      if (reply.code !== 0) return
      ElMessage.success('已保存')
      limiting.value = false
      await load()
    }, '保存失败，请重试')

  function openProduct(product: CostProduct) {
    openedCode.value = product.code
    drawer.value = true
  }

  const amountOf = (product: CostProduct, key: string) =>
    product.items.find((one) => one.item === key) as CostItem

  onMounted(load)
</script>

<template>
  <div class="integration-page cost-page">
    <div class="integration-heading">
      <h1>标准成本对比</h1>
      <p>
        每月实际成本算完后上传数据，看实际比标准多在哪里。正数是超支，负数是节约。这里只做分析，不会修改金蝶。
      </p>
    </div>

    <div class="gva-table-box">
      <div class="integration-toolbar">
        <div class="integration-toolbar__actions cost-wrap">
          <el-date-picker
            v-model="month"
            type="month"
            value-format="YYYY-MM"
            :clearable="false"
            :disabled="busy"
            :disabled-date="notEnded"
            aria-label="月份"
            style="width: 140px"
            @change="change"
          />
          <template v-if="view && !view.closedAt">
            <el-button :disabled="busy" @click="template">下载模板</el-button>
            <el-button
              :type="view.importedAt ? 'default' : 'primary'"
              :loading="busy"
              @click="choose"
            >
              {{ view.importedAt ? '重新上传' : '上传数据' }}
            </el-button>
          </template>
          <el-button v-if="view?.importedAt" :disabled="busy" @click="download">
            导出 Excel
          </el-button>
          <el-button :disabled="busy" @click="startLimiting">界限</el-button>
        </div>
        <template v-if="view?.importedAt">
          <el-button v-if="view.closedAt" :disabled="busy" @click="reopen">
            重新打开
          </el-button>
          <el-button
            v-else
            type="primary"
            :disabled="busy || view.pending > 0"
            @click="close"
          >
            完成本月
          </el-button>
        </template>
        <input
          ref="picker"
          type="file"
          accept=".xlsx"
          hidden
          aria-label="选择成本数据文件"
          @change="upload"
        />
      </div>

      <el-alert
        v-if="failed"
        title="加载失败，请重新选择月份。"
        type="error"
        :closable="false"
        class="integration-alert"
      />
      <el-alert
        v-if="problems"
        type="error"
        class="integration-alert"
        @close="problems = ''"
      >
        <div class="cost-problems">{{ problems }}</div>
      </el-alert>
      <el-alert
        v-if="view?.others.length"
        type="warning"
        :closable="false"
        class="integration-alert"
      >
        这些月份还有差异没有写原因：
        <el-button
          v-for="other in view.others"
          :key="other"
          type="primary"
          link
          @click="goTo(other)"
        >
          {{ other }}
        </el-button>
      </el-alert>

      <el-empty
        v-if="view && !view.importedAt"
        :description="`${view.month} 还没有数据。先下载模板，填好后上传。`"
      />

      <template v-if="view?.importedAt">
        <p class="cost-sub">
          {{ view.fileName }}，{{ formatDateTime(view.importedAt) }} 上传；{{
            view.closedAt
              ? `${formatDateTime(view.closedAt)} 完成`
              : view.pending
                ? `还有 ${view.pending} 条差异要写原因`
                : '原因都已写完，可以完成本月'
          }}
        </p>
        <div class="cost-cards">
          <div class="cost-card">
            <span>总差异</span>
            <strong>{{ formatDiff(view.amount) }}</strong>
            <span class="cost-sub">
              标准 {{ formatMoney(view.standard) }}，实际
              {{ formatMoney(view.actual) }}
            </span>
          </div>
          <div v-for="one in view.items" :key="one.item" class="cost-card">
            <span>{{ itemLabel(one.item) }}</span>
            <strong>{{ formatDiff(one.amount) }}</strong>
            <span class="cost-sub">
              {{ formatPercent(one) }}，{{ itemOwner(one.item) }}
            </span>
          </div>
        </div>
        <p class="cost-sub">
          单位：元。差异率超过 {{ view.percent }}% 并且金额超过
          {{ formatMoney(view.minAmount) }}
          元的要写原因。设计变更造成的用量变化也算在“材料用量”里，写原因时请注明。
          半成品的差异会在用它的产品里再算一次，所以合计不能直接和总账核对。
        </p>

        <div class="integration-toolbar">
          <div class="integration-toolbar__actions cost-wrap">
            <el-radio-group v-model="show" aria-label="显示哪些产品">
              <el-radio-button value="all">全部</el-radio-button>
              <el-radio-button value="large">超过界限</el-radio-button>
              <el-radio-button value="pending">待写原因</el-radio-button>
            </el-radio-group>
            <el-select
              v-if="show !== 'all'"
              v-model="item"
              aria-label="差异项目"
              style="width: 130px"
            >
              <el-option label="全部项目" value="" />
              <el-option
                v-for="key in itemKeys"
                :key="key"
                :label="itemLabel(key)"
                :value="key"
              />
            </el-select>
            <el-input
              v-model="keyword"
              clearable
              placeholder="产品编码或名称"
              aria-label="产品编码或名称"
              style="width: 200px"
            />
          </div>
        </div>
        <el-table :data="shown" row-key="id" empty-text="没有符合的产品">
          <el-table-column label="产品" min-width="140" fixed>
            <template #default="{ row }">
              <el-button type="primary" link @click="openProduct(row)">
                {{ row.name }}
              </el-button>
              <div class="cost-sub">{{ row.code }}</div>
            </template>
          </el-table-column>
          <el-table-column label="完工数量" min-width="90" align="right">
            <template #default="{ row }">
              {{ formatNumber(row.output) }}
            </template>
          </el-table-column>
          <el-table-column label="总差异" min-width="110" align="right">
            <template #default="{ row }">
              <strong>{{ formatDiff(row.amount) }}</strong>
            </template>
          </el-table-column>
          <el-table-column
            v-for="key in itemKeys"
            :key="key"
            :label="itemLabel(key)"
            min-width="112"
            align="right"
          >
            <template #default="{ row }">
              {{ formatDiff(amountOf(row, key).amount) }}
              <div>
                <el-tag
                  v-if="amountOf(row, key).pending"
                  type="warning"
                  size="small"
                >
                  待写原因
                </el-tag>
                <el-tag
                  v-else-if="amountOf(row, key).needsReason"
                  type="success"
                  size="small"
                >
                  已写原因
                </el-tag>
              </div>
            </template>
          </el-table-column>
        </el-table>
        <div class="gva-pagination">
          <el-pagination
            v-model:current-page="page"
            :page-size="pageSize"
            :total="rows.length"
            layout="total, prev, pager, next"
          />
        </div>
      </template>
    </div>

    <ProductDrawer
      v-model="drawer"
      :month="month"
      :product="opened"
      :closed="Boolean(view?.closedAt)"
      @saved="load"
    />

    <el-dialog
      v-model="limiting"
      title="哪些差异要写原因"
      width="min(460px, 94vw)"
    >
      <el-form label-width="110px">
        <el-form-item label="差异率超过">
          <el-input-number
            v-model="limits.percent"
            :min="0"
            :max="1000"
            :precision="2"
            :controls="false"
          />
          <span class="integration-hint">%</span>
        </el-form-item>
        <el-form-item label="并且金额超过">
          <el-input-number
            v-model="limits.minAmount"
            :min="0"
            :max="1000000000"
            :precision="2"
            :controls="false"
          />
          <span class="integration-hint">元</span>
        </el-form-item>
      </el-form>
      <p class="cost-sub">
        两个条件都满足才要写原因，超支和节约都算。保存后也用于还没有完成的月份。
      </p>
      <template #footer>
        <el-button @click="limiting = false">取消</el-button>
        <el-button type="primary" :loading="busy" @click="saveLimits">
          保存
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style lang="scss">
  .cost-sub {
    color: var(--el-text-color-secondary);
    font-size: 12px;
    line-height: 1.6;
  }

  .cost-heading {
    margin: 24px 0 8px;
    font-size: 15px;
    font-weight: 600;
  }

  .cost-line {
    margin: 0 0 8px;
  }

  .cost-reason {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .cost-problems {
    white-space: pre-line;
    line-height: 1.7;
  }

  .cost-wrap {
    flex-wrap: wrap;

    .el-button + .el-button {
      margin-left: 0;
    }
  }

  .cost-cards {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(130px, 1fr));
    gap: 12px;
    margin: 12px 0;
  }

  .cost-card {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 12px;
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 6px;
    font-variant-numeric: tabular-nums;

    strong {
      font-size: 18px;
    }
  }

  .cost-page .el-table {
    font-variant-numeric: tabular-nums;
  }
</style>
