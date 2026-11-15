import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'
import type { FileRecord } from '@/types/file'

type MessageResponse = ApiResponse<RecordPayload>

export interface ChunkIdentity {
  fileMd5: string
  fileName: string
  sessionId: string
}

export interface ChunkLookup {
  fileMd5: string
  fileName: string
  chunkTotal: number
  sessionId?: string
  scene: 'attachment'
}

export interface ChunkSession {
  sessionId: string
  fileId?: number
  FileMd5: string
  FileName: string
  ChunkTotal: number
  IsFinish: boolean
  ExaFileChunk?: { FileChunkNumber: number }[] | null
}

type SessionResponse = ApiResponse<{ file: ChunkSession }>
type CompletionResponse = ApiResponse<{ filePath: string; file: FileRecord }>

// 查询文件
export const findFile = (params: ChunkLookup, signal?: AbortSignal): Promise<SessionResponse> =>
  request({ url: '/fileUploadAndDownload/findFile', method: 'get', params, signal })

// 断点续传
export const breakpointContinue = (data: FormData, signal?: AbortSignal): Promise<SessionResponse> =>
  request({
    url: '/fileUploadAndDownload/breakpointContinue',
    method: 'post',
    donNotShowLoading: true,
    data,
    signal,
    transformRequest: [(payload, headers) => {
      headers.delete('Content-Type')
      return payload
    }]
  })

// 断点续传完成
export const breakpointContinueFinish = (
  params: ChunkIdentity,
  signal?: AbortSignal
): Promise<CompletionResponse> =>
  request({ url: '/fileUploadAndDownload/breakpointContinueFinish', method: 'post', params, signal })

// 删除切片
export const removeChunk = (
  data: ChunkIdentity,
  signal?: AbortSignal
): Promise<MessageResponse> =>
  request({ url: '/fileUploadAndDownload/removeChunk', method: 'post', data, signal })
