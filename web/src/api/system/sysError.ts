import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'

type MessageResponse = ApiResponse<RecordPayload>

export type SysError = {
  ID: number
  CreatedAt: string
  UpdatedAt: string
  form: string | null
  level: string
  status: string
  info: string | null
  solution: string | null
}

type SysErrorListResponse = ApiResponse<{
  list: SysError[]
  total: number
  page: number
  pageSize: number
}>

// 创建错误日志
export const createSysError = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/sysError/createSysError', method: 'post', data })

// 删除错误日志
export const deleteSysError = (params: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/sysError/deleteSysError', method: 'delete', params })

// 批量删除错误日志
export const deleteSysErrorByIds = (params: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/sysError/deleteSysErrorByIds', method: 'delete', params })

// 更新错误日志
export const updateSysError = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/sysError/updateSysError', method: 'put', data })

// 用id查询错误日志
export const findSysError = (params: { ID: number }): Promise<ApiResponse<SysError>> =>
  request({ url: '/sysError/findSysError', method: 'get', params })

// 分页获取错误日志列表
export const getSysErrorList = (params: RecordPayload): Promise<SysErrorListResponse> =>
  request({ url: '/sysError/getSysErrorList', method: 'get', params })

// 不需要鉴权的错误日志接口
export const getSysErrorPublic = (): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/sysError/getSysErrorPublic', method: 'get' })

// 触发错误处理（异步）
export const getSysErrorSolution = (
  params: RecordPayload
): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/sysError/getSysErrorSolution', method: 'get', params })
