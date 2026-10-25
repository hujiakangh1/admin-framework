import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'

type MessageResponse = ApiResponse<RecordPayload>

// 查询文件
export const findFile = (params: RecordPayload): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/fileUploadAndDownload/findFile', method: 'get', params })

// 断点续传
export const breakpointContinue = (data: FormData): Promise<ApiResponse<RecordPayload>> =>
  request({
    url: '/fileUploadAndDownload/breakpointContinue',
    method: 'post',
    donNotShowLoading: true,
    headers: { 'Content-Type': 'multipart/form-data' },
    data
  })

// 断点续传完成
export const breakpointContinueFinish = (
  params: RecordPayload
): Promise<MessageResponse> =>
  request({ url: '/fileUploadAndDownload/breakpointContinueFinish', method: 'post', params })

// 删除切片
export const removeChunk = (
  data: FormData,
  params: RecordPayload
): Promise<MessageResponse> =>
  request({ url: '/fileUploadAndDownload/removeChunk', method: 'post', data, params })
