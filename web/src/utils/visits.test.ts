import { describe, expect, it } from 'vitest'
import { pageTrail, visitorLinkUrl } from './visits'

describe('visits', () => {
  it('builds a personal link that does not show the name', () => {
    expect(visitorLinkUrl('abcd2345', 'https://blog.example.com')).toBe(
      'https://blog.example.com/?ref=abcd2345'
    )
    expect(visitorLinkUrl('abcd2345')).toBe(
      `${window.location.origin}/?ref=abcd2345`
    )
  })

  it('shortens a long trail', () => {
    const pages = (...titles: string[]) =>
      titles.map((title) => ({ path: '/', title, viewedAt: '' }))
    expect(pageTrail(pages('首页', '关于我'))).toBe('首页 → 关于我')
    expect(pageTrail(pages('1', '2', '3', '4', '5'))).toBe('1 → 2 → 3 → 4 → 5')
    expect(pageTrail(pages('1', '2', '3', '4', '5', '6', '7'))).toBe(
      '1 → 2 → 3 → 4 → 5 … 共 7 页'
    )
    expect(pageTrail([])).toBe('—')
  })
})
