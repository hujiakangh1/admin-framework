import { request } from '@/utils/request'
import type { ApiResponse } from '@/types/api'
import type {
  ConnectionConfig,
  ConnectionTestResult,
  ManualSyncPayload,
  Mapping,
  MappingListParams,
  PageParams,
  PageResult,
  RecordParams,
  RetryPayload,
  RunLog,
  RunLogParams,
  Schedule,
  ScheduleList,
  SaveConfigPayload,
  SaveMappingPayload,
  SyncRecord,
  SyncRun,
  SyncType,
  SystemType,
  UpdateSchedulePayload
} from '@/types/integration'

const base = '/integration/kingdeeLingxing'

const syncPaths: Record<SyncType, string> = {
  sales_order_lingxing_to_kingdee: 'salesOrder',
  warehouse_kingdee_to_lingxing: 'warehouse',
  material_kingdee_to_lingxing: 'material'
}

export const getConfigList = (
  params: PageParams & { systemType?: SystemType; keyword?: string }
) =>
  request<ApiResponse<PageResult<ConnectionConfig>>>({
    url: `${base}/configList`,
    method: 'get',
    params
  })

export const saveConfig = (data: SaveConfigPayload) =>
  request<ApiResponse<ConnectionConfig>>({
    url: `${base}/config`,
    method: data.id ? 'put' : 'post',
    data
  })

export const setDefaultConfig = (data: {
  id: number
  systemType: SystemType
}) =>
  request<ApiResponse>({
    url: `${base}/config/setDefault`,
    method: 'post',
    data
  })

export const testConnection = (data: { id: number; systemType: SystemType }) =>
  request<ApiResponse<ConnectionTestResult>>({
    url: `${base}/config/testConnection`,
    method: 'post',
    data
  })

export const getMappingList = (params: MappingListParams) =>
  request<ApiResponse<PageResult<Mapping>>>({
    url: `${base}/mappingList`,
    method: 'get',
    params
  })

export const saveMapping = (data: SaveMappingPayload) =>
  request<ApiResponse<Mapping>>({
    url: `${base}/mapping`,
    method: 'post',
    data
  })

export const runSync = (syncType: SyncType, data: ManualSyncPayload = {}) =>
  request<ApiResponse<SyncRun | null>>({
    url: `${base}/sync/${syncPaths[syncType]}/run`,
    method: 'post',
    data
  })

export const retrySync = (data: RetryPayload) =>
  request<ApiResponse<{ runs: SyncRun[] } | null>>({
    url: `${base}/sync/retry`,
    method: 'post',
    data
  })

export const getSyncLogList = (params: RunLogParams) =>
  request<ApiResponse<PageResult<RunLog>>>({
    url: `${base}/sync/logList`,
    method: 'get',
    params
  })

export const getSyncRecordList = (params: RecordParams) =>
  request<ApiResponse<PageResult<SyncRecord>>>({
    url: `${base}/sync/recordList`,
    method: 'get',
    params
  })

export const getSyncRecord = (id: number) =>
  request<ApiResponse<SyncRecord>>({
    url: `${base}/sync/record`,
    method: 'get',
    params: { id }
  })

export const getScheduleList = () =>
  request<ApiResponse<ScheduleList>>({
    url: `${base}/sync/scheduleList`,
    method: 'get'
  })

export const updateSchedule = (data: UpdateSchedulePayload) =>
  request<ApiResponse<Schedule>>({
    url: `${base}/sync/schedule`,
    method: 'put',
    data
  })
