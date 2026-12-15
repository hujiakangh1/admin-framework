import { describe, expect, it } from 'vitest'
import type { ConnectionConfig } from '@/types/integration'
import {
  emptyForm,
  formFromConfig,
  mustReenterSecrets,
  toPayload,
  validateForm
} from './connectionForm'

const saved: ConnectionConfig = {
  id: 7,
  createdAt: '',
  updatedAt: '',
  name: '金蝶正式',
  systemType: 'kingdee',
  baseUrl: 'https://erp.example.com/K3Cloud',
  tenantId: '',
  accountId: 'DC01',
  appKey: 'ap****ey',
  appSecret: '****',
  username: '****',
  password: '',
  extraConfigJson: '{"authMode":"app","lcid":1033}',
  isActive: true,
  isDefault: true,
  remark: ''
}

describe('connection form', () => {
  it('starts editing with saved credentials preserved', () => {
    const form = formFromConfig(saved)
    expect(form.preserveSecrets).toBe(true)
    expect(form.hasSavedSecrets).toBe(true)
    expect(form.appSecret).toBe('')
    expect(form.authMode).toBe('app')
    expect(form.lcid).toBe(1033)
    expect(toPayload(form)).toMatchObject({
      id: 7,
      appKey: 'ap****ey',
      appSecret: '',
      username: '',
      password: '',
      preserveSecrets: true,
      extraConfigJson: '{"authMode":"app","lcid":1033}'
    })
  })

  it('requires re-entering credentials after the address changes', () => {
    const form = formFromConfig(saved)
    form.baseUrl = 'https://erp2.example.com/K3Cloud'
    expect(mustReenterSecrets(form)).toBe(true)
    expect(validateForm(form)).toBe('修改接口地址后必须重新填写全部凭据')
    form.preserveSecrets = false
    form.appSecret = 'new-secret'
    form.username = 'integration'
    expect(validateForm(form)).toBeNull()
    expect(toPayload(form).preserveSecrets).toBe(false)
  })

  it('rejects replacing only some saved credentials', () => {
    const form = formFromConfig(saved)
    form.preserveSecrets = false
    form.appSecret = 'new-secret'
    expect(validateForm(form)).toBe('请重新填写已保存的全部凭据：用户名')
  })

  it('builds lingxing payloads without kingdee options', () => {
    const form = emptyForm('lingxing')
    form.name = '领星'
    form.baseUrl = 'https://openapi.lingxing.com'
    form.authMode = 'password'
    form.lcid = 2052
    expect(validateForm(form)).toBeNull()
    expect(toPayload(form)).toMatchObject({
      systemType: 'lingxing',
      extraConfigJson: '{}',
      preserveSecrets: false
    })
  })

  it('requires a name and an http(s) address', () => {
    const form = emptyForm('kingdee')
    expect(validateForm(form)).toBe('请填写连接名称')
    form.name = 'x'
    form.baseUrl = 'ftp://erp.example.com'
    expect(validateForm(form)).toBe('接口地址必须以 http:// 或 https:// 开头')
  })
})
