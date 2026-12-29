import type { CostItem, CostProduct } from '@/types/cost'

const items: Record<string, { label: string; owner: string }> = {
  material_usage: { label: '材料用量', owner: '生产' },
  material_price: { label: '材料价格', owner: '采购' },
  labor_usage: { label: '人工效率', owner: '生产' },
  labor_rate: { label: '人工费率', owner: '人事、财务' },
  overhead: { label: '制造费用', owner: '财务' }
}
export const itemKeys = Object.keys(items)
export const itemLabel = (item: string) => items[item]?.label ?? item
export const itemOwner = (item: string) => items[item]?.owner ?? ''

const money = new Intl.NumberFormat('zh-CN', {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2
})
export const formatMoney = (value: number) => money.format(value)
export const formatDiff = (value: number) =>
  (value > 0 ? '+' : '') + money.format(value)
export const formatNumber = (value: number) =>
  value.toLocaleString('zh-CN', { maximumFractionDigits: 6 })
export const formatPercent = (item: CostItem) =>
  item.percent === null
    ? '标准为 0'
    : `${item.percent > 0 ? '+' : ''}${item.percent}%`

export type Show = 'pending' | 'large' | 'all'

export function filterProducts(
  products: CostProduct[],
  show: Show,
  item: string,
  keyword: string
) {
  const word = keyword.trim().toLowerCase()
  return products.filter(
    (product) =>
      (!word ||
        `${product.code} ${product.name}`.toLowerCase().includes(word)) &&
      (show === 'all' ||
        product.items.some(
          (one) =>
            (!item || one.item === item) &&
            (show === 'pending' ? one.pending : one.needsReason)
        ))
  )
}
