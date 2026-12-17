import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  confirmFor,
  logFilterFor,
  needsConfirm,
  startAutoRefresh
} from './autoSync'

describe('auto sync panel rules', () => {
  // Retrying sales orders reruns the whole sales order pull, which also
  // creates new Kingdee orders, so turning on retry asks too.
  it('confirms when enabling plans that can create Kingdee orders', () => {
    expect(needsConfirm('sales_order_lingxing_to_kingdee', true)).toBe(true)
    expect(needsConfirm('retry', true)).toBe(true)
    expect(needsConfirm('sales_order_lingxing_to_kingdee', false)).toBe(false)
    expect(needsConfirm('retry', false)).toBe(false)
    expect(needsConfirm('warehouse_kingdee_to_lingxing', true)).toBe(false)
  })

  it('explains what each confirmation turns on', () => {
    expect(confirmFor('sales_order_lingxing_to_kingdee').title).toBe(
      '开启销售订单自动同步'
    )
    expect(confirmFor('retry').title).toBe('开启失败重试')
    expect(confirmFor('retry').message).toContain('在金蝶创建销售订单')
  })

  it('filters run logs by what each plan writes', () => {
    expect(logFilterFor('retry')).toEqual({ triggerType: 'retry' })
    expect(logFilterFor('material_kingdee_to_lingxing')).toEqual({
      syncType: 'material_kingdee_to_lingxing',
      triggerType: 'scheduled'
    })
  })
})

describe('auto refresh', () => {
  afterEach(() => vi.useRealTimers())

  it('reloads every interval until stopped', async () => {
    vi.useFakeTimers()
    const load = vi.fn().mockResolvedValue(true)
    const stop = startAutoRefresh(load, 60_000)
    await vi.advanceTimersByTimeAsync(120_000)
    expect(load).toHaveBeenCalledTimes(2)
    stop()
    await vi.advanceTimersByTimeAsync(120_000)
    expect(load).toHaveBeenCalledTimes(2)
  })

  // A failed load already shows an error toast; repeating it every minute
  // (e.g. permissions not provisioned yet) would flood the page.
  it('stops after a failed load', async () => {
    vi.useFakeTimers()
    const load = vi.fn().mockResolvedValue(false)
    startAutoRefresh(load, 60_000)
    await vi.advanceTimersByTimeAsync(300_000)
    expect(load).toHaveBeenCalledTimes(1)
  })
})
