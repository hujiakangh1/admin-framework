import { describe, expect, it } from 'vitest'
import { formatCount, formatUpdatedDate } from './githubProjects'

describe('formatCount', () => {
  it('keeps small numbers and abbreviates thousands', () => {
    expect(formatCount(999)).toBe('999')
    expect(formatCount(1234)).toBe('1.2k')
    expect(formatCount(12000)).toBe('12k')
    expect(formatCount(0)).toBe('0')
  })
})

describe('formatUpdatedDate', () => {
  it('formats in Asia/Shanghai calendar days', () => {
    expect(formatUpdatedDate('2026-12-16T17:30:00Z')).toBe('2026-12-17')
  })

  it('returns empty text for missing or invalid dates', () => {
    expect(formatUpdatedDate(null)).toBe('')
    expect(formatUpdatedDate('not-a-date')).toBe('')
  })
})
