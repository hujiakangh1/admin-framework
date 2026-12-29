import { request } from '@/utils/request'
import type { ApiResponse } from '@/types/api'
import type { PageResult } from '@/types/integration'
import type {
  ReconcileActionPayload,
  ReconcileItem,
  ReconcileItemParams,
  ReconcileOverview
} from '@/types/integrationReconcile'

const base = '/integration/reconcile'

export const getReconcileOverview = () =>
  request<ApiResponse<ReconcileOverview>>({
    url: `${base}/overview`,
    method: 'get'
  })

export const saveReconcileSetting = (data: {
  enabled: boolean
  runAt: string
}) => request<ApiResponse>({ url: `${base}/setting`, method: 'put', data })

export const runReconcile = () =>
  request<ApiResponse>({ url: `${base}/run`, method: 'post' })

export const getReconcileItems = (params: ReconcileItemParams) =>
  request<ApiResponse<PageResult<ReconcileItem>>>({
    url: `${base}/itemList`,
    method: 'get',
    params
  })

// Returns how many were changed.
export const actOnReconcileItems = (data: ReconcileActionPayload) =>
  request<ApiResponse<number>>({
    url: `${base}/item/action`,
    method: 'post',
    data
  })
