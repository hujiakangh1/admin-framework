import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'

export const getFileList = (data: RecordPayload): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/fileUploadAndDownload/getFileList', method: 'post', data })

export const deleteFile = (data: RecordPayload): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/fileUploadAndDownload/deleteFile', method: 'post', data })

export const editFileName = (data: RecordPayload): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/fileUploadAndDownload/editFileName', method: 'post', data })

export const importURL = (data: RecordPayload): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/fileUploadAndDownload/importURL', method: 'post', data })

export const uploadFile = (
  data: FormData | RecordPayload
): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/fileUploadAndDownload/upload', method: 'post', data })
