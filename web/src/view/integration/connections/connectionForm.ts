import type {
  ConnectionConfig,
  SaveConfigPayload,
  SystemType
} from '@/types/integration'

export type AuthMode = '' | 'app' | 'password'

export interface ConnectionForm {
  id?: number
  name: string
  systemType: SystemType
  baseUrl: string
  originalBaseUrl: string
  tenantId: string
  accountId: string
  appKey: string
  appSecret: string
  username: string
  password: string
  // Which credentials the saved record already holds.
  savedSecrets: SecretField[]
  hasSavedSecrets: boolean
  preserveSecrets: boolean
  authMode: AuthMode
  lcid?: number
  isActive: boolean
  isDefault: boolean
  remark: string
}

type SecretField = 'appSecret' | 'username' | 'password'

const secretLabels: Record<SecretField, string> = {
  appSecret: '应用密钥',
  username: '用户名',
  password: '密码'
}

export const emptyForm = (systemType: SystemType): ConnectionForm => ({
  name: '',
  systemType,
  baseUrl: '',
  originalBaseUrl: '',
  tenantId: '',
  accountId: '',
  appKey: '',
  appSecret: '',
  username: '',
  password: '',
  savedSecrets: [],
  hasSavedSecrets: false,
  preserveSecrets: false,
  authMode: systemType === 'kingdee' ? 'app' : '',
  lcid: undefined,
  isActive: true,
  isDefault: false,
  remark: ''
})

function parseOptions(raw: string): { authMode: AuthMode; lcid?: number } {
  try {
    const parsed = raw ? JSON.parse(raw) : {}
    return {
      authMode:
        parsed.authMode === 'app' || parsed.authMode === 'password'
          ? parsed.authMode
          : '',
      lcid: typeof parsed.lcid === 'number' ? parsed.lcid : undefined
    }
  } catch {
    return { authMode: '' }
  }
}

export function formFromConfig(config: ConnectionConfig): ConnectionForm {
  const savedSecrets = (['appSecret', 'username', 'password'] as const).filter(
    (field) => config[field] !== ''
  )
  const options = parseOptions(config.extraConfigJson)
  return {
    ...emptyForm(config.systemType),
    id: config.id,
    name: config.name,
    baseUrl: config.baseUrl,
    originalBaseUrl: config.baseUrl,
    tenantId: config.tenantId,
    accountId: config.accountId,
    // A masked AppKey sent back unchanged keeps the stored value.
    appKey: config.appKey,
    savedSecrets,
    hasSavedSecrets: savedSecrets.length > 0,
    preserveSecrets: savedSecrets.length > 0,
    authMode: options.authMode,
    lcid: options.lcid,
    isActive: config.isActive,
    isDefault: config.isDefault,
    remark: config.remark
  }
}

const normalizeUrl = (value: string) => value.trim().replace(/\/+$/, '')

export const mustReenterSecrets = (form: ConnectionForm) =>
  Boolean(form.id) &&
  form.hasSavedSecrets &&
  normalizeUrl(form.baseUrl) !== normalizeUrl(form.originalBaseUrl)

export function validateForm(form: ConnectionForm): string | null {
  if (!form.name.trim()) return '请填写连接名称'
  if (!/^https?:\/\/[^\s]+$/i.test(form.baseUrl.trim())) {
    return '接口地址必须以 http:// 或 https:// 开头'
  }
  if (form.preserveSecrets) {
    if (mustReenterSecrets(form)) return '修改接口地址后必须重新填写全部凭据'
    return null
  }
  const missing = form.savedSecrets.filter((field) => !form[field])
  if (missing.length > 0) {
    return `请重新填写已保存的全部凭据：${missing
      .map((field) => secretLabels[field])
      .join('、')}`
  }
  return null
}

export function toPayload(form: ConnectionForm): SaveConfigPayload {
  const preserve = form.preserveSecrets && form.hasSavedSecrets
  let extraConfigJson = '{}'
  if (form.systemType === 'kingdee') {
    const options: Record<string, string | number> = {}
    if (form.authMode) options.authMode = form.authMode
    if (form.lcid) options.lcid = form.lcid
    extraConfigJson = JSON.stringify(options)
  }
  return {
    id: form.id,
    name: form.name.trim(),
    systemType: form.systemType,
    baseUrl: form.baseUrl.trim(),
    tenantId: form.tenantId,
    accountId: form.accountId.trim(),
    appKey: form.appKey.trim(),
    appSecret: preserve ? '' : form.appSecret,
    username: preserve ? '' : form.username,
    password: preserve ? '' : form.password,
    preserveSecrets: preserve,
    extraConfigJson,
    isActive: form.isActive,
    isDefault: form.isDefault,
    remark: form.remark
  }
}
