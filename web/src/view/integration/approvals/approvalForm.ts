import type {
  ApprovalConfig,
  ApprovalDocument,
  ApprovalForm,
  ConfigField,
  FieldKind,
  FieldSource,
  SaveApprovalForm,
  Widget
} from '@/types/integrationApproval'
import type { StatusTag } from '../labels'

export type ApprovalFormDraft = SaveApprovalForm

export interface WidgetOption {
  id: string
  name: string
  // A column of the detail table.
  column: boolean
}

type WidgetTypes = Record<string, string[]>

const detailTable = 'fieldList'

const copy = <T>(value: T): T => JSON.parse(JSON.stringify(value))

const presetConfig = (document: ApprovalDocument): ApprovalConfig => ({
  entryKey: document.entryKey,
  detailWidget: '',
  totalWidget: '',
  detailAmount: '',
  fields: copy(document.fields),
  widgetNames: {}
})

export const newForm = (document: ApprovalDocument): ApprovalFormDraft => ({
  purpose: document.purpose,
  approvalCode: '',
  name: '',
  config: presetConfig(document)
})

export const editForm = (row: ApprovalForm): ApprovalFormDraft => ({
  ID: row.ID,
  purpose: row.purpose,
  approvalCode: row.approvalCode,
  name: row.name,
  config: { ...copy(row.config), widgetNames: { ...row.config.widgetNames } }
})

// Nothing was changed yet, so another preset can replace it.
export const isPreset = (config: ApprovalConfig, document: ApprovalDocument) =>
  JSON.stringify(config) === JSON.stringify(presetConfig(document))

// The one value that each kind can take from the approval itself.
const approvalValues: Partial<
  Record<FieldKind, { value: string; label: string }>
> = {
  text: { value: 'serial', label: '审批编号' },
  date: { value: 'end_date', label: '通过日期' },
  employee: { value: 'applicant', label: '发起人' }
}

const sources: Record<FieldKind, FieldSource[]> = {
  text: ['widget', 'approval', 'fixed'],
  date: ['widget', 'approval'],
  amount: ['widget'],
  quantity: ['widget'],
  price: ['widget'],
  rate: ['widget', 'fixed'],
  bool: ['fixed'],
  code: ['fixed'],
  employee: ['approval', 'widget'],
  department: ['applicant_department', 'widget'],
  expense_item: ['widget'],
  supplier: ['widget'],
  customer: ['widget'],
  material: ['widget']
}

const sourceLabels: Record<FieldSource, string> = {
  '': '不填',
  widget: '表单栏位',
  approval: '',
  applicant_department: '发起人的部门',
  fixed: '固定值'
}

export const sourceOptions = (
  kind: FieldKind
): { value: FieldSource; label: string }[] =>
  ['' as const, ...sources[kind]].map((value) => ({
    value,
    label:
      value === 'approval'
        ? (approvalValues[kind]?.label ?? '')
        : sourceLabels[value]
  }))

export const changeSource = (
  field: ConfigField,
  source: FieldSource
): ConfigField => {
  let value = ''
  if (source === 'approval') value = approvalValues[field.kind]?.value ?? ''
  if (source === 'fixed' && field.kind === 'bool') value = 'true'
  return { ...field, source, value }
}

// Each detail row would get the whole number of the main form.
const perRow = (kind: FieldKind) =>
  ['amount', 'quantity', 'price'].includes(kind)

const columnsOf = (detailWidget: string, widgets: Widget[]) =>
  widgets.find(({ id }) => id === detailWidget)?.children ?? []

const usable = (
  kind: FieldKind,
  entry: boolean,
  detailWidget: string,
  widgets: Widget[],
  types: WidgetTypes
): WidgetOption[] => {
  const fits = ({ type }: Widget) => (types[kind] ?? []).includes(type)
  const columns = entry ? columnsOf(detailWidget, widgets).filter(fits) : []
  const repeats = perRow(kind) && entry && detailWidget
  const main = repeats ? [] : widgets.filter(fits)
  return [
    ...columns.map(({ id, name }) => ({ id, name, column: true })),
    ...main.map(({ id, name }) => ({ id, name, column: false }))
  ]
}

// Keeps the chosen widget in the list, so that the page never shows a bare ID
// or drops a choice.
const withCurrent = (
  options: WidgetOption[],
  current: string,
  config: ApprovalConfig,
  widgets: Widget[]
): WidgetOption[] => {
  if (!current || options.some(({ id }) => id === current)) return options
  const name = config.widgetNames[current] || current
  const suffix = widgets.length ? '（不能再用）' : ''
  return [{ id: current, name: name + suffix, column: false }, ...options]
}

// Feishu does not document what a payee account holds. A trial that uses one
// reports its structure, so it can be chosen although it is not supported.
const accounts = (widgets: Widget[]): WidgetOption[] =>
  widgets
    .filter(({ type }) => type === 'account')
    .map(({ id, name }) => ({
      id,
      name: `${name}（暂不支持，只能试算）`,
      column: false
    }))

export const widgetOptions = (
  field: ConfigField,
  config: ApprovalConfig,
  widgets: Widget[],
  types: WidgetTypes
) =>
  withCurrent(
    [
      ...usable(field.kind, field.entry, config.detailWidget, widgets, types),
      ...(field.kind === 'text' ? accounts(widgets) : [])
    ],
    field.source === 'widget' ? field.value : '',
    config,
    widgets
  )

const tables = (widgets: Widget[]): WidgetOption[] =>
  widgets
    .filter(({ type }) => type === detailTable)
    .map(({ id, name }) => ({ id, name, column: false }))

export const detailOptions = (config: ApprovalConfig, widgets: Widget[]) =>
  withCurrent(tables(widgets), config.detailWidget, config, widgets)

const totals = (widgets: Widget[], types: WidgetTypes) =>
  usable('amount', false, '', widgets, types)

export const totalOptions = (
  config: ApprovalConfig,
  widgets: Widget[],
  types: WidgetTypes
) => withCurrent(totals(widgets, types), config.totalWidget, config, widgets)

const detailAmounts = (
  config: ApprovalConfig,
  widgets: Widget[],
  types: WidgetTypes
) =>
  usable('amount', true, config.detailWidget, widgets, types).filter(
    ({ column }) => column
  )

export const detailAmountOptions = (
  config: ApprovalConfig,
  widgets: Widget[],
  types: WidgetTypes
) =>
  withCurrent(
    detailAmounts(config, widgets, types),
    config.detailAmount,
    config,
    widgets
  )

// Names of chosen widgets that the form no longer has, or that changed to a
// type that does not fit. Nothing is known before the form was read.
export const removedWidgets = (
  config: ApprovalConfig,
  widgets: Widget[],
  types: WidgetTypes
): string[] => {
  if (!widgets.length) return []
  const chosen: [string, WidgetOption[]][] = [
    [config.detailWidget, tables(widgets)],
    [config.totalWidget, totals(widgets, types)],
    [config.detailAmount, detailAmounts(config, widgets, types)],
    ...config.fields
      .filter(({ source }) => source === 'widget')
      .map((field): [string, WidgetOption[]] => [
        field.value,
        usable(field.kind, field.entry, config.detailWidget, widgets, types)
      ])
  ]
  const gone = chosen
    .filter(([id, options]) => id && !options.some((item) => item.id === id))
    .map(([id]) => config.widgetNames[id] || id)
  return [...new Set(gone)]
}

// Kingdee calculates the amounts of an order from its prices, so that the total
// has to be checked. The server has the same rules.
export const isPriced = ({ fields }: ApprovalConfig) =>
  fields.some(({ kind, entry }) => entry && kind === 'price')

export const missingFields = (config: ApprovalConfig): string[] => {
  const titles = config.fields
    .filter(
      ({ kind, required, source, value }) =>
        (required || kind === 'quantity' || kind === 'price') &&
        source !== 'applicant_department' &&
        !value.trim()
    )
    .map(({ title }) => title)
  if (isPriced(config)) {
    if (!config.detailWidget) titles.push('飞书明细表')
    if (!config.totalWidget) titles.push('主表总金额')
  }
  return titles
}

export const formStatus = ({ enabled, startAt }: ApprovalForm): StatusTag => {
  if (enabled) return { label: '已启用', type: 'success' }
  return { label: startAt ? '已停用' : '未启用过', type: 'info' }
}

export const changeDetail = (
  config: ApprovalConfig,
  detailWidget: string,
  widgets: Widget[]
): ApprovalConfig => {
  // Main form fields stay, except for amounts: see usable.
  const stays = ({ kind, value }: ConfigField) =>
    !(perRow(kind) && detailWidget) &&
    widgets.some((widget) => widget.id === value)
  return {
    ...config,
    detailWidget,
    totalWidget: detailWidget ? config.totalWidget : '',
    detailAmount: '',
    fields: config.fields.map((field) =>
      field.entry && field.source === 'widget' && !stays(field)
        ? { ...field, value: '' }
        : field
    )
  }
}

const usedWidgets = (config: ApprovalConfig) =>
  [
    config.detailWidget,
    config.totalWidget,
    config.detailAmount,
    ...config.fields
      .filter(({ source }) => source === 'widget')
      .map(({ value }) => value)
  ].filter(Boolean)

export const toPayload = (
  form: ApprovalFormDraft,
  widgets: Widget[]
): SaveApprovalForm => {
  const current = new Map(
    widgets
      .flatMap((widget) => [widget, ...(widget.children ?? [])])
      .map(({ id, name }) => [id, name])
  )
  const widgetNames: Record<string, string> = {}
  for (const id of usedWidgets(form.config)) {
    const name = current.get(id) || form.config.widgetNames[id]
    if (name) widgetNames[id] = name
  }
  return {
    ...form,
    approvalCode: form.approvalCode.trim(),
    name: form.name.trim(),
    config: {
      ...form.config,
      entryKey: form.config.entryKey.trim(),
      fields: form.config.fields.map((field) => ({
        ...field,
        key: field.key.trim(),
        title: field.title.trim(),
        value: field.value.trim()
      })),
      widgetNames
    }
  }
}

const kindLabels: Record<FieldKind, string> = {
  text: '文本',
  date: '日期',
  amount: '金额',
  quantity: '数量',
  price: '含税单价',
  rate: '税率',
  bool: '是否',
  code: '固定编码',
  employee: '员工',
  department: '部门',
  expense_item: '费用项目',
  supplier: '供应商',
  customer: '客户',
  material: '物料'
}

export const kindLabel = (kind: FieldKind) => kindLabels[kind]

// A form has one quantity and one price at most, and they come with the preset.
export const kindOptions = Object.entries(kindLabels)
  .map(([value, label]) => ({ value: value as FieldKind, label }))
  .filter(({ value }) => value !== 'quantity' && value !== 'price')

// Fields of the preset stay in the form; only added ones can be removed.
export const isCustom = (field: ConfigField, document: ApprovalDocument) =>
  !document.fields.some(
    ({ title, entry }) => title === field.title && entry === field.entry
  )

// Returns the fields with the new one, or what is wrong with it.
export const addField = (
  config: ApprovalConfig,
  draft: Pick<ConfigField, 'title' | 'key' | 'kind' | 'entry'>
): ConfigField[] | string => {
  const title = draft.title.trim()
  const key = draft.key.trim()
  if (!title || !key) return '请填写字段名称和标识'
  const taken = config.fields.some(
    (field) => field.title === title && field.entry === draft.entry
  )
  if (taken) return `“${title}”已经有了`
  return [
    ...config.fields,
    { ...draft, title, key, required: false, source: '', value: '' }
  ]
}
