import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'
import type {
  CaptchaResult,
  LoginPayload,
  LoginResult,
  PageResult,
  UserInfo,
  UserListItem
} from '@/types/user'

type UserInfoResponse = ApiResponse<{ userInfo: UserInfo }>
type LoginResponse = ApiResponse<LoginResult>
type MessageResponse = ApiResponse<RecordPayload>

// 登录页自行展示加载态与错误原因：走 publicRequest，跳过全局遮罩、错误弹窗与 Toast。
const LOGIN_REQUEST_TIMEOUT = 15000

export const login = (data: LoginPayload): Promise<LoginResponse> =>
  request({
    url: '/base/login',
    method: 'post',
    data,
    publicRequest: true,
    timeout: LOGIN_REQUEST_TIMEOUT
  })

export const captcha = (): Promise<ApiResponse<CaptchaResult>> =>
  request({
    url: '/base/captcha',
    method: 'post',
    publicRequest: true,
    timeout: LOGIN_REQUEST_TIMEOUT
  })

export const register = (data: RecordPayload): Promise<MessageResponse> =>
  request({
    url: '/user/admin_register',
    method: 'post',
    data
  })

export const changePassword = (data: RecordPayload): Promise<MessageResponse> =>
  request({
    url: '/user/changePassword',
    method: 'post',
    data
  })

export const getUserList = (
  data: RecordPayload
): Promise<ApiResponse<PageResult<UserListItem>>> =>
  request({
    url: '/user/getUserList',
    method: 'post',
    data
  })

export const setUserAuthority = (data: RecordPayload): Promise<MessageResponse> =>
  request({
    url: '/user/setUserAuthority',
    method: 'post',
    data
  })

export const deleteUser = (data: RecordPayload): Promise<MessageResponse> =>
  request({
    url: '/user/deleteUser',
    method: 'delete',
    data
  })

export const setUserInfo = (data: RecordPayload): Promise<MessageResponse> =>
  request({
    url: '/user/setUserInfo',
    method: 'put',
    data
  })

export const setSelfInfo = (data: RecordPayload): Promise<MessageResponse> =>
  request({
    url: '/user/setSelfInfo',
    method: 'put',
    data
  })

export const setSelfSetting = (data: RecordPayload): Promise<MessageResponse> =>
  request({
    url: '/user/setSelfSetting',
    method: 'put',
    data
  })

export const setUserAuthorities = (data: RecordPayload): Promise<MessageResponse> =>
  request({
    url: '/user/setUserAuthorities',
    method: 'post',
    data
  })

export const getUserInfo = (): Promise<UserInfoResponse> =>
  request({
    url: '/user/getUserInfo',
    method: 'get'
  })

export const resetPassword = (data: RecordPayload): Promise<MessageResponse> =>
  request({
    url: '/user/resetPassword',
    method: 'post',
    data
  })
