import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'

type MessageResponse = ApiResponse<RecordPayload>

export interface SysApi {
  ID: number
  path: string
  description: string
  apiGroup: string
  method: string
  CreatedAt?: string
  UpdatedAt?: string
}

type ApiListResponse = ApiResponse<{
  list: SysApi[]
  total: number
  page: number
  pageSize: number
}>

type ApiSyncResponse = ApiResponse<{
  newApis: SysApi[]
  deleteApis: SysApi[]
  ignoreApis: SysApi[]
}>

// 分页获取api列表
export const getApiList = (data: RecordPayload): Promise<ApiListResponse> =>
  request({ url: '/api/getApiList', method: 'post', data })

// 创建基础api
export const createApi = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/api/createApi', method: 'post', data })

// 根据id获取api
export const getApiById = (data: RecordPayload): Promise<ApiResponse<{ api: SysApi }>> =>
  request({ url: '/api/getApiById', method: 'post', data })

// 更新api
export const updateApi = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/api/updateApi', method: 'post', data })

// 更新api资源授权
export const setAuthApi = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/api/setAuthApi', method: 'post', data })

// 获取所有的Api 不分页
export const getAllApis = (data: RecordPayload = {}): Promise<ApiResponse<{ apis: SysApi[] | null }>> =>
  request({ url: '/api/getAllApis', method: 'post', data })

// 删除指定api
export const deleteApi = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/api/deleteApi', method: 'post', data })

// 删除选中Api
export const deleteApisByIds = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/api/deleteApisByIds', method: 'delete', data })

// 刷新casbin缓存
export const freshCasbin = (): Promise<MessageResponse> =>
  request({ url: '/api/freshCasbin', method: 'get' })

// 同步api
export const syncApi = (): Promise<ApiSyncResponse> =>
  request({ url: '/api/syncApi', method: 'get' })

// 获取api分组
export const getApiGroups = (): Promise<ApiResponse<{
  groups: string[] | null
  apiGroupMap: Record<string, string>
}>> =>
  request({ url: '/api/getApiGroups', method: 'get' })

// 忽略api同步
export const ignoreApi = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/api/ignoreApi', method: 'post', data })

// 确认同步api
export const enterSyncApi = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/api/enterSyncApi', method: 'post', data })

/**
 * 获取拥有指定API权限的角色ID列表
 */
export const getApiRoles = (
  path: string,
  method: string
): Promise<ApiResponse<number[]>> =>
  request({ url: '/api/getApiRoles', method: 'get', params: { path, method } })

/**
 * 全量覆盖某API关联的角色列表
 */
export const setApiRoles = (data: {
  path: string
  method: string
  authorityIds: number[]
}): Promise<MessageResponse> =>
  request({ url: '/api/setApiRoles', method: 'post', data })
