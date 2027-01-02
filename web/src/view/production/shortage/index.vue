<script setup lang="ts">
  import { computed, onMounted, ref, watch } from 'vue'
  import { ElMessage } from 'element-plus'
  import { getShortages, refreshShortages } from '@/api/shortage'
  import type { ShortageKey, ShortageList } from '@/types/shortage'
  import { formatDateTime } from '../../integration/labels'
  import AskPanel from './AskPanel.vue'
  import LineDrawer from './LineDrawer.vue'
  import { formatQty, mainReason, otherReasons, reasonNames } from './shortage'
  import '../../integration/integration.scss'

  defineOptions({ name: 'ProductionShortage' })

  const pageSize = 20
  const periods = [
    { value: '14', label: '未来两周' },
    { value: '30', label: '未来 30 天' },
    { value: 'all', label: '全部' },
    { value: 'dates', label: '自选日期' }
  ]

  const period = ref('14')
  const dates = ref<[string, string] | null>(null)
  const order = ref('')
  const reason = ref('')
  const page = ref(1)

  const view = ref<ShortageList>()
  const orders = ref<string[]>([])
  const problem = ref('')
  const loading = ref(false)
  const refreshing = ref(false)
  let latest = 0

  const opened = ref<ShortageKey>()
  const drawer = ref(false)

  const isDemo = computed(() => view.value?.source === 'mock')

  async function load() {
    const mine = ++latest
    loading.value = true
    let found: ShortageList | undefined
    let message = '加载失败，请检查网络后重试'
    try {
      const days = Number(period.value)
      const reply = await getShortages({
        days: days || undefined,
        from: period.value === 'dates' ? dates.value?.[0] : undefined,
        to: period.value === 'dates' ? dates.value?.[1] : undefined,
        order: order.value || undefined,
        reason: reason.value || undefined,
        page: page.value,
        pageSize
      })
      if (reply.code === 0) found = reply.data
      else message = reply.msg || message
    } catch {
      // the message says it
    }
    if (mine !== latest) return
    loading.value = false
    view.value = found
    problem.value = found ? '' : message
    if (found && !order.value) orders.value = found.byOrder.map((o) => o.order)
  }

  function search() {
    page.value = 1
    load()
  }
  watch([period, dates, order, reason], () => {
    if (period.value !== 'dates' || dates.value) search()
  })

  async function refresh() {
    refreshing.value = true
    try {
      const reply = await refreshShortages()
      if (reply.code === 0) {
        ElMessage.success('数据已更新')
        await load()
      } else ElMessage.error(reply.msg || '刷新失败，请重试')
    } catch {
      ElMessage.error('刷新失败，请重试')
    } finally {
      refreshing.value = false
    }
  }

  function openLine({ order, list, line }: ShortageKey) {
    opened.value = { order, list, line }
    drawer.value = true
  }

  onMounted(load)
</script>

<template>
  <div class="integration-page shortage-page">
    <div class="integration-heading shortage-title">
      <div>
        <h1>
          缺料分析
          <el-tag v-if="view" :type="isDemo ? 'warning' : 'success'">
            {{ isDemo ? '模拟数据' : '金蝶（只读）' }}
          </el-tag>
        </h1>
        <p>
          按需求日期先后分配库存和采购在途，算出哪些生产订单会缺料、为什么缺。这里只查询，不会修改金蝶。
        </p>
      </div>
      <div v-if="view" class="shortage-title__data">
        <span class="shortage-sub">
          基准日 {{ view.baseDate }}，{{ formatDateTime(view.loadedAt) }}
          读取
        </span>
        <el-button :loading="refreshing" @click="refresh">刷新数据</el-button>
      </div>
    </div>

    <div class="shortage-layout">
      <div class="shortage-columns">
        <div class="gva-table-box shortage-main">
          <div class="shortage-cards">
            <div class="shortage-card">
              <span>缺料订单</span>
              <strong>{{ view ? view.summary.orders : '—' }}</strong>
            </div>
            <div class="shortage-card">
              <span>缺料物料</span>
              <strong>{{ view ? view.summary.materials : '—' }}</strong>
            </div>
            <div class="shortage-card">
              <span>最早影响日期</span>
              <strong>{{ view?.summary.earliest || '—' }}</strong>
              <span v-if="view?.overdue" class="integration-error">
                {{ view.overdue }} 条已逾期
              </span>
            </div>
          </div>

          <div class="integration-toolbar">
            <div class="integration-toolbar__actions shortage-wrap">
              <el-radio-group v-model="period" aria-label="需求日期">
                <el-radio-button
                  v-for="one in periods"
                  :key="one.value"
                  :value="one.value"
                >
                  {{ one.label }}
                </el-radio-button>
              </el-radio-group>
              <div v-if="period === 'dates'" class="shortage-dates">
                <el-date-picker
                  v-model="dates"
                  type="daterange"
                  value-format="YYYY-MM-DD"
                  start-placeholder="需求日期从"
                  end-placeholder="到"
                />
              </div>
              <el-select
                v-model="order"
                filterable
                allow-create
                default-first-option
                clearable
                value-on-clear=""
                placeholder="全部订单"
                aria-label="生产订单"
                style="width: 170px"
              >
                <el-option
                  v-for="one in orders"
                  :key="one"
                  :label="one"
                  :value="one"
                />
              </el-select>
              <el-select
                v-model="reason"
                clearable
                value-on-clear=""
                placeholder="全部原因"
                aria-label="原因"
                style="width: 130px"
              >
                <el-option
                  v-for="(name, code) in reasonNames"
                  :key="code"
                  :label="name"
                  :value="code"
                />
              </el-select>
            </div>
          </div>

          <el-alert
            v-if="problem"
            type="error"
            :closable="false"
            class="integration-alert"
          >
            {{ problem }}
            <el-button type="primary" link @click="load">重试</el-button>
          </el-alert>
          <template v-else>
            <el-table
              v-loading="loading"
              :data="view?.lines ?? []"
              :empty-text="view ? view.note || '没有缺料' : ' '"
              class="shortage-lines"
              @row-click="openLine"
            >
              <el-table-column label="生产订单" min-width="150">
                <template #default="{ row }">
                  <el-button type="primary" link @click.stop="openLine(row)">
                    {{ row.order }}
                  </el-button>
                  <div class="shortage-sub">{{ row.productName }}</div>
                </template>
              </el-table-column>
              <el-table-column label="物料" min-width="110">
                <template #default="{ row }">
                  {{ row.materialName }}
                  <div class="shortage-sub">{{ row.material }}</div>
                </template>
              </el-table-column>
              <el-table-column label="需求日期" width="124">
                <template #default="{ row }">
                  <span class="shortage-code">{{ row.needDate }}</span>
                  <div v-if="row.overdue">
                    <el-tag type="danger" size="small">已逾期</el-tag>
                  </div>
                </template>
              </el-table-column>
              <el-table-column label="需求" width="68" align="right">
                <template #default="{ row }">
                  {{ formatQty(row.demand) }}
                </template>
              </el-table-column>
              <el-table-column label="已分配" width="76" align="right">
                <template #default="{ row }">
                  {{ formatQty(row.allocated) }}
                </template>
              </el-table-column>
              <el-table-column label="缺料" width="90" align="right">
                <template #default="{ row }">
                  <strong>{{ formatQty(row.short, row.unit) }}</strong>
                </template>
              </el-table-column>
              <el-table-column label="原因" min-width="120">
                <template #default="{ row }">
                  {{ mainReason(row)?.name }}
                  <div v-if="otherReasons(row).length" class="shortage-sub">
                    次要：{{
                      otherReasons(row)
                        .map((one) => one.name)
                        .join('、')
                    }}
                  </div>
                </template>
              </el-table-column>
            </el-table>
            <div class="gva-pagination">
              <el-pagination
                v-model:current-page="page"
                :page-size="pageSize"
                :total="view?.total ?? 0"
                layout="total, prev, pager, next"
                @current-change="load"
              />
            </div>
            <p class="shortage-sub">
              点开一行可以看分配过程、单据依据和处理建议。上面三个数字按日期和订单统计，不受原因筛选影响。
            </p>
          </template>
        </div>

        <AskPanel :model="view?.model" @open="openLine" />
      </div>
    </div>

    <LineDrawer
      v-model="drawer"
      :target="opened"
      :base-date="view?.baseDate ?? ''"
    />
  </div>
</template>

<style lang="scss">
  .shortage-sub {
    color: var(--el-text-color-secondary);
    font-size: 12px;
    line-height: 1.6;
  }

  .shortage-code {
    white-space: nowrap;
  }

  .shortage-lines .el-table__row {
    cursor: pointer;
  }

  .shortage-page {
    font-variant-numeric: tabular-nums;
  }

  .shortage-title {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    justify-content: space-between;
    gap: 12px;

    h1 {
      display: flex;
      align-items: center;
      gap: 8px;
    }
  }

  .shortage-title__data {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
  }

  // The page sits beside a menu of changing width, so its own width decides.
  .shortage-layout {
    container-type: inline-size;
  }

  .shortage-columns {
    display: grid;
    gap: 16px;
    align-items: start;
  }

  .shortage-main {
    min-width: 0;
  }

  @container (min-width: 1080px) {
    .shortage-columns {
      grid-template-columns: minmax(0, 1fr) minmax(330px, 27%);
    }

    .shortage-ask {
      position: sticky;
      top: 0;
    }
  }

  .shortage-wrap {
    flex-wrap: wrap;
  }

  .shortage-dates {
    width: 250px;

    .el-date-editor {
      width: 100%;
    }
  }

  .shortage-cards {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
    gap: 12px;
    margin-bottom: 16px;
  }

  .shortage-card {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 12px;
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 6px;
    font-size: 13px;

    strong {
      font-size: 22px;
    }
  }

  .shortage-heading {
    margin: 24px 0 8px;
    font-size: 15px;
    font-weight: 600;
  }

  .shortage-line {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin: 0 0 8px;
    line-height: 1.6;
  }

  .shortage-detail {
    min-height: 120px;
  }

  .shortage-sums {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(90px, 1fr));
    gap: 12px;
    margin: 12px 0 0;
    padding: 12px;
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 6px;

    dt {
      color: var(--el-text-color-secondary);
      font-size: 12px;
    }

    dd {
      margin: 4px 0 0;
      font-size: 16px;
    }
  }

  .shortage-sums__short dd {
    color: var(--el-color-danger);
    font-weight: 600;
  }

  .shortage-reason {
    padding: 12px 0;

    & + & {
      border-top: 1px solid var(--el-border-color-lighter);
    }

    ul {
      margin: 0 0 8px;
      padding-left: 20px;
      line-height: 1.8;
      list-style: disc;
    }
  }

  .shortage-ask {
    display: flex;
    flex-direction: column;
    gap: 12px;
    height: clamp(420px, calc(100vh - 215px), 760px);
    min-width: 0;
  }

  .shortage-ask__head {
    display: flex;
    align-items: center;
    justify-content: space-between;

    h2 {
      margin: 0;
      font-size: 16px;
      font-weight: 600;
    }
  }

  .shortage-ask__turns {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  .shortage-ask__empty {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;

    .el-button {
      height: auto;
      min-height: 32px;
      margin-left: 0;
      text-align: left;
      white-space: normal;
    }
  }

  .shortage-turn {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding-bottom: 20px;
  }

  .shortage-question {
    align-self: flex-end;
    max-width: 90%;
    padding: 8px 12px;
    border-radius: 8px;
    background: var(--el-color-primary-light-9);
    line-height: 1.6;
    overflow-wrap: anywhere;
    white-space: pre-wrap;
  }

  .shortage-call {
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 6px;
    padding: 6px 10px;
    font-size: 12px;
    line-height: 1.7;

    summary {
      cursor: pointer;
    }

    p {
      margin: 4px 0 0;
      overflow-wrap: anywhere;
    }

    .shortage-call__documents {
      max-height: 90px;
      overflow-y: auto;
    }
  }

  .shortage-answer {
    font-size: 14px;
    line-height: 1.7;
    overflow-wrap: anywhere;

    h1,
    h2,
    h3,
    h4 {
      margin: 12px 0 6px;
      font-size: 15px;
      font-weight: 600;
    }

    p {
      margin: 0 0 8px;
    }

    ul,
    ol {
      margin: 0 0 8px;
      padding-left: 20px;
    }

    ul {
      list-style: disc;
    }

    ol {
      list-style: decimal;
    }

    table {
      display: block;
      overflow-x: auto;
      border-collapse: collapse;
      font-size: 12px;
    }

    th,
    td {
      padding: 4px 8px;
      border: 1px solid var(--el-border-color-lighter);
      text-align: left;
    }
  }

  .shortage-evidence h3 {
    margin: 0 0 6px;
    font-size: 13px;
    font-weight: 600;
  }

  .shortage-ask__form {
    display: flex;
    align-items: flex-end;
    gap: 8px;
  }
</style>
