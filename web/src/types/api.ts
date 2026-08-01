export interface ApiResponse<T = unknown> {
  code: number
  data: T
  msg: string
}

export interface PageInfo {
  page: number
  pageSize: number
  total?: number
}

export type RecordPayload = Record<string, unknown>
