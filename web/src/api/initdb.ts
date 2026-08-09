import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'

type MessageResponse = ApiResponse<RecordPayload>

export const initDB = (data: RecordPayload): Promise<MessageResponse> =>
  request({
    url: '/init/initdb',
    method: 'post',
    data,
    donNotShowLoading: true
  })

export const checkDB = (): Promise<ApiResponse<{ needInit: boolean }>> =>
  request({
    url: '/init/checkdb',
    method: 'post'
  })
