import { describe, expect, it } from 'vitest'
import {
  errorCodeLabel,
  formatDateTime,
  intervalLabel,
  mappingTypeLabel,
  runStatusTag,
  scheduleStatusTag,
  scheduleTypeLabel,
  syncStatusTag,
  syncTypeLabel,
  systemLabel,
  triggerTypeLabel
} from './labels'

describe('integration labels', () => {
  it('translates known values', () => {
    expect(systemLabel('kingdee')).toBe('金蝶云星空')
    expect(systemLabel('feishu')).toBe('飞书')
    expect(syncTypeLabel('warehouse_kingdee_to_lingxing')).toBe(
      '仓库（金蝶 → 领星）'
    )
    expect(syncStatusTag('failed')).toEqual({ label: '失败', type: 'danger' })
    expect(runStatusTag('partial_failed')).toEqual({
      label: '部分失败',
      type: 'warning'
    })
    expect(triggerTypeLabel('retry')).toBe('重试')
    expect(mappingTypeLabel('currency')).toBe('币别')
    expect(mappingTypeLabel('expense_item')).toBe('费用项目')
    expect(mappingTypeLabel('supplier')).toBe('供应商')
    expect(mappingTypeLabel('department')).toBe('部门')
    expect(errorCodeLabel('mapping_missing')).toBe('缺少映射')
    expect(errorCodeLabel('interrupted')).toBe('处理中断')
  })

  it('falls back to the raw value for unknown codes', () => {
    expect(systemLabel('sap')).toBe('sap')
    expect(syncStatusTag('paused')).toEqual({ label: 'paused', type: 'info' })
    expect(errorCodeLabel('')).toBe('')
    expect(mappingTypeLabel('brand')).toBe('brand')
  })

  it('formats optional timestamps', () => {
    expect(formatDateTime(null)).toBe('—')
    expect(formatDateTime('0001-01-01T00:00:00Z')).toBe('—')
    expect(formatDateTime('2026-12-14T08:05:09Z')).toMatch(
      /^2026-12-14 \d{2}:05:09$/
    )
  })
})

describe('schedule labels', () => {
  it('labels intervals', () => {
    expect(intervalLabel(60)).toBe('每小时')
    expect(intervalLabel(1440)).toBe('每天')
    expect(intervalLabel(5)).toBe('每 5 分钟')
    expect(intervalLabel(7)).toBe('7 分钟')
  })

  it('names schedule types', () => {
    expect(scheduleTypeLabel('retry')).toBe('失败重试')
    expect(scheduleTypeLabel('sales_order_lingxing_to_kingdee')).toBe(
      '销售订单'
    )
  })

  it('tags schedule statuses', () => {
    expect(scheduleStatusTag('skipped_not_configured')).toEqual({
      label: '跳过：未配置连接',
      type: 'warning'
    })
    expect(scheduleStatusTag('partial')).toEqual({
      label: '部分失败',
      type: 'warning'
    })
    expect(scheduleStatusTag('unknown')).toEqual({
      label: 'unknown',
      type: 'info'
    })
  })
})
