import { describe, expect, it } from 'vitest'
import type {
  ApprovalConfig,
  ApprovalDocument,
  ConfigField,
  Widget
} from '@/types/integrationApproval'
import {
  addField,
  changeDetail,
  changeSource,
  detailAmountOptions,
  detailOptions,
  editForm,
  isCustom,
  isPreset,
  isPriced,
  kindOptions,
  missingFields,
  newForm,
  removedWidgets,
  sourceOptions,
  toPayload,
  totalOptions,
  widgetOptions
} from './approvalForm'

const types: Record<string, string[]> = {
  text: ['input', 'textarea', 'radioV2', 'amount'],
  amount: ['amount', 'number', 'formula'],
  expense_item: ['input', 'radioV2'],
  employee: ['contact'],
  department: ['department']
}

const widgets: Widget[] = [
  { id: 'w1', name: '事由', type: 'textarea', required: true },
  { id: 'w2', name: '总金额', type: 'formula', required: false },
  { id: 'w3', name: '类型', type: 'radioV2', required: false },
  {
    id: 'w4',
    name: '费用明细',
    type: 'fieldList',
    required: true,
    children: [
      { id: 'w5', name: '费用类型', type: 'radioV2', required: true },
      { id: 'w6', name: '金额', type: 'amount', required: true }
    ]
  },
  { id: 'w8', name: '出差明细', type: 'fieldList', required: false }
]

const field = (change: Partial<ConfigField> = {}): ConfigField => ({
  key: 'FCausa',
  title: '事由',
  kind: 'text',
  entry: false,
  required: true,
  source: 'widget',
  value: 'w1',
  ...change
})

const config = (change: Partial<ApprovalConfig> = {}): ApprovalConfig => ({
  entryKey: 'FEntity',
  detailWidget: 'w4',
  totalWidget: 'w2',
  detailAmount: 'w6',
  fields: [
    field(),
    field({
      key: 'FExpID.FNumber',
      title: '费用项目',
      kind: 'expense_item',
      entry: true,
      value: 'w5'
    }),
    field({ key: 'FRemark', title: '备注', entry: true, value: 'w1' })
  ],
  widgetNames: { w1: '旧事由', w5: '旧类型' },
  ...change
})

const document: ApprovalDocument = {
  purpose: 'expense',
  title: '报销',
  form: 'ER_ExpReimbursement',
  entryKey: 'FEntity',
  fields: [field({ value: '' })]
}

const names = (options: { name: string }[]) => options.map(({ name }) => name)
const values = (kind: ConfigField['kind']) =>
  sourceOptions(kind).map(({ value }) => value)

describe('starting a form', () => {
  it('copies the preset', () => {
    const form = newForm(document)
    expect(form.config.entryKey).toBe('FEntity')
    expect(form.purpose).toBe('expense')
    expect(isPreset(form.config, document)).toBe(true)
    form.config.fields[0].value = 'w1'
    expect(document.fields[0].value).toBe('')
    expect(isPreset(form.config, document)).toBe(false)
  })

  it('copies a saved form and accepts one without names', () => {
    const row = {
      ID: 3,
      createdAt: '',
      updatedAt: '',
      purpose: 'expense' as const,
      approvalCode: 'A-1',
      name: '日常报销',
      enabled: false,
      startAt: null,
      updatedBy: 1,
      config: { ...config(), widgetNames: null }
    }
    const form = editForm(row)
    expect(form).toMatchObject({ ID: 3, approvalCode: 'A-1', name: '日常报销' })
    expect(form.config.widgetNames).toEqual({})
    form.config.fields[0].value = 'x'
    expect(row.config.fields[0].value).toBe('w1')
  })
})

describe('sources', () => {
  it('offers only what a kind can use', () => {
    expect(values('text')).toEqual(['', 'widget', 'approval', 'fixed'])
    expect(values('date')).toEqual(['', 'widget', 'approval'])
    expect(values('amount')).toEqual(['', 'widget'])
    expect(values('bool')).toEqual(['', 'fixed'])
    expect(values('code')).toEqual(['', 'fixed'])
    expect(values('employee')).toEqual(['', 'approval', 'widget'])
    expect(values('department')).toEqual(['', 'applicant_department', 'widget'])
    expect(values('supplier')).toEqual(['', 'widget'])
    expect(values('customer')).toEqual(['', 'widget'])
    expect(values('price')).toEqual(['', 'widget'])
    expect(values('rate')).toEqual(['', 'widget', 'fixed'])
  })

  it('names the approval value of each kind', () => {
    const label = (kind: ConfigField['kind']) =>
      sourceOptions(kind).find(({ value }) => value === 'approval')?.label
    expect(label('text')).toBe('审批编号')
    expect(label('date')).toBe('通过日期')
    expect(label('employee')).toBe('发起人')
  })

  it('resets the value when the source changes', () => {
    expect(changeSource(field(), 'fixed').value).toBe('')
    expect(changeSource(field(), 'approval').value).toBe('serial')
    expect(changeSource(field({ kind: 'date' }), 'approval').value).toBe(
      'end_date'
    )
    expect(changeSource(field({ kind: 'employee' }), 'approval').value).toBe(
      'applicant'
    )
    expect(changeSource(field({ kind: 'bool' }), 'fixed').value).toBe('true')
    expect(changeSource(field(), '').value).toBe('')
  })
})

describe('widget options', () => {
  it('keeps detail columns out of the header', () => {
    expect(names(widgetOptions(field(), config(), widgets, types))).toEqual([
      '事由',
      '类型'
    ])
  })

  it('lists the columns first for entry fields', () => {
    const item = config().fields[1]
    expect(widgetOptions(item, config(), widgets, types)).toEqual([
      { id: 'w5', name: '费用类型', column: true },
      { id: 'w3', name: '类型', column: false }
    ])
    const single = config({ detailWidget: '' })
    const value = { ...item, value: '' }
    expect(names(widgetOptions(value, single, widgets, types))).toEqual([
      '类型'
    ])
  })

  it('still names the chosen widget', () => {
    expect(names(widgetOptions(field(), config(), [], types))).toEqual([
      '旧事由'
    ])
    const gone = field({ value: 'w9' })
    expect(names(widgetOptions(gone, config(), [], types))).toEqual(['w9'])
    expect(names(widgetOptions(gone, config(), widgets, types))).toEqual([
      'w9（不能再用）',
      '事由',
      '类型'
    ])
    const fixed = field({ source: 'fixed', value: '甲' })
    expect(names(widgetOptions(fixed, config(), [], types))).toEqual([])
  })

  // A trial with this widget shows its format, which Feishu does not document.
  it('offers payee accounts to text fields, marked as unsupported', () => {
    const account = { id: 'w7', name: '收款账户', type: 'account' }
    const list = [...widgets, { ...account, required: true }]
    const item = field({ value: '' })
    expect(widgetOptions(item, config(), list, types)[2]).toEqual({
      id: 'w7',
      name: '收款账户（暂不支持，只能试算）',
      column: false
    })
    const supplier = field({ kind: 'expense_item', value: '' })
    expect(names(widgetOptions(supplier, config(), list, types))).toEqual([
      '类型'
    ])
    const chosen = config({ fields: [field({ value: 'w7' })] })
    expect(
      widgetOptions(chosen.fields[0], chosen, list, types).filter(
        ({ id }) => id === 'w7'
      )
    ).toHaveLength(1)
    expect(removedWidgets(chosen, list, types)).toEqual(['w7'])
  })

  it('offers tables and amounts for the detail and the total', () => {
    expect(names(detailOptions(config(), widgets))).toEqual([
      '费用明细',
      '出差明细'
    ])
    expect(names(detailOptions(config(), []))).toEqual(['w4'])
    expect(names(totalOptions(config(), widgets, types))).toEqual(['总金额'])
    expect(names(detailAmountOptions(config(), widgets, types))).toEqual([
      '金额'
    ])
    const none = config({ detailWidget: 'w8', detailAmount: '' })
    expect(detailAmountOptions(none, widgets, types)).toEqual([])
  })
})

describe('amounts of a main form with a detail table', () => {
  const amount = (value: string) =>
    field({ title: '费用金额', kind: 'amount', entry: true, value })

  // Each detail row would get the whole amount.
  it('are not offered to detail rows', () => {
    const item = amount('')
    expect(names(widgetOptions(item, config(), widgets, types))).toEqual([
      '金额'
    ])
    const single = config({ detailWidget: '' })
    expect(names(widgetOptions(item, single, widgets, types))).toEqual([
      '总金额'
    ])
    const header = { ...item, entry: false }
    expect(names(widgetOptions(header, config(), widgets, types))).toEqual([
      '总金额'
    ])
  })

  it('are reported and cleared when a table is chosen', () => {
    const old = config({ fields: [amount('w2')] })
    expect(removedWidgets(old, widgets, types)).toEqual(['w2'])
    const single = config({
      detailWidget: '',
      detailAmount: '',
      fields: [amount('w2')]
    })
    expect(removedWidgets(single, widgets, types)).toEqual([])
    expect(changeDetail(single, 'w4', widgets).fields[0].value).toBe('')
  })
})

describe('checks', () => {
  it('finds widgets that cannot be used any more', () => {
    expect(removedWidgets(config(), widgets, types)).toEqual([])
    expect(removedWidgets(config(), [], types)).toEqual([])
    const changed = widgets
      .filter(({ id }) => id !== 'w1' && id !== 'w2')
      .map((widget) =>
        widget.id === 'w4'
          ? { ...widget, children: widget.children?.slice(0, 1) }
          : widget
      )
    expect(removedWidgets(config(), changed, types)).toEqual([
      'w2',
      'w6',
      '旧事由'
    ])
    const retyped = widgets.map((widget) =>
      widget.id === 'w1' ? { ...widget, type: 'date' } : widget
    )
    expect(removedWidgets(config(), retyped, types)).toEqual(['旧事由'])
    const withoutTable = widgets.filter(({ id }) => id !== 'w4')
    expect(removedWidgets(config(), withoutTable, types)).toContain('w4')
  })

  it('lists required fields without a value', () => {
    const fields = [
      field({ title: '一', source: '', value: '' }),
      field({ title: '二', source: 'fixed', value: ' ' }),
      field({ title: '三', source: '', value: '', required: false }),
      field({
        title: '四',
        kind: 'department',
        source: 'applicant_department',
        value: ''
      }),
      field({ title: '五' })
    ]
    expect(missingFields(config({ fields }))).toEqual(['一', '二'])
  })

  it('wants a total for a form with prices', () => {
    const price = field({ title: '单价', kind: 'price', entry: true })
    const complete = config({ fields: [price] })
    expect(isPriced(complete)).toBe(true)
    expect(isPriced(config())).toBe(false)
    expect(missingFields(complete)).toEqual([])
    const empty = { ...price, required: false, value: '' }
    expect(
      missingFields(
        config({ detailWidget: '', totalWidget: '', fields: [empty] })
      )
    ).toEqual(['单价', '飞书明细表', '主表总金额'])
  })

  it('takes quantities and prices from the detail only', () => {
    const price = field({ kind: 'price', entry: true, value: '' })
    const priceTypes = { ...types, price: ['amount', 'formula'] }
    expect(names(widgetOptions(price, config(), widgets, priceTypes))).toEqual([
      '金额'
    ])
    const old = config({
      detailWidget: '',
      fields: [{ ...price, value: 'w2' }]
    })
    expect(changeDetail(old, 'w4', widgets).fields[0].value).toBe('')
    const added = kindOptions.map(({ value }) => value)
    expect(added).toContain('rate')
    expect(added).not.toContain('price')
    expect(added).not.toContain('quantity')
  })
})

describe('changing the detail table', () => {
  it('clears the columns of the old one only', () => {
    const next = changeDetail(config(), 'w8', widgets)
    expect(next.detailWidget).toBe('w8')
    expect(next.detailAmount).toBe('')
    expect(next.fields.map(({ value }) => value)).toEqual(['w1', '', 'w1'])
    expect(config().fields[1].value).toBe('w5')
  })

  it('forgets the total check with the table, as it is hidden then', () => {
    expect(changeDetail(config(), 'w8', widgets).totalWidget).toBe('w2')
    expect(changeDetail(config(), '', widgets).totalWidget).toBe('')
  })
})

describe('saving', () => {
  const draft = () => ({
    ID: 3,
    purpose: 'expense' as const,
    approvalCode: ' A-1 ',
    name: ' 日常报销 ',
    config: config({
      fields: [
        field({ key: ' FCausa ', title: ' 事由 ' }),
        field({ key: 'FNote', source: 'fixed', value: ' 甲 ' })
      ]
    })
  })

  it('trims and keeps the names of used widgets', () => {
    const payload = toPayload(draft(), widgets)
    expect(payload).toMatchObject({
      ID: 3,
      approvalCode: 'A-1',
      name: '日常报销'
    })
    expect(payload.config.fields[0]).toMatchObject({
      key: 'FCausa',
      title: '事由'
    })
    expect(payload.config.fields[1].value).toBe('甲')
    expect(payload.config.widgetNames).toEqual({
      w1: '事由',
      w2: '总金额',
      w4: '费用明细',
      w6: '金额'
    })
  })

  it('keeps earlier names without a loaded form', () => {
    expect(toPayload(draft(), []).config.widgetNames).toEqual({ w1: '旧事由' })
  })
})

describe('adding a field', () => {
  const draft = { title: ' 项目 ', key: ' FProject.FNumber ', entry: false }

  it('adds it without a source', () => {
    const next = addField(config(), {
      ...draft,
      kind: 'code'
    }) as ConfigField[]
    expect(next).toHaveLength(4)
    expect(next[3]).toEqual({
      key: 'FProject.FNumber',
      title: '项目',
      kind: 'code',
      entry: false,
      required: false,
      source: '',
      value: ''
    })
    expect(isCustom(next[3], document)).toBe(true)
    expect(isCustom(next[0], document)).toBe(false)
  })

  it('needs a name of its own and an identifier', () => {
    const add = (change: object) =>
      addField(config(), { ...draft, kind: 'code', ...change })
    expect(add({ title: ' ' })).toBe('请填写字段名称和标识')
    expect(add({ key: '' })).toBe('请填写字段名称和标识')
    expect(add({ title: '事由' })).toBe('“事由”已经有了')
    expect(add({ title: '事由', entry: true })).toHaveLength(4)
  })
})
