import { describe, expect, it } from 'vitest'
import { getUploadedFile } from './uploadResponse'

describe('getUploadedFile', () => {
  it.each([
    { name: 'photo.png' },
    { url: 'uploads/file/photo.png' },
    { name: 12, url: 'uploads/file/photo.png' },
    { name: 'photo.png', url: 'javascript:alert(1)' }
  ])('rejects unusable uploaded file data %j', (file) => {
    expect(getUploadedFile({ code: 0, data: { file } }).ok).toBe(false)
  })
  it('returns the uploaded file from a successful upload response', () => {
    const result = getUploadedFile({
      code: 0,
      msg: '上传成功',
      data: {
        file: {
          ID: 1,
          name: 'avatar.png',
          url: 'uploads/avatar.png'
        }
      }
    })

    expect(result).toEqual({
      ok: true,
      file: {
        ID: 1,
        name: 'avatar.png',
        url: 'uploads/avatar.png'
      }
    })
  })

  it('keeps an application-level upload failure visible to the caller', () => {
    const result = getUploadedFile({
      code: 7,
      msg: '上传文件失败',
      data: {}
    })

    expect(result).toEqual({ ok: false, message: '上传文件失败' })
  })

  it('rejects a successful response that does not include a file', () => {
    const result = getUploadedFile({
      code: 0,
      msg: '上传成功',
      data: {}
    })

    expect(result).toEqual({ ok: false, message: '上传响应缺少文件信息' })
  })
})
