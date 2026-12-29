// JSON of /integration/reconcile.
import type { PageParams } from '@/types/integration'

export interface ReconcileCheck {
  name: string
  title: string
  // False while the flow or the automatic sync it belongs to is off.
  active: boolean
  // Empty before the first run.
  status: string
  message: string
  compared: number
  open: number
  ignored: number
  checkedAt: string | null
  okAt: string | null
}

export interface ReconcileOverview {
  enabled: boolean
  // Time of day in Beijing, like 06:30.
  runAt: string
  nextRunAt: string | null
  lastRunAt: string | null
  // From the request until the run is over.
  running: boolean
  checks: ReconcileCheck[]
}

export interface ReconcileItem {
  ID: number
  check: string
  bizKey: string
  kind: string
  detail: string
  status: string
  firstSeenAt: string
  lastSeenAt: string
  reason: string
}

export interface ReconcileItemParams extends PageParams {
  check: string
  status: string
  kind: string
  bizKey: string
}

export interface ReconcileActionPayload {
  action: 'ignore' | 'restore'
  ids: number[]
  reason: string
}
