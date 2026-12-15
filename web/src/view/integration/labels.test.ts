import { describe, expect, it } from 'vitest'
import {
  errorCodeLabel,
  formatDateTime,
  mappingTypeLabel,
  runStatusTag,
  syncStatusTag,
  syncTypeLabel,
  systemLabel,
  triggerTypeLabel
} from './labels'

describe('integration labels', () => {
  it('translates known values', () => {
    expect(systemLabel('kingdee')).toBe('金蝶云星空')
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
    expect(errorCodeLabel('mapping_missing')).toBe('缺少映射')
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
