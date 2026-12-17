// Rules for the auto sync panel, kept out of the component so they can be tested.
import type { ScheduleType, SyncType } from '@/types/integration'

export interface LogFilter {
  syncType?: SyncType
  triggerType: 'scheduled' | 'retry'
}

// Only the sales order plan creates documents in Kingdee, so only turning it
// on asks for confirmation.
export const needsConfirm = (type: ScheduleType, enabled: boolean) =>
  enabled && type === 'sales_order_lingxing_to_kingdee'

// The retry plan writes run logs as "retry"; the others as "scheduled".
export const logFilterFor = (type: ScheduleType): LogFilter =>
  type === 'retry'
    ? { triggerType: 'retry' }
    : { syncType: type, triggerType: 'scheduled' }

export const salesOrderConfirm = {
  title: '开启销售订单自动同步',
  message:
    '开启后系统会按频率自动在金蝶创建销售订单（只保存、不审核）。请确认已完成联调和映射配置。'
}
