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

/**
 * entry：凭证已通过，但菜单或首页加载失败；no-home：角色没有可用首页。
 * 这两种情况都已清除登录状态，可以直接重新登录。
 */
export type LoginFailureReason =
  | 'rejected'
  | 'network'
  | 'timeout'
  | 'unknown'
  | 'entry'
  | 'no-home'

/** 服务端 /base/login 失败时 data.reason 的取值 */
export type LoginRejection =
  | 'captcha_invalid'
  | 'invalid_credentials'
  | 'user_disabled'

export interface LoginRejectedResult {
  reason?: LoginRejection
}

export interface LoginOutcome {
  ok: boolean
  reason?: LoginFailureReason
  /** 服务端给出的失败类型；旧版后端不返回 */
  rejection?: LoginRejection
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
