import type { SystemType } from '@/types/integration'

// The only target a source system can be mapped to.
export const otherSystem = (system: SystemType): SystemType =>
  system === 'kingdee' ? 'lingxing' : 'kingdee'

const feishuOnly = ['expense_item', 'supplier', 'department']
const feishuTypes = [...feishuOnly, 'customer', 'material']

// Feishu approvals map other data than orders do. A new mapping switches to the
// first type of its source system unless the chosen one already fits.
export const typeFor = (system: SystemType, type: string): string => {
  if (system === 'feishu') {
    return feishuTypes.includes(type) ? type : feishuTypes[0]
  }
  return feishuOnly.includes(type) ? 'customer' : type
}
