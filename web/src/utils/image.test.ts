import { afterEach, describe, expect, it, vi } from 'vitest'
import ImageCompress, { getUrl, isImageMime, resolvePublicMediaUrl } from './image'

describe('private file URLs', () => {
  afterEach(() => vi.unstubAllEnvs())
  it('uses the authenticated API origin for managed private file routes', () => {
    vi.stubEnv('VITE_BASE_API', '/api')
    expect(getUrl('/fileUploadAndDownload/download/9')).toBe('/api/fileUploadAndDownload/download/9')
  })
})

describe('image compression', () => {
  afterEach(() => vi.restoreAllMocks())

  const simulateImage = (blob: Blob | null) => {
    // eslint-disable-next-line no-unused-vars -- This TypeScript parameter annotates the receiver.
    vi.spyOn(FileReader.prototype, 'readAsDataURL').mockImplementation(function (this: FileReader) {
      Object.defineProperty(this, 'result', { value: 'data:image/png;base64,eA==' })
      this.onload?.(new ProgressEvent('load') as ProgressEvent<FileReader>)
    })
    const createElement = document.createElement.bind(document)
    vi.spyOn(document, 'createElement').mockImplementation(((tag: string) => {
      const element = createElement(tag)
      if (tag === 'img') {
        Object.defineProperties(element, { width: { value: 4000 }, height: { value: 2000 } })
        Object.defineProperty(element, 'src', { set() { queueMicrotask(() => element.onload?.(new Event('load'))) } })
      }
      if (tag === 'canvas') {
        Object.defineProperty(element, 'getContext', { value: () => ({ clearRect() {}, drawImage() {} }) })
        Object.defineProperty(element, 'toBlob', { value: (callback: BlobCallback) => callback(blob) })
      }
      return element
    }) as typeof document.createElement)
  }

  it('keeps PNG MIME and transparency-capable format after resizing', async () => {
    simulateImage(new Blob(['small'], { type: 'image/png' }))
    const result = await new ImageCompress(new File(['original'], 'a.png', { type: 'image/png' }), 1, 1000).compress()
    expect(result.type).toBe('image/png')
    expect(result.name).toBe('a.png')
    expect(result.size).toBeLessThanOrEqual(1024)
  })

  it('rejects oversized output instead of uploading it silently', async () => {
    simulateImage(new Blob(['still too large'], { type: 'image/png' }))
    await expect(new ImageCompress(new File(['x'], 'a.png', { type: 'image/png' }), 0.001).compress()).rejects.toThrow('大小')
  })

  it('rejects canvas encoding errors', async () => {
    simulateImage(null)
    await expect(new ImageCompress(new File(['x'], 'a.png', { type: 'image/png' }), 1).compress()).rejects.toThrow()
  })

  it('never allows SVG in image uploads', () => {
    expect(isImageMime('image/svg+xml')).toBe(false)
  })

  it('keeps a nonzero canvas dimension for very thin images', () => {
    const compressor = new ImageCompress(new File(['x'], 'a.png', { type: 'image/png' }), 1)
    expect(compressor.dWH(8192, 1, 1000)).toEqual({ width: 1000, height: 1 })
  })
})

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
