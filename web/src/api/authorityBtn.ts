import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'

type MessageResponse = ApiResponse<RecordPayload>

export const getAuthorityBtnApi = (data: RecordPayload): Promise<ApiResponse<RecordPayload>> =>
  request({
    url: '/authorityBtn/getAuthorityBtn',
    method: 'post',
    data
  })

export const setAuthorityBtnApi = (data: RecordPayload): Promise<MessageResponse> =>
  request({
    url: '/authorityBtn/setAuthorityBtn',
    method: 'post',
    data
  })

export const canRemoveAuthorityBtnApi = (
  params: RecordPayload
): Promise<MessageResponse> =>
  request({
    url: '/authorityBtn/canRemoveAuthorityBtn',
    method: 'post',
    params
  })
