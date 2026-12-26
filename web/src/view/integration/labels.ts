// Display text for integration codes. Unknown codes show as-is so new
// backend values stay visible instead of disappearing.

type TagType = 'success' | 'warning' | 'danger' | 'info' | 'primary'

export interface StatusTag {
  label: string
  type: TagType
}

const systems: Record<string, string> = {
  kingdee: '金蝶云星空',
  lingxing: '领星 ERP',
  beisen: '北森 HR',
  feishu: '飞书'
}

const syncTypes: Record<string, string> = {
  sales_order_lingxing_to_kingdee: '销售订单（领星 → 金蝶）',
  warehouse_kingdee_to_lingxing: '仓库（金蝶 → 领星）',
  material_kingdee_to_lingxing: '物料（金蝶 → 领星）'
}

const syncStatuses: Record<string, StatusTag> = {
  pending: { label: '待处理', type: 'info' },
  processing: { label: '处理中', type: 'primary' },
  success: { label: '成功', type: 'success' },
  failed: { label: '失败', type: 'danger' },
  retrying: { label: '待重试', type: 'warning' },
  ignored: { label: '已忽略', type: 'info' }
}

const runStatuses: Record<string, StatusTag> = {
  running: { label: '运行中', type: 'primary' },
  success: { label: '成功', type: 'success' },
  partial_failed: { label: '部分失败', type: 'warning' },
  failed: { label: '失败', type: 'danger' }
}

const triggerTypes: Record<string, string> = {
  manual: '手动',
  scheduled: '定时',
  retry: '重试'
}

const scheduleTypes: Record<string, string> = {
  sales_order_lingxing_to_kingdee: '销售订单',
  warehouse_kingdee_to_lingxing: '仓库',
  material_kingdee_to_lingxing: '物料',
  retry: '失败重试'
}

const scheduleStatuses: Record<string, StatusTag> = {
  success: { label: '成功', type: 'success' },
  partial: { label: '部分失败', type: 'warning' },
  failed: { label: '失败', type: 'danger' },
  skipped_running: { label: '跳过：同类同步正在运行', type: 'info' },
  skipped_not_configured: { label: '跳过：未配置连接', type: 'warning' },
  nothing_to_retry: { label: '无到期失败记录', type: 'info' }
}

const intervals: Record<number, string> = {
  5: '每 5 分钟',
  10: '每 10 分钟',
  30: '每 30 分钟',
  60: '每小时',
  1440: '每天'
}

export const mappingTypeOptions = [
  { value: 'customer', label: '客户' },
  { value: 'material', label: '物料' },
  { value: 'warehouse', label: '仓库' },
  { value: 'currency', label: '币别' },
  { value: 'organization', label: '组织' },
  { value: 'unit', label: '计量单位' },
  { value: 'category', label: '物料分类' },
  { value: 'expense_item', label: '费用项目' },
  { value: 'supplier', label: '供应商' },
  { value: 'department', label: '部门' }
]

const errorCodes: Record<string, string> = {
  auth_failed: '认证失败',
  mapping_missing: '缺少映射',
  validation_failed: '数据校验失败',
  rate_limited: '接口限流',
  network_error: '网络错误',
  remote_error: '对方系统报错',
  internal_error: '内部错误',
  interrupted: '处理中断'
}

export const systemOptions = Object.entries(systems).map(([value, label]) => ({
  value,
  label
}))

export const syncTypeOptions = Object.entries(syncTypes).map(
  ([value, label]) => ({ value, label })
)

export const syncStatusOptions = Object.entries(syncStatuses).map(
  ([value, tag]) => ({ value, label: tag.label })
)

export const runStatusOptions = Object.entries(runStatuses).map(
  ([value, tag]) => ({ value, label: tag.label })
)

export const systemLabel = (code: string) => systems[code] ?? code
export const syncTypeLabel = (code: string) => syncTypes[code] ?? code
export const triggerTypeLabel = (code: string) => triggerTypes[code] ?? code
export const triggerTypeOptions = Object.entries(triggerTypes).map(
  ([value, label]) => ({ value, label })
)
export const scheduleTypeLabel = (code: string) => scheduleTypes[code] ?? code
export const intervalLabel = (minutes: number) =>
  intervals[minutes] ?? `${minutes} 分钟`
export const errorCodeLabel = (code: string) => errorCodes[code] ?? code
export const mappingTypeLabel = (code: string) =>
  mappingTypeOptions.find((option) => option.value === code)?.label ?? code

export const syncStatusTag = (code: string): StatusTag =>
  syncStatuses[code] ?? { label: code, type: 'info' }

export const runStatusTag = (code: string): StatusTag =>
  runStatuses[code] ?? { label: code, type: 'info' }

export const scheduleStatusTag = (code: string): StatusTag =>
  scheduleStatuses[code] ?? { label: code, type: 'info' }

const pad = (value: number) => String(value).padStart(2, '0')

// Go zero times serialize as year 1; treat them as empty.
export const formatDateTime = (value?: string | null) => {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime()) || date.getFullYear() <= 1) return '—'
  return (
    `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ` +
    `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
  )
}
