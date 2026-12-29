// Display rules of the reconcile page. Unknown codes show as they are.
import type { ReconcileCheck } from '@/types/integrationReconcile'
import type { StatusTag } from '../labels'

const kinds: Record<string, string> = {
  not_handled: '平台没有处理',
  target_missing: '金蝶查不到',
  target_disabled: '金蝶已禁用',
  target_repeated: '金蝶重复',
  target_enabled: '金蝶还在启用',
  source_unknown: '北森 ID 对不上',
  assignment_missing: '没有启用的任岗',
  assignment_repeated: '任岗重复'
}

export const kindLabel = (code: string) => kinds[code] ?? code

export const kindOptions = Object.entries(kinds).map(([value, label]) => ({
  value,
  label
}))

export function checkTag({ active, status }: ReconcileCheck): StatusTag {
  if (!active) return { label: '未开启', type: 'info' }
  if (status === 'success') return { label: '已核对', type: 'success' }
  if (status === 'failed') return { label: '没有完成', type: 'danger' }
  return { label: '还没有对账', type: 'info' }
}

// What the last run says about a check. Differences of a run that failed are
// from an earlier one.
export function checkNote(check: ReconcileCheck) {
  if (!check.active) return '对应的流程或自动同步没有开启，不对账'
  if (check.status === 'failed') {
    return `${check.message}${check.okAt ? '。差异数量是上次完成时的' : ''}`
  }
  return check.status === 'success' ? `核对了 ${check.compared} 条` : ''
}
