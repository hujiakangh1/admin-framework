export type EvidenceKind =
  'change' | 'inspection' | 'freeze' | 'purchase' | 'plan' | 'order' | 'receipt'

export interface ShortageEvidence {
  kind: EvidenceKind
  number?: string
  line?: number
  warehouse?: string
  lot?: string
  qty?: number
  date?: string
  days?: number
  leadDays?: number
}

export interface ShortageReason {
  code: string
  name: string
  primary: boolean
  covers: number
  evidence: ShortageEvidence[] | null
  advice: string
}

export interface ShortageAllocation {
  kind: 'stock' | 'purchase'
  warehouse?: string
  lot?: string
  number?: string
  line?: number
  date?: string
  qty: number
}

export interface ShortageLine {
  order: string
  list: string
  line: number
  product: string
  productName: string
  material: string
  materialName: string
  unit: string
  needDate: string
  overdue: boolean
  required: number
  issued: number
  demand: number
  allocated: number
  short: number
  allocations?: ShortageAllocation[]
  reasons: ShortageReason[] | null
}

export type ShortageKey = Pick<ShortageLine, 'order' | 'list' | 'line'>

export interface ShortageModel {
  available: boolean
  name: string
  problem: string
}

export interface ShortageList {
  baseDate: string
  from: string
  to: string
  summary: { orders: number; materials: number; earliest: string }
  overdue: number
  byOrder: { order: string; needDate: string; lines: number }[]
  byReason: { code: string; name: string; lines: number }[]
  total: number
  truncated: boolean
  lines: ShortageLine[]
  note: string
  source: string
  loadedAt: string
  model: ShortageModel
}

export interface ShortageQuery {
  days?: number
  from?: string
  to?: string
  order?: string
  reason?: string
  page: number
  pageSize: number
}

export interface ShortageCall {
  tool: string
  title: string
  by: 'model' | 'code'
  arguments: unknown
  millis: number
  rows: number
  documents: string[] | null
  error: string
}

export type ShortageStatus = 'answered' | 'fallback' | 'canceled'

export interface ShortageReply {
  id: number
  conversation: string
  status: ShortageStatus
  text: string
  note: string
  calls: ShortageCall[]
  lines: ShortageLine[]
}

export interface ShortageAsk {
  id: number
  conversation: string
  source: string
  question: string
  answer: string
  status: ShortageStatus
  note: string
  model: string
  calls: ShortageCall[] | null
  millis: number
  createdAt: string
}
