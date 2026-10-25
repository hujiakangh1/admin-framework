import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'

// jwt加入黑名单
export const jsonInBlacklist = (): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/jwt/jsonInBlacklist', method: 'post' })
