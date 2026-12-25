import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { clearDraft, draftKey, readDraft, writeDraft } from './localDraft'

const draft = {
  value: { title: '标题' },
  savedAt: '2026-12-25T02:00:00.000Z',
  baseUpdatedAt: ''
}

describe('Local drafts', () => {
  beforeEach(() => window.localStorage.clear())
  afterEach(() => vi.restoreAllMocks())

  it('keeps drafts of different users, kinds and items apart', () => {
    const keys = [
      draftKey('u1', 'article'),
      draftKey('u2', 'article'),
      draftKey('u1', 'case'),
      draftKey('u1', 'article', 1),
      draftKey('u1', 'case', 1)
    ]
    expect(new Set(keys).size).toBe(keys.length)
  })

  it('reads back what was written until it is cleared', () => {
    expect(writeDraft('k', draft)).toBe(true)
    expect(readDraft('k')).toEqual(draft)
    clearDraft('k')
    expect(readDraft('k')).toBeNull()
  })

  it.each(['{broken', 'null', '1', '{"value":null,"savedAt":"x"}', '{}'])(
    'ignores unusable stored data %s',
    (raw) => {
      window.localStorage.setItem('k', raw)
      expect(readDraft('k')).toBeNull()
    }
  )

  it('reports a failed write instead of throwing', () => {
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new DOMException('full', 'QuotaExceededError')
    })
    expect(writeDraft('k', draft)).toBe(false)
  })

  it('survives a browser that blocks storage', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new DOMException('denied', 'SecurityError')
    })
    vi.spyOn(Storage.prototype, 'removeItem').mockImplementation(() => {
      throw new DOMException('denied', 'SecurityError')
    })
    expect(readDraft('k')).toBeNull()
    expect(() => clearDraft('k')).not.toThrow()
  })
})
