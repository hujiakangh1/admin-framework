// Display rules of the flow task page, kept out of the components so they can
// be tested. Unknown codes show as they are.
import type {
  HubActionResult,
  HubFlow,
  HubOverview,
  HubTask,
  HubTaskDetail
} from '@/types/integrationHub'
import type { StatusTag } from '../labels'

const statuses: Record<string, StatusTag> = {
  pending: { label: '待处理', type: 'info' },
  running: { label: '执行中', type: 'primary' },
  retrying: { label: '待重试', type: 'warning' },
  manual: { label: '待人工', type: 'danger' },
  success: { label: '成功', type: 'success' },
  ignored: { label: '已忽略', type: 'info' }
}

const results: Record<string, string> = {
  success: '成功',
  retry: '将重试',
  manual: '转人工',
  waiting: '等待',
  held: '连接暂停',
  released: '已中断',
  restart: '来源有变化',
  operator: '人工操作'
}

const errors: Record<string, string> = {
  transient: '暂时失败',
  unknown: '结果不明',
  rejected: '对方拒绝',
  connection: '连接问题',
  internal_error: '内部错误',
  mapping_missing: '缺少映射',
  payload_invalid: '来源数据无效',
  payload_unreadable: '来源数据无法读取',
  waiting: '等待前置数据',
  source_missing: '来源查不到',
  parent_missing: '缺少上级',
  source_invalid: '来源数据不完整',
  target_exists: '金蝶可能已有该资料',
  target_repeated: '金蝶重复对应',
  target_missing: '金蝶资料不存在',
  target_in_use: '金蝶资料已被使用',
  organization_changed: '所属组织变化',
  audit_lost: '金蝶未恢复审核',
  status_unknown: '人员状态待确认',
  number_changed: '工号变化',
  account_unclear: '登录账号不确定',
  account_refused: '登录账号未停用',
  not_configured: '必填字段未配置',
  field_changed: '飞书栏位有变化',
  value_missing: '必填内容为空',
  value_invalid: '内容无法识别',
  currency: '不是人民币',
  total_mismatch: '合计不一致',
  amount_repeated: '金额来源不正确',
  employee_missing: '缺少员工工号',
  department_missing: '金蝶部门不确定',
  form_missing: '审批表单未配置',
  approval_reverted: '审批已撤销',
  approval_modified: '审批被修改过',
  end_time_missing: '没有通过时间',
  before_start: '早于起始时间'
}

export const hubStatusTag = (code: string): StatusTag =>
  statuses[code] ?? { label: code, type: 'info' }

export const hubStatusOptions = Object.entries(statuses).map(
  ([value, tag]) => ({ value, label: tag.label })
)

export const hubResultLabel = (code: string) => results[code] ?? code

// Codes may end in the other system's number, e.g. "rejected:11".
export function hubErrorLabel(code: string) {
  const [kind, number] = code.split(':')
  const label = errors[kind]
  if (!label) return code
  return number ? `${label}（${number}）` : label
}

export const operatorName = (detail: HubTaskDetail, id: number) =>
  id ? detail.operators[id] || `用户 #${id}` : ''

export const usageText = (usage: HubOverview['usage']) =>
  usage
    ? `今日金蝶调用 ${usage.calls.toLocaleString('en-US')} / ${usage.limit.toLocaleString('en-US')}`
    : ''

export function heldItemsText({ pendingItems, pendingRemovals }: HubFlow) {
  const keys = (state: string) =>
    pendingItems
      .filter((item) => item.state === state)
      .map((item) => item.bizKey)
      .join('、')
  const groups = [
    ['停用', keys('inactive')],
    ['查不到', keys('missing')]
  ].filter(([, list]) => list)
  const text = groups.map((group) => group.join('：')).join('；')
  return pendingItems.length < pendingRemovals && text
    ? `${text}（只列出前 ${pendingItems.length} 个，共 ${pendingRemovals} 个）`
    : text
}

export const approvalText = (flow: HubFlow) =>
  `“${flow.title}”有 ${flow.pendingRemovals} 个停用或缺失。确认后会在金蝶停用北森已停用的资料；北森查不到的不会停用，会转人工处理。`

// Approvals passed while the flow was off are caught up on, but only those
// from the start time of their form.
export const enableQuestion = (flow: string) =>
  '开启后系统会自动处理任务，可能在金蝶新增或修改单据。请确认已完成联调和映射配置。' +
  (flow.startsWith('feishu_')
    ? '关闭期间通过的审批也会补上：财务已经手工录过的，请先在“审批表单”里把起始时间改到它们之后，否则会重复。'
    : '')

type StepStatus = 'success' | 'process' | 'error' | 'wait'

export function stepStates(
  detail: HubTaskDetail
): { title: string; status: StepStatus }[] {
  const { task, steps } = detail
  const current = steps.findIndex((step) => step.name === task.step)
  const stopped = task.status === 'manual' || task.status === 'ignored'
  return steps.map((step, index) => {
    let status: StepStatus = 'wait'
    if (task.status === 'success' || index < current) status = 'success'
    else if (index === current) status = stopped ? 'error' : 'process'
    return { title: step.title, status }
  })
}

const findFlow = (flows: HubFlow[], name: string) =>
  flows.find((flow) => flow.flow === name)

export const flowTitle = (flows: HubFlow[], name: string) =>
  findFlow(flows, name)?.title ?? name

export const stepTitle = (flows: HubFlow[], task: HubTask) =>
  findFlow(flows, task.flow)?.steps.find((step) => step.name === task.step)
    ?.title ?? task.step

// A retried task of a flow that is off or paused waits for the flow.
export function retryNote(
  tasks: HubTask[],
  flows: HubFlow[],
  now = Date.now()
) {
  const names = new Set(tasks.map((task) => task.flow))
  const used = flows.filter((flow) => names.has(flow.flow))
  const off = used.filter((flow) => !flow.enabled)
  const held = used.filter(
    (flow) => flow.enabled && flow.holdUntil && Date.parse(flow.holdUntil) > now
  )
  const titles = (list: HubFlow[]) =>
    list.map((flow) => `“${flow.title}”`).join('、')
  const notes = []
  if (off.length) notes.push(`流程${titles(off)}已关闭，开启后才会执行`)
  if (held.length)
    notes.push(`流程${titles(held)}因连接问题暂停，恢复后才会执行`)
  return notes.join('；')
}

// The runner starts a task over when its step no longer exists.
// Waiting for something else to happen first, which may never happen.
export const isWaiting = (task: HubTask) =>
  task.status === 'retrying' && !!task.waitingSince

export function retryHint({ task, steps }: HubTaskDetail) {
  if (isWaiting(task)) return '每 10 分钟自动再看一次。确定不会再同步时才忽略'
  if (steps.length === 0) return '流程已不存在，只能忽略'
  if (task.step && !steps.some((step) => step.name === task.step)) {
    return `步骤“${task.step}”已不存在，“重试”会从第一步重做，可能再次修改已有单据`
  }
  return '“重试”从当前步骤继续'
}

export const skippedLines = (result: HubActionResult, tasks: HubTask[]) =>
  result.skipped.map(({ id, reason }) => {
    const task = tasks.find((row) => row.ID === id)
    return `${task ? task.bizKey : `任务 #${id}`}：${reason}`
  })
