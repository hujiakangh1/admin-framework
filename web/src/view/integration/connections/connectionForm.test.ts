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

  it('round-trips kingdee sales order options', () => {
    const form = formFromConfig({
      ...saved,
      extraConfigJson:
        '{"authMode":"app","externalOrderNoField":"F_ABC_LxOrderNo","taxRate":13,"useOrgNumber":"100","salerNumber":"S01","saleDeptNumber":"D01","salesOrderBillType":"XSDD02"}'
    })
    expect(form.externalOrderNoField).toBe('F_ABC_LxOrderNo')
    expect(form.taxRate).toBe(13)
    expect(JSON.parse(toPayload(form).extraConfigJson)).toEqual({
      authMode: 'app',
      externalOrderNoField: 'F_ABC_LxOrderNo',
      salesOrderBillType: 'XSDD02',
      salerNumber: 'S01',
      saleDeptNumber: 'D01',
      taxRate: 13,
      useOrgNumber: '100'
    })
  })

  it('omits empty kingdee options', () => {
    const form = emptyForm('kingdee')
    form.externalOrderNoField = '  '
    expect(toPayload(form).extraConfigJson).toBe('{"authMode":"app"}')
  })

  it('keeps a zero tax rate', () => {
    const form = emptyForm('kingdee')
    form.taxRate = 0
    expect(JSON.parse(toPayload(form).extraConfigJson).taxRate).toBe(0)
  })

  it('writes lingxing lookback only', () => {
    const form = emptyForm('lingxing')
    expect(toPayload(form).extraConfigJson).toBe('{}')
    form.initialLookbackHours = 48
    form.externalOrderNoField = 'F_X'
    expect(toPayload(form).extraConfigJson).toBe('{"initialLookbackHours":48}')
    const loaded = formFromConfig({
      ...saved,
      systemType: 'lingxing',
      extraConfigJson: '{"initialLookbackHours":48}'
    })
    expect(loaded.initialLookbackHours).toBe(48)
  })

  it('rejects unsafe field key', () => {
    const form = emptyForm('kingdee')
    form.name = '金蝶'
    form.baseUrl = 'https://erp.example.com/K3Cloud'
    form.externalOrderNoField = "F_X' OR"
    expect(validateForm(form)).toBe(
      '领星单号字段标识须以 F 开头，只含字母、数字、下划线'
    )
    form.externalOrderNoField = 'F_ABC_LxOrderNo'
    expect(validateForm(form)).toBeNull()
  })

  it('rejects out-of-range tax rate and lookback', () => {
    const kingdee = emptyForm('kingdee')
    kingdee.name = '金蝶'
    kingdee.baseUrl = 'https://erp.example.com/K3Cloud'
    kingdee.taxRate = 101
    expect(validateForm(kingdee)).toBe('税率须在 0 到 100 之间')
    const lingxing = emptyForm('lingxing')
    lingxing.name = '领星'
    lingxing.baseUrl = 'https://openapi.lingxing.com'
    lingxing.initialLookbackHours = 721
    expect(validateForm(lingxing)).toBe('首次回看小时数须为 1 到 720 的整数')
    lingxing.initialLookbackHours = 1.5
    expect(validateForm(lingxing)).toBe('首次回看小时数须为 1 到 720 的整数')
  })

  it('keeps the saved daily call limit', () => {
    const form = formFromConfig({
      ...saved,
      extraConfigJson: '{"authMode":"app","dailyCallLimit":500}'
    })
    expect(form.dailyCallLimit).toBe(500)
    expect(validateForm(form)).toBeNull()
    expect(JSON.parse(toPayload(form).extraConfigJson)).toEqual({
      authMode: 'app',
      dailyCallLimit: 500
    })
  })

  it('leaves the default daily call limit to the server', () => {
    const form = formFromConfig(saved)
    expect(form.dailyCallLimit).toBeUndefined()
    expect(toPayload(form).extraConfigJson).not.toContain('dailyCallLimit')
    const lingxing = emptyForm('lingxing')
    lingxing.dailyCallLimit = 500
    expect(toPayload(lingxing).extraConfigJson).toBe('{}')
  })

  it('rejects a daily call limit that is not a positive integer', () => {
    for (const limit of [0, -1, 1.5]) {
      const form = formFromConfig(saved)
      form.dailyCallLimit = limit
      expect(validateForm(form)).toBe('每日调用上限须为大于 0 的整数')
    }
  })

  it('builds beisen payloads', () => {
    const form = emptyForm('beisen')
    form.name = '北森'
    form.baseUrl = 'https://openapi.italent.cn'
    expect(form.employTypes).toBe('0,2')
    expect(validateForm(form)).toBe('根组织 ID 须为大于 0 的整数')
    form.rootOrgId = ' 900100000 '
    form.employTypes = '0，2'
    expect(validateForm(form)).toBeNull()
    expect(toPayload(form).extraConfigJson).toBe(
      '{"rootOrgId":900100000,"employTypes":[0,2]}'
    )
    for (const value of ['0,x', '0,0', '-1', '0,,2']) {
      form.employTypes = value
      expect(validateForm(form)).toBe('雇佣类型须为不重复的数字，用逗号分隔')
    }
    form.employTypes = ' '
    expect(validateForm(form)).toBeNull()
    expect(toPayload(form).extraConfigJson).toBe('{"rootOrgId":900100000}')
    for (const value of ['0', '1.5', 'abc', '99999999999999999999']) {
      form.rootOrgId = value
      expect(validateForm(form)).toBe('根组织 ID 须为大于 0 的整数')
    }
  })

  it('restores beisen options', () => {
    const extraConfigJson = '{"rootOrgId":5,"employTypes":[1]}'
    const form = formFromConfig({
      ...saved,
      systemType: 'beisen',
      extraConfigJson
    })
    expect(form.rootOrgId).toBe('5')
    expect(form.employTypes).toBe('1')
    expect(toPayload(form).extraConfigJson).toBe(extraConfigJson)
  })

  it('builds feishu payloads', () => {
    expect(emptyForm('kingdee').baseUrl).toBe('')
    const form = emptyForm('feishu')
    expect(form.baseUrl).toBe('https://open.feishu.cn')
    form.name = '飞书'
    form.appKey = ' cli_test_app '
    form.appSecret = 'secret'
    form.initialLookbackHours = 48
    form.externalOrderNoField = 'F_X'
    expect(validateForm(form)).toBeNull()
    expect(toPayload(form)).toMatchObject({
      systemType: 'feishu',
      appKey: 'cli_test_app',
      extraConfigJson: '{}'
    })
  })

  it('asks for the feishu address without a path', () => {
    const form = emptyForm('feishu')
    form.name = '飞书'
    for (const url of [
      'https://open.feishu.cn/open-apis',
      'https://open.feishu.cn/open-apis/',
      ' https://open.feishu.cn/open-apis/approval/v4 '
    ]) {
      form.baseUrl = url
      expect(validateForm(form)).toBe('飞书接口地址只填域名，不要带 /open-apis')
    }
    form.baseUrl = 'https://open.feishu.cn/'
    expect(validateForm(form)).toBeNull()
  })
})

describe('Beisen ID field', () => {
  const field = 'F_ABC_BeisenId'

  it('survives editing a Kingdee connection', () => {
    const form = formFromConfig({
      ...saved,
      extraConfigJson: `{"authMode":"app","beisenIdField":"${field}"}`
    })
    expect(form.beisenIdField).toBe(field)
    expect(JSON.parse(toPayload(form).extraConfigJson)).toEqual({
      authMode: 'app',
      beisenIdField: field
    })
  })

  it('is checked and only sent for Kingdee', () => {
    const form = emptyForm('kingdee')
    form.name = '金蝶'
    form.baseUrl = 'https://erp.example.com/K3Cloud'
    form.beisenIdField = 'x'
    expect(validateForm(form)).toBe(
      '北森 ID 字段标识须以 F 开头，只含字母、数字、下划线'
    )
    form.beisenIdField = ` ${field} `
    expect(validateForm(form)).toBeNull()
    expect(JSON.parse(toPayload(form).extraConfigJson).beisenIdField).toBe(
      field
    )
    const lingxing = emptyForm('lingxing')
    lingxing.beisenIdField = field
    expect(toPayload(lingxing).extraConfigJson).toBe('{}')
  })
})

describe('Feishu approval number field', () => {
  const field = 'F_ABC_FeishuNo'

  it('survives editing a Kingdee connection', () => {
    const form = formFromConfig({
      ...saved,
      extraConfigJson: `{"authMode":"app","approvalNoField":"${field}"}`
    })
    expect(form.approvalNoField).toBe(field)
    expect(JSON.parse(toPayload(form).extraConfigJson)).toEqual({
      authMode: 'app',
      approvalNoField: field
    })
  })

  it('is checked and only sent for Kingdee', () => {
    const form = emptyForm('kingdee')
    form.name = '金蝶'
    form.baseUrl = 'https://erp.example.com/K3Cloud'
    form.approvalNoField = 'x'
    expect(validateForm(form)).toBe(
      '飞书审批编号字段标识须以 F 开头，只含字母、数字、下划线'
    )
    form.approvalNoField = ` ${field} `
    expect(validateForm(form)).toBeNull()
    expect(JSON.parse(toPayload(form).extraConfigJson).approvalNoField).toBe(
      field
    )
    const feishu = emptyForm('feishu')
    feishu.approvalNoField = field
    expect(toPayload(feishu).extraConfigJson).toBe('{}')
  })
})
