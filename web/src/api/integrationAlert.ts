import { request } from '@/utils/request'
import type { ApiResponse } from '@/types/api'
import type { AlertPayload, AlertSetting } from '@/types/integrationAlert'

const base = '/integration/alert'

export const getAlertSetting = () =>
  request<ApiResponse<AlertSetting>>({ url: `${base}/setting`, method: 'get' })

export const saveAlertSetting = (data: AlertPayload) =>
  request<ApiResponse<AlertSetting>>({
    url: `${base}/setting`,
    method: 'put',
    data
  })

export const testAlert = (data: AlertPayload) =>
  request<ApiResponse>({ url: `${base}/test`, method: 'post', data })
