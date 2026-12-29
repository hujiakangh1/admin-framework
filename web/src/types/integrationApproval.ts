// JSON of /integration/approval.
export type ApprovalPurpose = 'expense' | 'payment' | 'contract'

export type FieldKind =
  | 'text'
  | 'date'
  | 'amount'
  | 'quantity'
  | 'price'
  | 'rate'
  | 'bool'
  | 'code'
  | 'employee'
  | 'department'
  | 'expense_item'
  | 'supplier'
  | 'customer'
  | 'material'

// '' leaves the field out.
export type FieldSource =
  '' | 'widget' | 'approval' | 'applicant_department' | 'fixed'

export interface ConfigField {
  key: string
  title: string
  kind: FieldKind
  entry: boolean
  required: boolean
  source: FieldSource
  // A widget ID, the approval value or the fixed value.
  value: string
}

export interface ApprovalConfig {
  entryKey: string
  // '' makes one entry row from the main form.
  detailWidget: string
  totalWidget: string
  detailAmount: string
  fields: ConfigField[]
  widgetNames: Record<string, string>
}

export interface ApprovalDocument {
  purpose: ApprovalPurpose
  title: string
  form: string
  entryKey: string
  fields: ConfigField[]
}

export interface ApprovalForm {
  ID: number
  createdAt: string
  updatedAt: string
  purpose: ApprovalPurpose
  approvalCode: string
  name: string
  enabled: boolean
  // Null until the form is switched on for the first time.
  startAt: string | null
  updatedBy: number
  config: Omit<ApprovalConfig, 'widgetNames'> & {
    widgetNames: Record<string, string> | null
  }
}

export interface ApprovalForms {
  list: ApprovalForm[]
  documents: ApprovalDocument[]
  // Feishu field types that each kind can read.
  widgetTypes: Record<string, string[]>
}

export interface EnableApprovalForm {
  id: number
  enabled: boolean
  startAt?: string
}

export interface SaveApprovalForm {
  ID?: number
  purpose: ApprovalPurpose
  approvalCode: string
  name: string
  config: ApprovalConfig
}

export interface Widget {
  id: string
  name: string
  type: string
  required: boolean
  // Columns of a detail table.
  children?: Widget[]
}

export interface ApprovalDefinition {
  name: string
  active: boolean
  fields: Widget[]
}

export interface RecentApproval {
  instanceCode: string
  serialNumber: string
  endedAt: string | null
}

export interface TrialPayload {
  approvalCode: string
  instanceCode: string
  config: ApprovalConfig
}

export interface TrialLine {
  // 0 is the header.
  row: number
  key: string
  title: string
  value: string
  from: string
}

export interface ApprovalTrial {
  serialNumber: string
  lines: TrialLine[]
  problems: { code: string; message: string }[]
}
