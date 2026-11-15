import type { FileRecord } from '@/types/file'
import SparkMD5 from 'spark-md5'
import { getUploadedFile } from '@/utils/uploadResponse'
import type { findFile, breakpointContinue, breakpointContinueFinish, removeChunk } from '@/api/breakpoint'

export interface ChunkUploadClient {
  findFile: typeof findFile
  breakpointContinue: typeof breakpointContinue
  breakpointContinueFinish: typeof breakpointContinueFinish
  removeChunk: typeof removeChunk
}
interface UploadOptions {
  sessionId?: string
  signal?: AbortSignal
  onSession?: (_sessionId: string) => void
  onProgress?: (_percentage: number) => void
}
const CHUNK_SIZE = 1024 * 1024

const checkCancellation = (signal?: AbortSignal) => {
  if (signal?.aborted) throw new DOMException('上传已取消', 'AbortError')
}

const readChunk = (chunk: Blob, signal?: AbortSignal): Promise<ArrayBuffer> =>
  new Promise((resolve, reject) => {
    checkCancellation(signal)
    const reader = new FileReader()
    const abort = () => reader.abort()
    const cleanup = () => signal?.removeEventListener('abort', abort)
    signal?.addEventListener('abort', abort, { once: true })
    reader.onload = () => {
      cleanup()
      if (reader.result instanceof ArrayBuffer) resolve(reader.result)
      else reject(new Error('读取分片失败'))
    }
    reader.onerror = () => { cleanup(); reject(new Error('读取分片失败')) }
    reader.onabort = () => { cleanup(); reject(new DOMException('上传已取消', 'AbortError')) }
    reader.readAsArrayBuffer(chunk)
  })

export const uploadResumableFile = async (
  file: File,
  client: ChunkUploadClient,
  options: UploadOptions = {}
): Promise<{ file: FileRecord; sessionId: string; cleanupError?: string }> => {
  if (!file.size) throw new Error('不能上传空文件')
  const total = Math.ceil(file.size / CHUNK_SIZE)
  const digest = new SparkMD5.ArrayBuffer()
  for (let index = 0; index < total; index++) {
    digest.append(await readChunk(file.slice(index * CHUNK_SIZE, (index + 1) * CHUNK_SIZE), options.signal))
  }
  const fileMd5 = digest.end()
  checkCancellation(options.signal)
  const response = await client.findFile({
    fileMd5, fileName: file.name, chunkTotal: total,
    sessionId: options.sessionId || undefined, scene: 'attachment'
  }, options.signal)
  if (response.code !== 0) throw new Error(response.msg || '查找上传会话失败')
  const session = response.data?.file
  if (!session || !/^[a-f\d]{32}$/i.test(session.sessionId) ||
    session.FileMd5 !== fileMd5 || session.FileName !== file.name || session.ChunkTotal !== total) {
    throw new Error('上传会话响应无效')
  }
  const identity = { fileMd5, fileName: file.name, sessionId: session.sessionId }
  options.onSession?.(session.sessionId)
  const completed = new Set((session.ExaFileChunk || [])
    .map((chunk) => chunk.FileChunkNumber)
    .filter((index) => Number.isInteger(index) && index >= 0 && index < total))
  const updateProgress = () => options.onProgress?.(Math.min(99, Math.floor(completed.size / total * 100)))
  updateProgress()
  if (!session.IsFinish) {
    for (let index = 0; index < total; index++) {
      if (completed.has(index)) continue
      checkCancellation(options.signal)
      const chunk = file.slice(index * CHUNK_SIZE, (index + 1) * CHUNK_SIZE, file.type)
      const chunkDigest = new SparkMD5.ArrayBuffer()
      chunkDigest.append(await readChunk(chunk, options.signal))
      const form = new FormData()
      form.append('file', chunk, file.name)
      form.append('fileName', file.name)
      form.append('fileMd5', fileMd5)
      form.append('sessionId', session.sessionId)
      form.append('scene', 'attachment')
      form.append('chunkNumber', String(index))
      form.append('chunkTotal', String(total))
      form.append('chunkMd5', chunkDigest.end())
      const received = await client.breakpointContinue(form, options.signal)
      if (received.code !== 0) throw new Error(received.msg || '分片上传失败')
      if (received.data?.file?.sessionId !== session.sessionId) throw new Error('分片会话响应无效')
      completed.add(index)
      updateProgress()
    }
  }
  checkCancellation(options.signal)
  const completion = await client.breakpointContinueFinish(identity, options.signal)
  const result = getUploadedFile(completion)
  if (!result.ok) throw new Error(result.message)
  const fileId = result.file.fileId || result.file.ID
  if (!Number.isSafeInteger(fileId) || !fileId || fileId <= 0) throw new Error('完成响应缺少附件标识')
  options.onProgress?.(100)
  try {
    const cleanup = await client.removeChunk(identity, options.signal)
    if (cleanup.code !== 0) throw new Error(cleanup.msg || '分片清理失败')
    return { file: result.file, sessionId: session.sessionId }
  } catch (error) {
    return {
      file: result.file, sessionId: session.sessionId,
      cleanupError: error instanceof Error ? error.message : '分片清理失败'
    }
  }
}
