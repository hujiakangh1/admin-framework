import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'
import type { AuthorityRecord } from '@/types/authority'

type MessageResponse = ApiResponse<RecordPayload>

export const getAuthorityList = (
  data: RecordPayload = {}
): Promise<ApiResponse<AuthorityRecord[]>> =>
  request({ url: '/authority/getAuthorityList', method: 'post', data })

export const deleteAuthority = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/authority/deleteAuthority', method: 'post', data })

export const createAuthority = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/authority/createAuthority', method: 'post', data })

export const copyAuthority = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/authority/copyAuthority', method: 'post', data })

export const setDataAuthority = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/authority/setDataAuthority', method: 'post', data })

export const updateAuthority = (data: RecordPayload): Promise<ApiResponse<{ authority: AuthorityRecord }>> =>
  request({ url: '/authority/updateAuthority', method: 'put', data })

export const getUsersByAuthorityId = (
  authorityId: number
): Promise<ApiResponse<number[]>> =>
  request({
    url: '/authority/getUsersByAuthority',
    method: 'get',
    params: { authorityId }
  })

export const setRoleUsers = (data: {
  authorityId: number
  userIds: number[]
}): Promise<MessageResponse> =>
  request({ url: '/authority/setRoleUsers', method: 'post', data })
