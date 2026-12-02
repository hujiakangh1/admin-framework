import { describe, expect, it } from 'vitest'
import { chooseMediaScene, fallbackPolicies, validateUpload, normalizePolicies } from './uploadPolicy'

describe('ordinary media upload scenes', () => {
  it.each([
    ['clip.mp4', 'video/mp4'],
    ['clip.WEBM', 'video/webm']
  ])('uploads %s through the attachment policy', (name, type) => {
    const file = new File(['video'], name, { type })
    expect(chooseMediaScene(file)).toBe('attachment')
    expect(validateUpload(file, fallbackPolicies.attachment)).toBeUndefined()
  })

  it('keeps ordinary images on the image policy', () => {
    expect(chooseMediaScene(new File(['image'], 'photo.png', { type: 'image/png' }))).toBe('image')
  })

  it.each([
    ['report.pdf', 'application/pdf'],
    ['report.docx', 'application/vnd.openxmlformats-officedocument.wordprocessingml.document'],
    ['icon.svg', 'image/svg+xml'],
    ['clip.avi', 'video/x-msvideo'],
    ['fake.png', 'application/pdf']
  ])('keeps %s out of the media upload button', (name, type) => {
    expect(chooseMediaScene(new File(['content'], name, { type }))).toBeUndefined()
  })
})

describe('managed upload policy', () => {
  it('rejects SVG even when a server policy accidentally includes it', () => {
    expect(validateUpload(new File(['x'], 'icon.svg', { type: 'image/svg+xml' }), {
      ...fallbackPolicies.image, extensions: ['.svg'], mimeTypes: ['image/svg+xml']
    })).toContain('SVG')
  })

  it('rejects mismatched extension and MIME and oversize files', () => {
    expect(validateUpload(new File(['x'], 'fake.png', { type: 'application/pdf' }), fallbackPolicies.image)).toBeTruthy()
    expect(validateUpload(new File(['xx'], 'real.png', { type: 'image/png' }), {
      ...fallbackPolicies.image, maxSize: 1
    })).toContain('大小')
    expect(validateUpload(new File(['x'], 'real.PNG', { type: 'image/png' }), fallbackPolicies.image)).toBeUndefined()
  })

  it('uses backend limits and keeps a fallback for missing scenes', () => {
    const policies = normalizePolicies({ image: { maxSize: 100, extensions: ['png'], mimeTypes: ['image/png'], maxWidth: 800, maxHeight: 600 } })
    expect(policies.image.maxSize).toBe(100)
    expect(policies.image.extensions).toEqual(['.png'])
    expect(policies.attachment.maxSize).toBe(20 * 1024 * 1024)
  })
})

describe('attachment fallback policy', () => {
  it('accepts CSV reported by Windows browsers as application/vnd.ms-excel', () => {
    const file = new File(['a,b\n1,2\n'], 'report.csv', { type: 'application/vnd.ms-excel' })
    expect(validateUpload(file, fallbackPolicies.attachment)).toBeUndefined()
  })

  it.each([
    ['report.xls', 'application/vnd.ms-excel'],
    ['report.doc', 'application/msword'],
    ['slides.ppt', 'application/vnd.ms-powerpoint']
  ])('rejects %s because the server does not support legacy Office files', (name, type) => {
    expect(validateUpload(new File(['x'], name, { type }), fallbackPolicies.attachment)).toBeTruthy()
  })
})
