import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'

export interface ExportCondition {
  ID?: number
  templateID?: string
  from: string
  column: string
  operator: string
}
export interface ExportJoin {
  ID?: number
  templateID?: string
  joins: string
  table: string
  on: string
}
export interface SysExportTemplate {
  ID?: number
  CreatedAt?: string
  UpdatedAt?: string
  dbName?: string
  name: string
  tableName: string
  templateID: string
  templateInfo: string
  sql: string
  importSql: string
  limit: number | null
  order: string
  conditions: ExportCondition[]
  joinTemplate: ExportJoin[]
}
export type ExportTemplateQuery = {
  page: number
  pageSize: number
  startCreatedAt?: Date
  endCreatedAt?: Date
  name?: string
  tableName?: string
  templateID?: string
}
type MessageResponse = ApiResponse<RecordPayload>
type ExportTemplateListResponse = ApiResponse<{
  list: SysExportTemplate[]
  total: number
  page: number
  pageSize: number
}>

// 创建导出模板
export const createSysExportTemplate = (data: SysExportTemplate): Promise<MessageResponse> =>
  request({ url: '/sysExportTemplate/createSysExportTemplate', method: 'post', data })

// 删除导出模板
export const deleteSysExportTemplate = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/sysExportTemplate/deleteSysExportTemplate', method: 'delete', data })

// 批量删除导出模板
export const deleteSysExportTemplateByIds = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/sysExportTemplate/deleteSysExportTemplateByIds', method: 'delete', data })

// 更新导出模板
export const updateSysExportTemplate = (data: SysExportTemplate): Promise<MessageResponse> =>
  request({ url: '/sysExportTemplate/updateSysExportTemplate', method: 'put', data })

// 用id查询导出模板
export const findSysExportTemplate = (
  params: { ID: number }
): Promise<ApiResponse<{ resysExportTemplate: SysExportTemplate }>> =>
  request({ url: '/sysExportTemplate/findSysExportTemplate', method: 'get', params })

// 分页获取导出模板列表
export const getSysExportTemplateList = (
  params: ExportTemplateQuery
): Promise<ExportTemplateListResponse> =>
  request({ url: '/sysExportTemplate/getSysExportTemplateList', method: 'get', params })

// 导出表格token
export const exportExcel = (params: RecordPayload): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/sysExportTemplate/exportExcel', method: 'get', params })

// 导出表格模板
export const exportTemplate = (params: RecordPayload): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/sysExportTemplate/exportTemplate', method: 'get', params })

// 预览最终生成的SQL
export const previewSQL = (params: { templateID: string; params: string }): Promise<ApiResponse<{ sql: string }>> =>
  request({ url: '/sysExportTemplate/previewSQL', method: 'get', params })
