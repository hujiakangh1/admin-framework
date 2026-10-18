import { request } from '@/utils/request'
import type { AxiosResponse } from 'axios'
import type { ApiResponse, PageInfo, RecordPayload } from '@/types/api'
import type { MenuRecord } from '@/types/menu'
import type { SysApi } from '@/api/api'
import type { SysDictionary, SysDictionaryDetail } from '@/types/dictionary'

type MessageResponse = ApiResponse<RecordPayload>
export interface SysVersion {
  ID: number
  CreatedAt: string
  versionName: string | null
  versionCode: string | null
  description: string | null
  versionData: string | null
}
export type VersionQuery = PageInfo & {
  createdAtRange?: Date[]
  versionName?: string
  versionCode?: string
}
export interface ExportVersionRequest {
  versionName: string
  versionCode: string
  description: string
  menuIds: number[]
  apiIds: number[]
  dictIds: number[]
}
export type VersionDictionary = SysDictionary & {
  sysDictionaryDetails?: SysDictionaryDetail[] | null
}
export interface VersionPackage {
  version: { name: string; code: string; description: string; exportTime: string }
  menus?: MenuRecord[] | null
  apis?: SysApi[] | null
  dictionaries?: VersionDictionary[] | null
}
type SysVersionListResponse = ApiResponse<{
  list: SysVersion[]
  total: number
  page: number
  pageSize: number
}>

// 删除版本管理
export const deleteSysVersion = (params: { ID: number }): Promise<MessageResponse> =>
  request({ url: '/sysVersion/deleteSysVersion', method: 'delete', params })

// 批量删除版本管理
export const deleteSysVersionByIds = (params: { IDs: number[] }): Promise<MessageResponse> =>
  request({ url: '/sysVersion/deleteSysVersionByIds', method: 'delete', params })

// 用id查询版本管理
export const findSysVersion = (params: { ID: number }): Promise<ApiResponse<SysVersion>> =>
  request({ url: '/sysVersion/findSysVersion', method: 'get', params })

// 分页获取版本管理列表
export const getSysVersionList = (params: VersionQuery): Promise<SysVersionListResponse> =>
  request({ url: '/sysVersion/getSysVersionList', method: 'get', params })

// 导出版本数据
export const exportVersion = (data: ExportVersionRequest): Promise<MessageResponse> =>
  request({ url: '/sysVersion/exportVersion', method: 'post', data })

// 下载版本JSON数据：非统一 JSON 响应由请求拦截器保留 AxiosResponse
export const downloadVersionJson = (params: { ID: number }): Promise<AxiosResponse<Blob>> =>
  request({ url: '/sysVersion/downloadVersionJson', method: 'get', params, responseType: 'blob' })

// 导入版本数据
export const importVersion = (data: VersionPackage): Promise<MessageResponse> =>
  request({ url: '/sysVersion/importVersion', method: 'post', data })
