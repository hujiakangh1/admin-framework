export interface CostItem {
  item: string
  amount: number
  percent: number | null
  needsReason: boolean
  pending: boolean
  reason: string
  author: string
  updatedAt: string | null
}

export interface CostProduct {
  id: number
  code: string
  name: string
  output: number
  standard: number
  actual: number
  amount: number
  items: CostItem[]
}

export interface CostMonth {
  month: string
  importedAt: string | null
  fileName: string
  closedAt: string | null
  percent: number
  minAmount: number
  pending: number
  standard: number
  actual: number
  amount: number
  items: CostItem[]
  products: CostProduct[]
  others: string[]
}

export interface CostMaterial {
  code: string
  name: string
  unit: string
  stdQty: number
  stdPrice: number
  actualQty: number
  standard: number
  actual: number
  usage: number
  price: number
}

export interface CostDetail {
  stdHours: number
  actualHours: number
  laborRate: number
  overheadRate: number
  actualLabor: number
  actualOverhead: number
  materials: CostMaterial[]
}

export interface CostLimits {
  percent: number
  minAmount: number
}

export interface CostNoteInput {
  month: string
  productCode: string
  item: string
  amount: number
  reason: string
}
