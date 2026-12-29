import { ElMessageBox } from 'element-plus'
import type { RdReviewInput, RdReviewItem } from '@/types/rdProject'

export const reviewInput = (
  action: RdReviewInput['action'],
  status: string,
  reason: string,
  items: RdReviewItem[]
): RdReviewInput => ({
  action,
  status,
  reason,
  items: items.map(({ employeeNo, monday, target, hours }) => ({
    employeeNo,
    monday,
    target,
    hours
  }))
})

// Returns undefined when the person changes their mind.
export async function askReturnReason() {
  try {
    const { value } = await ElMessageBox.prompt(
      '退回后本人可以修改并重新提交。',
      '退回工时',
      {
        confirmButtonText: '退回',
        cancelButtonText: '取消',
        inputPlaceholder: '请填写原因，最多 200 字',
        inputValidator: (text: string) => {
          const length = (text ?? '').trim().length
          if (length === 0) return '请填写原因'
          return length <= 200 || '原因最多 200 字'
        }
      }
    )
    return value.trim()
  } catch {
    return undefined
  }
}
