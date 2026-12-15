export interface Authority {
  authorityId?: number | string
  authorityName?: string
  defaultRouter?: string
  [key: string]: unknown
}

export interface UserInfo {
  ID?: number | string
  uuid: string
  username?: string
  nickName: string
  headerImg: string
  authority: Authority
  originSetting?: Record<string, unknown>
  [key: string]: unknown
}

export interface LoginPayload {
  username: string
  password: string
  captcha?: string
  captchaId?: string
}

export interface LoginResult {
  user: UserInfo
  token: string
}

export type LoginFailureReason = 'rejected' | 'network' | 'timeout' | 'unknown'

export interface LoginOutcome {
  ok: boolean
  reason?: LoginFailureReason
  /** 服务端返回的失败原因，如“用户名不存在或者密码错误”“验证码错误” */
  message?: string
}

export interface CaptchaResult {
  captchaLength: number
  captchaId: string
  openCaptcha: boolean
  picPath: string
}

export interface UserListItem extends UserInfo {
  userName?: string
  phone?: string
  email?: string
  enable?: number
  authorities?: Authority[]
  authorityIds?: Array<number | string>
}

export interface PageResult<T> {
  list: T[]
  total: number
  page: number
  pageSize: number
}
