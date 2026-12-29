import type { RdPerson } from '@/types/rdProject'

export const statusOptions = [
  { value: 'draft', label: '草稿', type: 'info' },
  { value: 'approving', label: '审批中', type: 'warning' },
  { value: 'active', label: '进行中', type: 'success' },
  { value: 'paused', label: '暂停', type: 'warning' },
  { value: 'closed', label: '结项', type: 'info' }
] as const
export const stageOptions = [
  { value: 'research', label: '研究' },
  { value: 'development', label: '开发' }
]
export const treatmentOptions = [
  { value: 'expense', label: '费用化' },
  { value: 'capital', label: '资本化' }
]

const nextStatus: Record<string, string[]> = {
  draft: ['approving', 'active'],
  approving: ['active', 'draft'],
  active: ['paused', 'closed'],
  paused: ['active', 'closed'],
  closed: []
}
export const statusChoices = (from: string) =>
  statusOptions.filter((one) => nextStatus[from]?.includes(one.value))

const kinds: Record<string, string> = {
  create: '登记',
  name: '名称',
  manager: '项目经理',
  scope: '范围',
  budget: '预算',
  schedule: '计划结束日期',
  members: '成员',
  status: '状态',
  stage: '阶段',
  treatment: '核算方式'
}
export const kindLabel = (kind: string) => kinds[kind] ?? kind

export const labelOf = (value: string) =>
  [...statusOptions, ...stageOptions, ...treatmentOptions].find(
    (one) => one.value === value
  )?.label ?? value
export const statusType = (value: string) =>
  statusOptions.find((one) => one.value === value)?.type ?? 'info'

// Dates are "2026-12-29" texts; UTC keeps the arithmetic free of time zones.
export function addDays(date: string, days: number) {
  const day = new Date(`${date}T00:00:00Z`)
  day.setUTCDate(day.getUTCDate() + days)
  return day.toISOString().slice(0, 10)
}
export function mondayOf(date: string) {
  const weekday = new Date(`${date}T00:00:00Z`).getUTCDay()
  return addDays(date, -((weekday + 6) % 7))
}
export const beijingToday = (now = new Date()) =>
  new Date(now.getTime() + 8 * 3600 * 1000).toISOString().slice(0, 10)
export const lastMonth = (today = beijingToday()) =>
  addDays(`${today.slice(0, 7)}-01`, -1).slice(0, 7)

// parsePeople reads "工号 姓名 部门" lines, as copied from a spreadsheet.
export function parsePeople(text: string): RdPerson[] {
  return text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line, index) => {
      const parts = line.split(/[\t,，]/).map((part) => part.trim())
      if (parts.length !== 3 || parts.some((part) => !part)) {
        throw new Error(`第 ${index + 1} 行要有工号、姓名、部门三列`)
      }
      const [employeeNo, name, department] = parts as [string, string, string]
      return { employeeNo, name, department, enabled: true }
    })
}
