import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'

type MessageResponse = ApiResponse<RecordPayload>
type LoginLogListResponse = ApiResponse<{
  list: RecordPayload[]
  total: number
  page: number
  pageSize: number
}>

export const deleteLoginLog = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/sysLoginLog/deleteLoginLog', method: 'delete', data })

export const deleteLoginLogByIds = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/sysLoginLog/deleteLoginLogByIds', method: 'delete', data })

export const getLoginLogList = (params: RecordPayload): Promise<LoginLogListResponse> =>
  request({ url: '/sysLoginLog/getLoginLogList', method: 'get', params })

export const findLoginLog = (params: RecordPayload): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/sysLoginLog/findLoginLog', method: 'get', params })
