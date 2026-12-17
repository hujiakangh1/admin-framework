// Rules for the auto sync panel, kept out of the component so they can be tested.
import type { ScheduleType, SyncType } from '@/types/integration'

export interface LogFilter {
  syncType?: SyncType
  triggerType: 'scheduled' | 'retry'
}

// Plans that can create documents in Kingdee ask before being turned on: the
// sales order plan, and the retry plan, because retrying sales orders reruns
// the whole sales order pull and also brings in new orders.
export const needsConfirm = (type: ScheduleType, enabled: boolean) =>
  enabled && (type === 'sales_order_lingxing_to_kingdee' || type === 'retry')

// The retry plan writes run logs as "retry"; the others as "scheduled".
export const logFilterFor = (type: ScheduleType): LogFilter =>
  type === 'retry'
    ? { triggerType: 'retry' }
    : { syncType: type, triggerType: 'scheduled' }

const confirms = {
  sales_order_lingxing_to_kingdee: {
    title: '开启销售订单自动同步',
    message:
      '开启后系统会按频率自动在金蝶创建销售订单（只保存、不审核）。请确认已完成联调和映射配置。'
  },
  retry: {
    title: '开启失败重试',
    message:
      '失败重试会重新运行有到期失败记录的同步。重试销售订单时会同时拉取新的领星订单并在金蝶创建销售订单（只保存、不审核），即使“销售订单”自动同步是关闭的。请确认已完成联调和映射配置。'
  }
}

export const confirmFor = (type: 'sales_order_lingxing_to_kingdee' | 'retry') =>
  confirms[type]

// Calls load every interval. A load that resolves false (it failed and the
// request layer already showed the error) stops the refresh.
export function startAutoRefresh(
  load: () => Promise<boolean>,
  intervalMs: number
) {
  const timer = setInterval(async () => {
    if (!(await load())) clearInterval(timer)
  }, intervalMs)
  return () => clearInterval(timer)
}
