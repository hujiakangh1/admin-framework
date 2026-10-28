import { describe, expect, it } from 'vitest'
import { getUrl, resolvePublicMediaUrl } from './image'

describe('resolvePublicMediaUrl', () => {
  it('resolves a server-managed relative upload through the configured file API', () => {
    const resolved = getUrl('uploads/file/qr.png')
    expect(resolvePublicMediaUrl('uploads/file/qr.png')).toBe(
      resolved.startsWith('/') ? resolved : `/${resolved}`
    )
  })

  it('preserves absolute HTTP(S) media URLs', () => {
    expect(resolvePublicMediaUrl('https://bucket.example.test/qr.png')).toBe(
      'https://bucket.example.test/qr.png'
    )
    expect(resolvePublicMediaUrl('http://cdn.example.test/cover.png')).toBe(
      'http://cdn.example.test/cover.png'
    )
  })

  it.each([
    '',
    'data:image/png;base64,abc',
    'javascript:alert(1)',
    'blob:https://example.test/id',
    '//external.example.test/qr.png',
    '\\external.example.test\\qr.png',
    'arbitrary-relative-image.png',
    '../uploads/file/qr.png',
    'uploads/file/../private.png'
  ])('rejects unsafe public media value %j', (value) => {
    expect(resolvePublicMediaUrl(value)).toBeUndefined()
  })
})
