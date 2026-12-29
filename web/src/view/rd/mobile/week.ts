import type { RdLine, RdLineInput, RdWeek } from '@/types/rdProject'

export const lineStatus: Record<
  string,
  { label: string; type: 'info' | 'warning' | 'success' | 'danger' }
> = {
  draft: { label: '草稿', type: 'info' },
  submitted: { label: '待确认', type: 'warning' },
  confirmed: { label: '已确认', type: 'success' },
  returned: { label: '已退回', type: 'danger' }
}

export const isEditable = (week: RdWeek, line: RdLine) =>
  (line.status === 'draft' || line.status === 'returned') &&
  !week.days.find((day) => day.date === line.date)?.locked

export const dayTotal = (lines: RdLine[], date: string) =>
  lines
    .filter((line) => line.date === date)
    .reduce((sum, line) => sum + line.hours, 0)

// What can still be added on a day.
export const choices = (week: RdWeek, date: string) =>
  week.targets.filter(
    (one) =>
      one.dates.includes(date) &&
      !week.lines.some(
        (line) => line.date === date && line.target === one.target
      )
  )

export const editableInput = (week: RdWeek): RdLineInput[] =>
  week.lines
    .filter((line) => isEditable(week, line))
    .map(({ date, target, hours, note }) => ({ date, target, hours, note }))

// restore puts lines that could not be saved back into a freshly loaded week.
export function restore(week: RdWeek, lines: RdLineInput[]) {
  week.lines = week.lines.filter((line) => !isEditable(week, line))
  for (const line of lines) {
    const taken = week.lines.some(
      (one) => one.date === line.date && one.target === line.target
    )
    const target = week.targets.find((one) => one.target === line.target)
    if (taken || !target) continue
    week.lines.push({
      ...line,
      label: target.label,
      status: 'draft',
      reason: ''
    })
  }
}
