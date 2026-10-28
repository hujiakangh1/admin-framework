import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'

export const getSystemConfig = (): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/system/getSystemConfig', method: 'post' })

export const setSystemConfig = (data: RecordPayload): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/system/setSystemConfig', method: 'post', data })

export const getSystemState = (): Promise<ApiResponse<RecordPayload>> =>
  request({
    url: '/system/getServerInfo',
    method: 'post',
    donNotShowLoading: true
  })

export const reloadSystem = (data: RecordPayload = {}): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/system/reloadSystem', method: 'post', data })
