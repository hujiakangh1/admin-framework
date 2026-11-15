import { describe, expect, it } from 'vitest'
import { completeUpload, removeUpload, resolveAttachmentDownload } from './managedAttachments'

describe('saved announcement attachment download', () => {
  it('recognizes a normalized private route without visibility metadata', () => {
    expect(resolveAttachmentDownload({ name: 'a.pdf', fileId: 12, url: '/fileUploadAndDownload/download/12' }))
      .toEqual({ kind: 'private', fileId: 12 })
  })

  it('keeps historical public attachments on their original URL', () => {
    expect(resolveAttachmentDownload({ name: 'a.pdf', fileId: 12, url: 'uploads/file/a.pdf' }))
      .toEqual({ kind: 'public', url: 'uploads/file/a.pdf' })
  })

  it('extracts the private ID for historical entries without fileId', () => {
    expect(resolveAttachmentDownload({ name: 'a.pdf', url: '/fileUploadAndDownload/download/42' }))
      .toEqual({ kind: 'private', fileId: 42 })
  })

  it('refuses a private attachment with no usable identity', () => {
    expect(() => resolveAttachmentDownload({ name: 'a.pdf', url: '', visibility: 'private' })).toThrow('附件标识')
  })
})

describe('attachment upload identity', () => {
  it('replaces the matching upload while another upload is still pending', () => {
    const files = [{ uid: 1, name: 'first.pdf' }, { uid: 2, name: 'second.pdf' }]
    const completed = completeUpload(files, 1, {
      ID: 9, name: 'first.pdf', url: '/fileUploadAndDownload/download/9',
      key: 'key', tag: 'pdf', classId: 0, status: 'temporary', visibility: 'private'
    })
    expect(completed[0]).toMatchObject({ uid: 1, fileId: 9, status: 'success', fileStatus: 'temporary' })
    expect(completed[1]).toEqual({ uid: 2, name: 'second.pdf' })
  })

  it('removes only the failed upload regardless of completion order', () => {
    expect(removeUpload([{ uid: 1, name: 'failed' }, { uid: 2, name: 'success' }], 1))
      .toEqual([{ uid: 2, name: 'success' }])
  })

  it('does not resurrect an upload removed before the response arrived', () => {
    expect(completeUpload([], 1, { ID: 9, name: 'a', url: 'a', key: 'a', tag: 'txt', classId: 0 })).toEqual([])
  })
})
