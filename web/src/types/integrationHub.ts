// JSON of /integration/hub. Unlike the older integration rows, hub rows use
// createdAt and updatedAt.
import type { PageParams } from '@/types/integration'

export interface HubStep {
  name: string
  title: string
}

export interface HubAlert {
  code: string
  message: string
}

export interface HubFlow {
  flow: string
  title: string
  enabled: boolean
  intervalMinutes: number
  nextPollAt: string | null
  holdUntil: string | null
  holdReason: string
  lastPollAt: string | null
  lastPollStatus: string
  lastPollMessage: string
  // Objects switched off or gone in the source, too many to go on without a
  // confirmation.
  pendingRemovals: number
  // The first of them; state is 'inactive' or 'missing'.
  pendingItems: { bizKey: string; state: string }[]
  // False when the source pushes instead of being polled.
  polls: boolean
  steps: HubStep[]
  counts: Record<string, number>
  alerts: HubAlert[]
}

export interface HubUsage {
  calls: number
  limit: number
  warning: boolean
}

export interface HubOverview {
  flows: HubFlow[]
  intervals: number[]
  // null without a default Kingdee connection.
  usage: HubUsage | null
}

export interface HubTask {
  ID: number
  createdAt: string
  updatedAt: string
  flow: string
  bizKey: string
  sourceVersion: number
  status: string
  step: string
  attempts: number
  nextRunAt: string | null
  lastErrorCode: string
  lastErrorMessage: string
  manualSince: string | null
  waitingSince: string | null
}

export interface HubTaskLog {
  ID: number
  createdAt: string
  step: string
  result: string
  errorCode: string
  message: string
  durationMs: number
  operatorId: number
}

export interface HubDocLink {
  ID: number
  sourceNo: string
  targetSystem: string
  targetType: string
  targetId: string
  targetNo: string
}

export interface HubTaskDetail {
  task: HubTask
  // Empty when the flow no longer exists.
  steps: HubStep[]
  logs: HubTaskLog[]
  links: HubDocLink[]
  // Names by user ID.
  operators: Record<string, string>
}

export type HubAction = 'retry' | 'restart' | 'ignore'

export interface HubActionPayload {
  action: HubAction
  ids: number[]
  reason?: string
}

export interface HubActionResult {
  done: number
  skipped: { id: number; reason: string }[]
}

export interface HubFlowPayload {
  flow: string
  enabled: boolean
  intervalMinutes: number
  // The switch as the page shows it; the server refuses an outdated one.
  wasEnabled: boolean
}

export interface HubTaskParams extends PageParams {
  flow?: string
  status?: string
  bizKey?: string
  errorCode?: string
}
