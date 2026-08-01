export interface Authority {
  authorityId?: string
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
