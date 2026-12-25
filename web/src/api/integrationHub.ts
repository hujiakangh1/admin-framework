import { request } from '@/utils/request'
import type { ApiResponse } from '@/types/api'
import type { PageResult } from '@/types/integration'
import type {
  HubActionPayload,
  HubActionResult,
  HubFlowPayload,
  HubOverview,
  HubTask,
  HubTaskDetail,
  HubTaskParams
} from '@/types/integrationHub'

const base = '/integration/hub'

export const getHubFlows = () =>
  request<ApiResponse<HubOverview>>({ url: `${base}/flowList`, method: 'get' })

export const updateHubFlow = (data: HubFlowPayload) =>
  request<ApiResponse>({ url: `${base}/flow`, method: 'put', data })

export const runHubFlow = (flow: string) =>
  request<ApiResponse>({
    url: `${base}/flow/run`,
    method: 'post',
    data: { flow }
  })

// count is the number the operator has seen.
export const approveHubFlow = (flow: string, count: number) =>
  request<ApiResponse>({
    url: `${base}/flow/approve`,
    method: 'post',
    data: { flow, count }
  })

export const getHubTasks = (params: HubTaskParams) =>
  request<ApiResponse<PageResult<HubTask>>>({
    url: `${base}/taskList`,
    method: 'get',
    params
  })

export const getHubTask = (id: number) =>
  request<ApiResponse<HubTaskDetail>>({
    url: `${base}/task`,
    method: 'get',
    params: { id }
  })

export const actOnHubTasks = (data: HubActionPayload) =>
  request<ApiResponse<HubActionResult>>({
    url: `${base}/task/action`,
    method: 'post',
    data
  })
