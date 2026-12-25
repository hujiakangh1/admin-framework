import { describe, expect, it } from 'vitest'
import { otherSystem } from './mappingForm'

describe('otherSystem', () => {
  it('maps beisen and feishu only to kingdee', () => {
    expect(otherSystem('feishu')).toBe('kingdee')
    expect(otherSystem('beisen')).toBe('kingdee')
    expect(otherSystem('lingxing')).toBe('kingdee')
    expect(otherSystem('kingdee')).toBe('lingxing')
  })
})
