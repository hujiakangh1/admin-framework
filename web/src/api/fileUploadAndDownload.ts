import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'
import type {
  FilePageResult,
  FileRecord,
  FileSearch,
  UploadFileResult
} from '@/types/file'

type MessageResponse = ApiResponse<RecordPayload>

export const getFileList = (data: FileSearch): Promise<ApiResponse<FilePageResult>> =>
  request({ url: '/fileUploadAndDownload/getFileList', method: 'post', data })

export const deleteFile = (data: Pick<FileRecord, 'ID'>): Promise<MessageResponse> =>
  request({ url: '/fileUploadAndDownload/deleteFile', method: 'post', data })

export const editFileName = (data: FileRecord): Promise<MessageResponse> =>
  request({ url: '/fileUploadAndDownload/editFileName', method: 'post', data })

export const importURL = (data: FileRecord[]): Promise<MessageResponse> =>
  request({ url: '/fileUploadAndDownload/importURL', method: 'post', data })

export const uploadFile = (
  data: FormData | RecordPayload
): Promise<ApiResponse<UploadFileResult>> =>
  request({ url: '/fileUploadAndDownload/upload', method: 'post', data })
