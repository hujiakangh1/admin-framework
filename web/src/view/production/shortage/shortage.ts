import type {
  EvidenceKind,
  ShortageCall,
  ShortageEvidence,
  ShortageLine,
  ShortageReason
} from '@/types/shortage'

export const reasonNames: Record<string, string> = {
  engineering_change: '工程变更',
  stock_unavailable: '库存不可用',
  purchase_late: '采购到货晚',
  not_purchased: '未下采购',
  stock_taken: '库存被占用',
  lead_time: '提前期不准',
  unknown: '无法判断'
}

const evidenceNames: Record<EvidenceKind, string> = {
  change: '工程变更',
  inspection: '检验单',
  freeze: '冻结单',
  purchase: '采购订单',
  plan: '计划订单',
  order: '生产订单',
  receipt: '到货记录'
}

export const evidenceName = (kind: EvidenceKind) => evidenceNames[kind] ?? kind

export const mainReason = (line: ShortageLine) =>
  line.reasons?.find((one) => one.primary)
export const otherReasons = (line: ShortageLine): ShortageReason[] =>
  line.reasons?.filter((one) => !one.primary) ?? []

export const formatQty = (value: number | undefined, unit = '') =>
  `${(value ?? 0).toLocaleString('zh-CN', { maximumFractionDigits: 6 })} ${unit}`.trim()

const place = (one: { warehouse?: string; lot?: string }) =>
  [
    one.warehouse && `仓库 ${one.warehouse}`,
    one.lot && `批号 ${one.lot}`
  ].filter(Boolean)

export const describePlace = (one: { warehouse?: string; lot?: string }) =>
  place(one).join('，')

// What a document says about a shortage. All figures come from the server.
export function describeEvidence(
  one: ShortageEvidence,
  unit: string,
  baseDate: string
): string {
  const qty = formatQty(one.qty, unit)
  switch (one.kind) {
    case 'change':
      return `${one.date} 生效`
    case 'inspection':
      return [...place(one), `待检 ${qty}`].join('，')
    case 'freeze':
      return [...place(one), `冻结 ${qty}`].join('，')
    case 'purchase':
      return (one.date ?? '') < baseDate
        ? `预计 ${one.date} 到货，已过 ${one.days} 天还没有到`
        : `预计 ${one.date} 到货，比需求晚 ${one.days} 天`
    case 'plan':
      return `没有转成采购订单的数量：${qty}`
    case 'order':
      return `占用 ${qty}`
    case 'receipt':
      return `实际 ${one.days} 天到货，设定 ${one.leadDays} 天`
    default:
      return ''
  }
}

const argumentNames: Record<string, string> = {
  days: '未来天数',
  from: '开始日期',
  to: '结束日期',
  order: '生产订单',
  material: '物料',
  product: '产品',
  number: '变更单号'
}

export function describeArguments(call: ShortageCall): string {
  if (typeof call.arguments !== 'object' || call.arguments === null)
    return String(call.arguments ?? '')
  const parts = Object.entries(call.arguments).map(
    ([name, value]) => `${argumentNames[name] ?? name}：${String(value)}`
  )
  return parts.join('，') || '没有条件'
}
