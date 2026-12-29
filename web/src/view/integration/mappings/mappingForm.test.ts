import { describe, expect, it } from 'vitest'
import { otherSystem, typeFor } from './mappingForm'

describe('otherSystem', () => {
  it('maps beisen and feishu only to kingdee', () => {
    expect(otherSystem('feishu')).toBe('kingdee')
    expect(otherSystem('beisen')).toBe('kingdee')
    expect(otherSystem('lingxing')).toBe('kingdee')
    expect(otherSystem('kingdee')).toBe('lingxing')
  })
})

describe('typeFor', () => {
  it('offers a type that the source system has', () => {
    expect(typeFor('feishu', 'warehouse')).toBe('expense_item')
    expect(typeFor('feishu', 'customer')).toBe('customer')
    expect(typeFor('feishu', 'material')).toBe('material')
    expect(typeFor('lingxing', 'material')).toBe('material')
    expect(typeFor('feishu', 'supplier')).toBe('supplier')
    expect(typeFor('lingxing', 'department')).toBe('customer')
    expect(typeFor('kingdee', 'warehouse')).toBe('warehouse')
  })
})
