import { describe, expect, it } from 'vitest'
import { logFilterFor, needsConfirm } from './autoSync'

describe('auto sync panel rules', () => {
  it('confirms only when enabling sales orders', () => {
    expect(needsConfirm('sales_order_lingxing_to_kingdee', true)).toBe(true)
    expect(needsConfirm('sales_order_lingxing_to_kingdee', false)).toBe(false)
    expect(needsConfirm('warehouse_kingdee_to_lingxing', true)).toBe(false)
    expect(needsConfirm('retry', true)).toBe(false)
  })

  it('filters run logs by what each plan writes', () => {
    expect(logFilterFor('retry')).toEqual({ triggerType: 'retry' })
    expect(logFilterFor('material_kingdee_to_lingxing')).toEqual({
      syncType: 'material_kingdee_to_lingxing',
      triggerType: 'scheduled'
    })
  })
})
