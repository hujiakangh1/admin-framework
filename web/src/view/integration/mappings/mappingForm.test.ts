import { describe, expect, it } from 'vitest'
import { otherSystem } from './mappingForm'

describe('otherSystem', () => {
  it('maps beisen only to kingdee', () => {
    expect(otherSystem('beisen')).toBe('kingdee')
    expect(otherSystem('lingxing')).toBe('kingdee')
    expect(otherSystem('kingdee')).toBe('lingxing')
  })
})
