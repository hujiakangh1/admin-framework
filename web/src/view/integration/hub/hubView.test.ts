import { describe, expect, it } from 'vitest'
import type { HubFlow, HubTask, HubTaskDetail } from '@/types/integrationHub'
import {
  approvalText,
  enableQuestion,
  heldItemsText,
  hubErrorLabel,
  hubResultLabel,
  hubStatusOptions,
  hubStatusTag,
  isWaiting,
  operatorName,
  retryNote,
  retryHint,
  skippedLines,
  stepStates,
  stepTitle,
  usageText
} from './hubView'

const steps = [
  { name: 'one', title: '校验' },
  { name: 'two', title: '保存任岗' },
  { name: 'three', title: '提交审核' }
]

const task = (over: Partial<HubTask> = {}): HubTask => ({
  ID: 1,
  createdAt: '',
  updatedAt: '',
  flow: 'a',
  bizKey: 'E1',
  sourceVersion: 1,
  status: 'manual',
  step: 'two',
  attempts: 5,
  nextRunAt: null,
  lastErrorCode: '',
  lastErrorMessage: '',
  manualSince: null,
  waitingSince: null,
  ...over
})

const flow = (over: Partial<HubFlow> = {}): HubFlow => ({
  flow: 'a',
  title: '甲',
  enabled: true,
  intervalMinutes: 5,
  nextPollAt: null,
  holdUntil: null,
  holdReason: '',
  lastPollAt: null,
  lastPollStatus: '',
  lastPollMessage: '',
  pendingRemovals: 0,
  pendingItems: [],
  polls: true,
  steps,
  counts: {},
  alerts: [],
  ...over
})

const detail = (over: Partial<HubTaskDetail> = {}): HubTaskDetail => ({
  task: task(),
  steps,
  logs: [],
  links: [],
  operators: {},
  ...over
})

describe('hub labels', () => {
  it('translates task statuses in the order of the work', () => {
    expect(hubStatusOptions.map((option) => option.label)).toEqual([
      '待处理',
      '执行中',
      '待重试',
      '待人工',
      '成功',
      '已忽略'
    ])
    expect(hubStatusTag('manual')).toEqual({ label: '待人工', type: 'danger' })
    expect(hubStatusTag('retrying').type).toBe('warning')
    expect(hubStatusTag('later')).toEqual({ label: 'later', type: 'info' })
  })

  it('translates log results', () => {
    const codes =
      'success retry manual waiting held released restart operator later'
    expect(codes.split(' ').map(hubResultLabel)).toEqual([
      '成功',
      '将重试',
      '转人工',
      '等待',
      '连接暂停',
      '已中断',
      '来源有变化',
      '人工操作',
      'later'
    ])
  })

  it('warns that approvals are caught up on', () => {
    const catchUp = '关闭期间通过的审批也会补上'
    expect(enableQuestion('feishu_expense')).toContain(catchUp)
    expect(enableQuestion('feishu_payment')).toContain(catchUp)
    expect(enableQuestion('beisen_departments')).toBe(
      '开启后系统会自动处理任务，可能在金蝶新增或修改单据。请确认已完成联调和映射配置。'
    )
  })

  it('translates the problems of approvals', () => {
    const labels = {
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
      before_start: '早于起始时间',
      'rejected:1390002': '对方拒绝（1390002）'
    }
    expect(Object.keys(labels).map(hubErrorLabel)).toEqual(
      Object.values(labels)
    )
  })

  it('translates error codes and keeps the number', () => {
    const codes =
      'transient unknown rejected connection internal_error mapping_missing payload_invalid waiting other'
    expect(codes.split(' ').map(hubErrorLabel)).toEqual([
      '暂时失败',
      '结果不明',
      '对方拒绝',
      '连接问题',
      '内部错误',
      '缺少映射',
      '来源数据无效',
      '等待前置数据',
      'other'
    ])
    const hr =
      'source_missing parent_missing source_invalid target_exists target_repeated target_missing target_in_use organization_changed audit_lost status_unknown number_changed account_unclear account_refused'
    expect(hr.split(' ').map(hubErrorLabel)).toEqual([
      '来源查不到',
      '缺少上级',
      '来源数据不完整',
      '金蝶可能已有该资料',
      '金蝶重复对应',
      '金蝶资料不存在',
      '金蝶资料已被使用',
      '所属组织变化',
      '金蝶未恢复审核',
      '人员状态待确认',
      '工号变化',
      '登录账号不确定',
      '登录账号未停用'
    ])
    expect(hubErrorLabel('rejected:11')).toBe('对方拒绝（11）')
    expect(hubErrorLabel('other:11')).toBe('other:11')
    expect(hubErrorLabel('')).toBe('')
  })

  it('names operators', () => {
    const value = detail({ operators: { '7': '测试员', '8': '' } })
    expect(operatorName(value, 7)).toBe('测试员')
    expect(operatorName(value, 8)).toBe('用户 #8')
    expect(operatorName(value, 9)).toBe('用户 #9')
    expect(operatorName(value, 0)).toBe('')
  })

  it('shows the usage', () => {
    expect(usageText({ calls: 12480, limit: 100000, warning: false })).toBe(
      '今日金蝶调用 12,480 / 100,000'
    )
    expect(usageText(null)).toBe('')
  })
})

describe('step progress', () => {
  const statuses = (over: Partial<HubTask>) =>
    stepStates(detail({ task: task(over) })).map((step) => step.status)

  it('marks where the task is', () => {
    expect(statuses({ status: 'manual' })).toEqual(['success', 'error', 'wait'])
    expect(statuses({ status: 'ignored' })).toEqual([
      'success',
      'error',
      'wait'
    ])
    for (const status of ['pending', 'running', 'retrying']) {
      expect(statuses({ status })).toEqual(['success', 'process', 'wait'])
    }
    expect(statuses({ status: 'success' })).toEqual([
      'success',
      'success',
      'success'
    ])
    expect(stepStates(detail())[1].title).toBe('保存任岗')
  })

  it('survives removed steps and flows', () => {
    expect(statuses({ step: 'gone' })).toEqual(['wait', 'wait', 'wait'])
    expect(stepStates(detail({ steps: [] }))).toEqual([])
  })

  it('names the current step in the list', () => {
    expect(stepTitle([flow()], task())).toBe('保存任岗')
    expect(stepTitle([flow()], task({ step: 'gone' }))).toBe('gone')
    expect(stepTitle([], task())).toBe('two')
  })
})

describe('results of an action', () => {
  it('warns when a retried flow is off', () => {
    const flows = [
      flow({ enabled: false }),
      flow({ flow: 'b', title: '乙', enabled: false }),
      flow({ flow: 'c', title: '丙' })
    ]
    expect(retryNote([task(), task({ ID: 2 })], flows)).toBe(
      '流程“甲”已关闭，开启后才会执行'
    )
    expect(retryNote([task(), task({ flow: 'b' })], flows)).toBe(
      '流程“甲”、“乙”已关闭，开启后才会执行'
    )
    expect(retryNote([task({ flow: 'c' })], flows)).toBe('')
  })

  it('says when a retried task waits for a paused flow', () => {
    const now = Date.parse('2026-12-25T02:00:00Z')
    const flows = [
      flow({ holdUntil: '2026-12-25T02:05:00Z' }),
      flow({ flow: 'b', title: '乙', holdUntil: '2026-12-25T01:59:00Z' }),
      flow({
        flow: 'c',
        title: '丙',
        enabled: false,
        holdUntil: '2026-12-25T02:05:00Z'
      })
    ]
    expect(retryNote([task()], flows, now)).toBe(
      '流程“甲”因连接问题暂停，恢复后才会执行'
    )
    expect(retryNote([task({ flow: 'b' })], flows, now)).toBe('')
    expect(retryNote([task(), task({ flow: 'c' })], flows, now)).toBe(
      '流程“丙”已关闭，开启后才会执行；流程“甲”因连接问题暂停，恢复后才会执行'
    )
  })

  it('says that a removed step starts the task over', () => {
    expect(retryHint(detail())).toBe('“重试”从当前步骤继续')
    expect(retryHint(detail({ task: task({ step: 'gone' }) }))).toBe(
      '步骤“gone”已不存在，“重试”会从第一步重做，可能再次修改已有单据'
    )
    expect(retryHint(detail({ steps: [] }))).toBe('流程已不存在，只能忽略')
  })

  it('lets a waiting task only be ignored', () => {
    const waiting = task({
      status: 'retrying',
      waitingSince: '2026-01-01T00:00:00Z'
    })
    expect(isWaiting(waiting)).toBe(true)
    expect(isWaiting(task({ status: 'retrying' }))).toBe(false)
    expect(isWaiting(task())).toBe(false)
    expect(retryHint(detail({ task: waiting }))).toBe(
      '每 10 分钟自动再看一次。确定不会再同步时才忽略'
    )
  })

  it('names unreadable source data', () => {
    expect(hubErrorLabel('payload_unreadable')).toBe('来源数据无法读取')
  })

  it('says which tasks were left alone', () => {
    const result = {
      done: 1,
      skipped: [
        { id: 1, reason: '任务不是待人工状态' },
        { id: 9, reason: '任务不存在' }
      ]
    }
    expect(skippedLines(result, [task()])).toEqual([
      'E1：任务不是待人工状态',
      '任务 #9：任务不存在'
    ])
  })
})

describe('held removals', () => {
  it('lists the objects', () => {
    const pendingItems = [
      { bizKey: '101', state: 'inactive' },
      { bizKey: '102', state: 'inactive' },
      { bizKey: '103', state: 'missing' }
    ]
    expect(heldItemsText(flow({ pendingRemovals: 3, pendingItems }))).toBe(
      '停用：101、102；查不到：103'
    )
    expect(heldItemsText(flow({ pendingRemovals: 9, pendingItems }))).toBe(
      '停用：101、102；查不到：103（只列出前 3 个，共 9 个）'
    )
    expect(heldItemsText(flow())).toBe('')
  })

  it('says what a confirmation does', () => {
    expect(
      approvalText(flow({ title: '北森部门同步', pendingRemovals: 7 }))
    ).toBe(
      '“北森部门同步”有 7 个停用或缺失。确认后会在金蝶停用北森已停用的资料；北森查不到的不会停用，会转人工处理。'
    )
  })
})
