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
  // Kingdee sales order and master data options.
  externalOrderNoField: string
  salesOrderBillType: string
  salerNumber: string
  saleDeptNumber: string
  taxRate?: number
  useOrgNumber: string
  // Custom Kingdee field that holds the Beisen ID on every form.
  beisenIdField: string
  // Custom Kingdee field that holds the Feishu approval number.
  approvalNoField: string
  // Kingdee calls per day to warn about.
  dailyCallLimit?: number
  // Lingxing first-pull window when no cursor exists.
  initialLookbackHours?: number
  // Beisen root organization and comma-separated employment types.
  rootOrgId: string
  employTypes: string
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
  baseUrl: systemType === 'feishu' ? 'https://open.feishu.cn' : '',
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
  externalOrderNoField: '',
  salesOrderBillType: '',
  salerNumber: '',
  saleDeptNumber: '',
  taxRate: undefined,
  useOrgNumber: '',
  beisenIdField: '',
  approvalNoField: '',
  dailyCallLimit: undefined,
  initialLookbackHours: undefined,
  rootOrgId: '',
  employTypes: systemType === 'beisen' ? '0,2' : '',
  isActive: true,
  isDefault: false,
  remark: ''
})

type StoredOptions = Pick<
  ConnectionForm,
  | 'authMode'
  | 'lcid'
  | 'externalOrderNoField'
  | 'salesOrderBillType'
  | 'salerNumber'
  | 'saleDeptNumber'
  | 'taxRate'
  | 'useOrgNumber'
  | 'beisenIdField'
  | 'approvalNoField'
  | 'dailyCallLimit'
  | 'initialLookbackHours'
  | 'rootOrgId'
  | 'employTypes'
>

const text = (value: unknown) => (typeof value === 'string' ? value : '')
const num = (value: unknown) => (typeof value === 'number' ? value : undefined)

function parseOptions(raw: string): StoredOptions {
  let parsed: Record<string, unknown> = {}
  try {
    parsed = raw ? JSON.parse(raw) : {}
  } catch {
    parsed = {}
  }
  return {
    authMode:
      parsed.authMode === 'app' || parsed.authMode === 'password'
        ? parsed.authMode
        : '',
    lcid: num(parsed.lcid),
    externalOrderNoField: text(parsed.externalOrderNoField),
    salesOrderBillType: text(parsed.salesOrderBillType),
    salerNumber: text(parsed.salerNumber),
    saleDeptNumber: text(parsed.saleDeptNumber),
    taxRate: num(parsed.taxRate),
    useOrgNumber: text(parsed.useOrgNumber),
    beisenIdField: text(parsed.beisenIdField),
    approvalNoField: text(parsed.approvalNoField),
    dailyCallLimit: num(parsed.dailyCallLimit),
    initialLookbackHours: num(parsed.initialLookbackHours),
    rootOrgId: String(num(parsed.rootOrgId) ?? ''),
    employTypes: Array.isArray(parsed.employTypes)
      ? parsed.employTypes.join(',')
      : ''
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
    ...options,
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

const rootOrgId = (form: ConnectionForm) => {
  const value = form.rootOrgId.trim()
  const id = Number(value)
  return /^\d+$/.test(value) && Number.isSafeInteger(id) && id > 0
    ? id
    : undefined
}

// Empty means the server default; undefined means invalid input.
const employTypes = (form: ConnectionForm) => {
  if (!form.employTypes.trim()) return []
  const parts = form.employTypes.split(/[,，]/).map((part) => part.trim())
  if (!parts.every((part) => /^\d{1,9}$/.test(part))) return undefined
  const values = parts.map(Number)
  return new Set(values).size === values.length ? values : undefined
}

const fieldKeyPattern = /^F[A-Za-z0-9_]{1,63}$/

function validateOptions(form: ConnectionForm): string | null {
  if (form.systemType === 'kingdee') {
    const field = form.externalOrderNoField.trim()
    if (field && !fieldKeyPattern.test(field)) {
      return '领星单号字段标识须以 F 开头，只含字母、数字、下划线'
    }
    const idField = form.beisenIdField.trim()
    if (idField && !fieldKeyPattern.test(idField)) {
      return '北森 ID 字段标识须以 F 开头，只含字母、数字、下划线'
    }
    const approvalField = form.approvalNoField.trim()
    if (approvalField && !fieldKeyPattern.test(approvalField)) {
      return '飞书审批编号字段标识须以 F 开头，只含字母、数字、下划线'
    }
    if (form.taxRate != null && (form.taxRate < 0 || form.taxRate > 100)) {
      return '税率须在 0 到 100 之间'
    }
    const limit = form.dailyCallLimit
    if (limit != null && (!Number.isInteger(limit) || limit < 1)) {
      return '每日调用上限须为大于 0 的整数'
    }
    return null
  }
  if (form.systemType === 'beisen') {
    if (!rootOrgId(form)) return '根组织 ID 须为大于 0 的整数'
    if (!employTypes(form)) return '雇佣类型须为不重复的数字，用逗号分隔'
    return null
  }
  if (form.systemType === 'feishu') {
    return /\/open-apis(\/|$)/i.test(form.baseUrl.trim())
      ? '飞书接口地址只填域名，不要带 /open-apis'
      : null
  }
  const hours = form.initialLookbackHours
  if (hours != null && (!Number.isInteger(hours) || hours < 1 || hours > 720)) {
    return '首次回看小时数须为 1 到 720 的整数'
  }
  return null
}

export function validateForm(form: ConnectionForm): string | null {
  if (!form.name.trim()) return '请填写连接名称'
  if (!/^https?:\/\/[^\s]+$/i.test(form.baseUrl.trim())) {
    return '接口地址必须以 http:// 或 https:// 开头'
  }
  const optionError = validateOptions(form)
  if (optionError) return optionError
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
  const options: Record<string, string | number | number[]> = {}
  if (form.systemType === 'kingdee') {
    if (form.authMode) options.authMode = form.authMode
    if (form.lcid) options.lcid = form.lcid
    const texts = {
      externalOrderNoField: form.externalOrderNoField,
      salesOrderBillType: form.salesOrderBillType,
      salerNumber: form.salerNumber,
      saleDeptNumber: form.saleDeptNumber,
      beisenIdField: form.beisenIdField,
      approvalNoField: form.approvalNoField
    }
    for (const [key, value] of Object.entries(texts)) {
      if (value.trim()) options[key] = value.trim()
    }
    if (form.taxRate != null) options.taxRate = form.taxRate
    if (form.useOrgNumber.trim())
      options.useOrgNumber = form.useOrgNumber.trim()
    if (form.dailyCallLimit) options.dailyCallLimit = form.dailyCallLimit
  } else if (form.systemType === 'beisen') {
    const id = rootOrgId(form)
    const types = employTypes(form)
    if (id) options.rootOrgId = id
    if (types?.length) options.employTypes = types
  } else if (form.systemType === 'lingxing' && form.initialLookbackHours) {
    options.initialLookbackHours = form.initialLookbackHours
  }
  const extraConfigJson = JSON.stringify(options)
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
