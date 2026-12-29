import type { AxiosError } from 'axios'
import { request } from '@/utils/request'
import type { ApiResponse } from '@/types/api'
import type {
  RdLineInput,
  RdReviewInput,
  RdReviewItem,
  RdWeek
} from '@/types/rdProject'

// The timesheet page has its own sign-in and never uses the admin one.
const tokenKey = 'rd-timesheet-token'

export const timesheetToken = {
  get: () => sessionStorage.getItem(tokenKey) ?? '',
  set: (token: string) => sessionStorage.setItem(tokenKey, token),
  clear: () => sessionStorage.removeItem(tokenKey)
}

export class SignedOutError extends Error {}

async function call<T>(
  method: 'get' | 'post' | 'put',
  url: string,
  payload: { params?: unknown; data?: unknown } = {}
): Promise<T> {
  let reply: ApiResponse<T>
  try {
    reply = await request<ApiResponse<T>>({
      url: `/rd/my${url}`,
      method,
      ...payload,
      headers: { 'x-rd-token': timesheetToken.get() },
      publicRequest: true
    })
  } catch (error) {
    if ((error as AxiosError).response?.status === 401) {
      timesheetToken.clear()
      throw new SignedOutError('登录已失效，请重新登录')
    }
    throw new Error('网络不稳定，请稍后重试')
  }
  if (reply.code !== 0) throw new Error(reply.msg)
  return reply.data
}

export const getLoginUrl = (redirectUri: string, state: string) =>
  call<string>('get', '/loginUrl', { params: { redirectUri, state } })
export const signIn = (code: string, redirectUri: string) =>
  call<string>('post', '/login', { data: { code, redirectUri } })
export const getMyWeek = (monday: string) =>
  call<RdWeek>('get', '/week', { params: { monday } })
export const saveMyWeek = (data: {
  monday: string
  lines: RdLineInput[]
  submit: boolean
}) => call<null>('put', '/week', { data })
export const getMyReviews = (status: string) =>
  call<RdReviewItem[]>('get', '/reviewList', { params: { status } })
export const reviewMine = (data: RdReviewInput) =>
  call<null>('post', '/review', { data })
