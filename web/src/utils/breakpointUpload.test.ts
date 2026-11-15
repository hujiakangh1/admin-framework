import { createHash } from 'node:crypto'
import { describe, expect, it } from 'vitest'
import { uploadResumableFile, type ChunkUploadClient } from './breakpointUpload'
import type { FileRecord } from '@/types/file'

const chunkSize = 1024 * 1024
const content = `${'a'.repeat(chunkSize)}end`
const digest = createHash('md5').update(content).digest('hex')
const sessionId = '0123456789abcdef0123456789abcdef'
const uploaded: FileRecord = {
  ID: 42, fileId: 42, name: 'notes.txt', url: '/fileUploadAndDownload/download/42',
  classId: 0, tag: 'txt', key: 'private-key', visibility: 'private', status: 'temporary'
}

const readBlob = (blob: Blob): Promise<ArrayBuffer> => new Promise((resolve, reject) => {
  const reader = new FileReader()
  reader.onload = () => resolve(reader.result as ArrayBuffer)
  reader.onerror = () => reject(reader.error)
  reader.readAsArrayBuffer(blob)
})

const backend = (failure?: 'lookup' | 'chunk' | 'finish' | 'cleanup' | 'identity') => {
  const state = { received: new Map<number, string>([[0, content.slice(0, chunkSize)]]), registered: false, cleaned: false }
  const session = () => ({
    sessionId: failure === 'identity' ? '' : sessionId,
    FileMd5: digest, FileName: 'notes.txt', ChunkTotal: 2, IsFinish: state.registered,
    fileId: state.registered ? 42 : 0,
    ExaFileChunk: [...state.received.keys()].map((FileChunkNumber) => ({ FileChunkNumber }))
  })
  const client: ChunkUploadClient = {
    async findFile(params) {
      expect(params).toMatchObject({ fileName: 'notes.txt', fileMd5: digest, chunkTotal: 2, scene: 'attachment' })
      return { code: failure === 'lookup' ? 7 : 0, msg: '查找失败', data: { file: session() } }
    },
    async breakpointContinue(form) {
      if (failure === 'chunk') return { code: 7, msg: '分片校验失败', data: { file: session() } }
      expect(form.get('sessionId')).toBe(sessionId)
      expect(form.get('scene')).toBe('attachment')
      expect(form.get('fileName')).toBe('notes.txt')
      expect(form.get('fileMd5')).toBe(digest)
      expect(form.get('chunkTotal')).toBe('2')
      const part = new Uint8Array(await readBlob(form.get('file') as Blob))
      expect(form.get('chunkMd5')).toBe(createHash('md5').update(part).digest('hex'))
      state.received.set(Number(form.get('chunkNumber')), new TextDecoder().decode(part))
      return { code: 0, msg: '', data: { file: session() } }
    },
    async breakpointContinueFinish(params) {
      expect(params).toEqual({ fileName: 'notes.txt', fileMd5: digest, sessionId })
      if (failure === 'finish') return { code: 7, msg: '合并校验失败', data: { filePath: '', file: uploaded } }
      const merged = [...state.received.entries()].sort(([left], [right]) => left - right).map(([, part]) => part).join('')
      expect(merged).toBe(content)
      state.registered = true
      return { code: 0, msg: '', data: { filePath: uploaded.url, file: uploaded } }
    },
    async removeChunk(params) {
      expect(params).toEqual({ fileName: 'notes.txt', fileMd5: digest, sessionId })
      if (failure === 'cleanup') return { code: 7, msg: '清理失败', data: {} }
      state.received.clear()
      state.cleaned = true
      return { code: 0, msg: '', data: {} }
    }
  }
  return { client, state }
}

describe('managed resumable upload', () => {
  it('resumes missing chunks, registers the file and cleans only its session', async () => {
    const { client, state } = backend()
    const progress: number[] = []
    const result = await uploadResumableFile(new File([content], 'notes.txt', { type: 'text/plain' }), client, { onProgress: (value) => progress.push(value) })
    expect(result.file.fileId).toBe(42)
    expect(result.sessionId).toBe(sessionId)
    expect(state.registered).toBe(true)
    expect(state.cleaned).toBe(true)
    expect(progress[0]).toBe(50)
    expect(progress[progress.length - 1]).toBe(100)
  })

  it.each(['lookup', 'chunk', 'finish'] as const)('does not claim completion after a %s application error', async (failure) => {
    const { client, state } = backend(failure)
    const progress: number[] = []
    await expect(uploadResumableFile(new File([content], 'notes.txt', { type: 'text/plain' }), client, { onProgress: (value) => progress.push(value) })).rejects.toThrow('失败')
    expect(state.registered).toBe(false)
    expect(state.cleaned).toBe(false)
    expect(progress).not.toContain(100)
  })

  it('keeps the completed file downloadable while surfacing cleanup failure', async () => {
    const { client, state } = backend('cleanup')
    const result = await uploadResumableFile(new File([content], 'notes.txt', { type: 'text/plain' }), client)
    expect(result.file.fileId).toBe(42)
    expect(result.cleanupError).toBe('清理失败')
    expect(state.cleaned).toBe(false)
  })

  it('rejects a response without a valid session identity', async () => {
    const { client, state } = backend('identity')
    await expect(uploadResumableFile(new File([content], 'notes.txt', { type: 'text/plain' }), client)).rejects.toThrow('会话')
    expect(state.registered).toBe(false)
  })
})
