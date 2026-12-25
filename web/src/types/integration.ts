export type SystemType = 'kingdee' | 'lingxing' | 'beisen' | 'feishu'

export type SyncType =
  | 'sales_order_lingxing_to_kingdee'
  | 'warehouse_kingdee_to_lingxing'
  | 'material_kingdee_to_lingxing'

export interface PageResult<T> {
  list: T[]
  total: number
  page: number
  pageSize: number
}

export interface PageParams {
  page?: number
  pageSize?: number
}

export interface ConnectionConfig {
  id: number
  createdAt: string
  updatedAt: string
  name: string
  systemType: SystemType
  baseUrl: string
  tenantId: string
  accountId: string
  appKey: string
  appSecret: string
  username: string
  password: string
  extraConfigJson: string
  isActive: boolean
  isDefault: boolean
  remark: string
}

export interface SaveConfigPayload {
  id?: number
  name: string
  systemType: SystemType
  baseUrl: string
  tenantId: string
  accountId: string
  appKey: string
  appSecret: string
  username: string
  password: string
  preserveSecrets: boolean
  extraConfigJson: string
  isActive: boolean
  isDefault: boolean
  remark: string
}

export interface ConnectionTestResult {
  ok: boolean
  message: string
}

export interface Mapping {
  ID: number
  CreatedAt: string
  UpdatedAt: string
  mappingType: string
  sourceSystem: SystemType
  sourceCode: string
  sourceName: string
  targetSystem: SystemType
  targetCode: string
  targetName: string
  profileId: string
  isActive: boolean
  remark: string
}

export type SaveMappingPayload = Omit<
  Mapping,
  'ID' | 'CreatedAt' | 'UpdatedAt'
> & { id?: number }

export interface MappingListParams extends PageParams {
  mappingType?: string
  sourceSystem?: string
  targetSystem?: string
  keyword?: string
}

export interface ManualSyncPayload {
  startTime?: string
  endTime?: string
  fullSync?: boolean
}

export interface SyncRun {
  runId: string
  syncType: SyncType
  triggerType: string
  status: string
  totalCount: number
  successCount: number
  failedCount: number
  skippedCount: number
  summary: string
}

export interface RunLog extends Omit<SyncRun, 'runId'> {
  ID: number
  runId: string
  startedAt: string
  finishedAt: string | null
}

export interface SyncRecord {
  ID: number
  CreatedAt: string
  UpdatedAt: string
  runId: string
  syncType: SyncType
  sourceSystem: SystemType
  sourceBizNo: string
  sourceUpdatedAt: string | null
  targetSystem: SystemType
  targetBizType: string
  targetBizNo: string
  targetBizId: string
  idempotencyKey: string
  status: string
  retryCount: number
  nextRetryAt: string | null
  lastErrorCode: string
  lastErrorMessage: string
  lastPayloadSnapshot: string
}

export interface RunLogParams extends PageParams {
  syncType?: string
  triggerType?: string
  status?: string
}

export interface RecordParams extends PageParams {
  syncType?: string
  status?: string
  sourceBizNo?: string
  targetBizNo?: string
  lastErrorCode?: string
  runId?: string
}

export interface RetryPayload {
  recordId?: number
  runId?: string
}

export type ScheduleType = SyncType | 'retry'

export interface Schedule {
  scheduleType: ScheduleType
  enabled: boolean
  intervalMinutes: number
  nextRunAt: string | null
  lastRunAt: string | null
  lastStatus: string
  lastMessage: string
  lastRunId: string
  updatedBy: number
}

export interface ScheduleList {
  list: Schedule[]
  intervals: number[]
}

export interface UpdateSchedulePayload {
  scheduleType: ScheduleType
  enabled: boolean
  intervalMinutes: number
}
