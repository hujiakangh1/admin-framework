import { describe, expect, it } from 'vitest'
import { readNotices } from './notices'

const row = { ID: 7, title: '本周六停机维护', content: '<p>22:00 开始</p>', CreatedAt: '2026-12-24T10:00:00+08:00', attachments: [] }
const page = (list: (typeof row)[]) => ({ code: 0, msg: '获取成功', data: { list, total: list.length, page: 1, pageSize: 4 } })

describe('dashboard notices', () => {
  it('returns the announcements from the server', async () => {
    expect(await readNotices(async () => page([row]))).toEqual({
      state: 'ready',
      items: [{ id: 7, title: '本周六停机维护', content: '<p>22:00 开始</p>', date: '2026-12-24' }]
    })
  })

  it('is ready but empty when nothing has been published', async () => {
    expect(await readNotices(async () => page([]))).toEqual({ state: 'ready', items: [] })
  })

  it('tells a missing permission apart from a failure', async () => {
    const reply = (msg: string) => async () => ({ ...page([]), code: 7, msg })
    expect((await readNotices(reply('权限不足'))).state).toBe('denied')
    expect((await readNotices(reply('获取失败'))).state).toBe('failed')
  })

  it('reports a failed request instead of throwing', async () => {
    const result = await readNotices(() => Promise.reject(new Error('network')))
    expect(result).toEqual({ state: 'failed', items: [] })
  })
})
