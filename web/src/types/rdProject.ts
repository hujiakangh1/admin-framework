export interface RdProject {
  id: number
  code: string
  name: string
  managerNo: string
  managerName: string
  scope: string
  budget: number
  startDate: string
  endDate: string
  approvalNo: string
  status: string
  stage: string
  treatment: string
}

export interface RdMember {
  employeeNo: string
  name?: string
  startDate: string
  endDate: string
}

export interface RdPhase {
  kind: string
  effectiveFrom: string
  value: string
}

export interface RdChange {
  id: number
  kind: string
  before: string
  after: string
  effectiveFrom: string
  approvalNo: string
  reason: string
  createdAt: string
}

export interface RdProjectDetail extends RdProject {
  members: RdMember[]
  phases: RdPhase[]
  changes: RdChange[]
}

export interface RdProjectInput {
  id?: number
  code: string
  name: string
  managerNo: string
  scope: string
  budget: number
  startDate: string
  endDate: string
  stage: string
  approvalNo: string
  reason: string
}

export interface RdPhaseInput {
  projectId: number
  value: string
  effectiveFrom: string
  approvalNo: string
  reason: string
}

export interface RdPerson {
  employeeNo: string
  name: string
  department: string
  enabled: boolean
}

export interface RdPersonWeek {
  employeeNo: string
  name: string
  department: string
  draft: number
  submitted: number
  confirmed: number
}

export interface RdReviewItem {
  employeeNo: string
  name: string
  monday: string
  target: string
  label: string
  status: string
  hours: number
  days: { date: string; hours: number; note: string }[]
  needsAdmin: boolean
}

export interface RdReviewInput {
  action: 'confirm' | 'return'
  status: string
  reason: string
  items: Pick<RdReviewItem, 'employeeNo' | 'monday' | 'target' | 'hours'>[]
}

export interface RdMonth {
  month: string
  lockedAt: string | null
  draft: number
  submitted: number
  confirmed: number
  missing: string[]
}

export interface RdAdjustmentInput {
  month: string
  workDate: string
  employeeNo: string
  target: string
  hours: number
  reason: string
}

export interface RdAdjustment extends Omit<RdAdjustmentInput, 'target'> {
  id: number
  name: string
  label: string
  createdAt: string
}

export interface RdLineInput {
  date: string
  target: string
  hours: number
  note: string
}

export interface RdLine extends RdLineInput {
  label: string
  status: string
  reason: string
}

export interface RdWeek {
  name: string
  monday: string
  days: { date: string; locked: boolean; future: boolean }[]
  lines: RdLine[]
  targets: { target: string; label: string; dates: string[] }[]
  manages: boolean
}
