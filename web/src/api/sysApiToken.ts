import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'

type MessageResponse = ApiResponse<RecordPayload>

export const createApiToken = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/sysApiToken/createApiToken', method: 'post', data })

export const getApiTokenList = (
  data: RecordPayload
): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/sysApiToken/getApiTokenList', method: 'post', data })

export const deleteApiToken = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/sysApiToken/deleteApiToken', method: 'post', data })
