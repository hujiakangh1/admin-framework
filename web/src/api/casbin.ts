import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'

type MessageResponse = ApiResponse<RecordPayload>

// 更改角色api权限
export const UpdateCasbin = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/casbin/updateCasbin', method: 'post', data })

// 获取权限列表
export const getPolicyPathByAuthorityId = (
  data: RecordPayload
): Promise<ApiResponse<{ paths: { path: string; method: string }[] }>> =>
  request({ url: '/casbin/getPolicyPathByAuthorityId', method: 'post', data })
