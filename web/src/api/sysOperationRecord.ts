import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'

type MessageResponse = ApiResponse<RecordPayload>
type OperationRecordListResponse = ApiResponse<{
  list: RecordPayload[]
  total: number
  page: number
  pageSize: number
}>

// 删除操作记录
export const deleteSysOperationRecord = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/sysOperationRecord/deleteSysOperationRecord', method: 'delete', data })

// 批量删除操作记录
export const deleteSysOperationRecordByIds = (
  data: RecordPayload
): Promise<MessageResponse> =>
  request({
    url: '/sysOperationRecord/deleteSysOperationRecordByIds',
    method: 'delete',
    data
  })

// 分页获取操作记录列表
export const getSysOperationRecordList = (
  params: RecordPayload
): Promise<OperationRecordListResponse> =>
  request({
    url: '/sysOperationRecord/getSysOperationRecordList',
    method: 'get',
    params
  })
