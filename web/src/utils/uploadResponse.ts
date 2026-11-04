import type { FileRecord } from '@/types/file'

type UploadResponse = {
  code?: unknown
  data?: {
    file?: unknown
  }
  msg?: unknown
}

export type UploadedFileResult =
  | { ok: true; file: FileRecord }
  | { ok: false; message: string }

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null

export const getUploadedFile = (response: unknown): UploadedFileResult => {
  if (!isRecord(response)) {
    return { ok: false, message: '上传响应格式错误' }
  }

  const { code, data, msg } = response as UploadResponse
  if (code !== 0) {
    return {
      ok: false,
      message: typeof msg === 'string' && msg ? msg : '上传失败'
    }
  }

  if (!isRecord(data) || !isRecord(data.file)) {
    return { ok: false, message: '上传响应缺少文件信息' }
  }

  return { ok: true, file: data.file as FileRecord }
}
