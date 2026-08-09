import { request } from '@/utils/request'
import type { ApiResponse, PageInfo, RecordPayload } from '@/types/api'
import type { SysParams } from '@/types/dictionary'

type MessageResponse = ApiResponse<RecordPayload>
type SysParamsListResponse = ApiResponse<{
  list: SysParams[]
  total: number
  page: number
  pageSize: number
}>

export const createSysParams = (data: SysParams): Promise<MessageResponse> =>
  request({ url: '/sysParams/createSysParams', method: 'post', data })

export const deleteSysParams = (params: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/sysParams/deleteSysParams', method: 'delete', params })

export const deleteSysParamsByIds = (params: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/sysParams/deleteSysParamsByIds', method: 'delete', params })

export const updateSysParams = (data: SysParams): Promise<MessageResponse> =>
  request({ url: '/sysParams/updateSysParams', method: 'put', data })

export const findSysParams = (params: RecordPayload): Promise<ApiResponse<SysParams>> =>
  request({ url: '/sysParams/findSysParams', method: 'get', params })

export const getSysParamsList = (params: PageInfo & RecordPayload): Promise<SysParamsListResponse> =>
  request({ url: '/sysParams/getSysParamsList', method: 'get', params })

export const getSysParam = (params: RecordPayload): Promise<ApiResponse<SysParams>> =>
  request({ url: '/sysParams/getSysParam', method: 'get', params })
