import { describe, expect, it } from 'vitest'
import { legacyHashUrl } from './legacyHashUrl'

const at = (pathname: string, hash: string, search = '') => ({
  pathname,
  search,
  hash
})

describe('legacy hash URL conversion', () => {
  it('turns an old hash-mode route into a clean path', () => {
    expect(legacyHashUrl(at('/', '#/login'))).toBe('/login')
    expect(legacyHashUrl(at('/', '#/certifications'))).toBe('/certifications')
    expect(legacyHashUrl(at('/', '#/'))).toBe('/')
  })

  it('keeps the query and anchor that lived inside the hash', () => {
    expect(legacyHashUrl(at('/', '#/articles/erp-notes?page=2'))).toBe(
      '/articles/erp-notes?page=2'
    )
    expect(legacyHashUrl(at('/index.html', '#/login?redirect=%2Fadmin'))).toBe(
      '/login?redirect=%2Fadmin'
    )
  })

  it('leaves clean URLs and ordinary page anchors alone', () => {
    expect(legacyHashUrl(at('/login', ''))).toBeNull()
    expect(legacyHashUrl(at('/articles/erp-notes', '#section-2'))).toBeNull()
    expect(legacyHashUrl(at('/about', '#/login'))).toBeNull()
  })

  it('never produces a URL that points at another site', () => {
    expect(legacyHashUrl(at('/', '#//evil.example/login'))).toBeNull()
    expect(legacyHashUrl(at('/', '#/\\evil.example'))).toBeNull()
  })
})
