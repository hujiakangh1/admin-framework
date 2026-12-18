import { describe, expect, it } from 'vitest'
import {
  formatCount,
  formatUpdatedDate,
  isLikelyRepositoryUrl,
  platformLabel,
  summarizeSyncAll,
  syncStatusLabel
} from './githubProjects'

describe('formatCount', () => {
  it('keeps small numbers and abbreviates thousands', () => {
    expect(formatCount(999)).toBe('999')
    expect(formatCount(1234)).toBe('1.2k')
    expect(formatCount(12000)).toBe('12k')
    expect(formatCount(0)).toBe('0')
  })
})

describe('formatUpdatedDate', () => {
  it('formats in Asia/Shanghai calendar days', () => {
    expect(formatUpdatedDate('2026-12-16T17:30:00Z')).toBe('2026-12-17')
  })

  it('returns empty text for missing or invalid dates', () => {
    expect(formatUpdatedDate(null)).toBe('')
    expect(formatUpdatedDate('not-a-date')).toBe('')
  })
})

describe('isLikelyRepositoryUrl', () => {
  it('accepts the forms the server accepts', () => {
    for (const input of [
      'owner/repo',
      'github.com/Owner/Repo.js',
      'https://github.com/a-b/c_d/',
      'https://github.com/a/b.git',
      '  https://www.github.com/a/b  '
    ]) {
      expect(isLikelyRepositoryUrl(input), input).toBe(true)
    }
  })

  it('rejects the forms the server rejects', () => {
    for (const input of [
      '',
      'a',
      'a/b/c',
      'https://gitlab.com/a/b',
      'http://github.com/a/b',
      'https://user@github.com/a/b',
      'a/..',
      'a/.',
      '-a/b',
      'a--b/c?x=1',
      'https://github.com/a/b#x',
      'a'.repeat(40) + '/b',
      'a/' + 'b'.repeat(101)
    ]) {
      expect(isLikelyRepositoryUrl(input), input).toBe(false)
    }
  })
})

describe('syncStatusLabel', () => {
  it('describes every sync outcome', () => {
    expect(syncStatusLabel('ok', '')).toBe('同步成功')
    expect(syncStatusLabel('pending', '')).toBe('待同步')
    expect(syncStatusLabel('not_found', '')).toBe('未找到仓库')
    expect(syncStatusLabel('failed', 'rate_limited')).toBe(
      '同步失败：GitHub 限流'
    )
    expect(syncStatusLabel('failed', 'network')).toBe('同步失败：网络错误')
    expect(syncStatusLabel('failed', 'forbidden')).toBe(
      '同步失败：GitHub 拒绝访问'
    )
    expect(syncStatusLabel('failed', 'bad_response')).toBe('同步失败：响应异常')
  })
})

describe('summarizeSyncAll', () => {
  it('reports success when every project synced', () => {
    expect(
      summarizeSyncAll([{ syncStatus: 'ok' }, { syncStatus: 'ok' }])
    ).toEqual({ type: 'success', message: '全部同步完成：2 个成功' })
  })

  it('counts every other status as a failure', () => {
    expect(
      summarizeSyncAll([
        { syncStatus: 'ok' },
        { syncStatus: 'failed' },
        { syncStatus: 'not_found' }
      ])
    ).toEqual({
      type: 'warning',
      message: '全部同步完成：1 个成功，2 个失败'
    })
  })
})

describe('Gitee repositories', () => {
  it('accepts Gitee addresses and rejects other hosts', () => {
    expect(isLikelyRepositoryUrl('https://gitee.com/a/b')).toBe(true)
    expect(isLikelyRepositoryUrl('gitee.com/a/b')).toBe(true)
    expect(isLikelyRepositoryUrl('www.gitee.com/a_b/c.d')).toBe(true)
    expect(isLikelyRepositoryUrl('http://gitee.com/a/b')).toBe(false)
    expect(isLikelyRepositoryUrl('https://gitlab.com/a/b')).toBe(false)
    expect(isLikelyRepositoryUrl('gitee.com/a/' + 'x'.repeat(95))).toBe(false)
  })

  it('names the platform', () => {
    expect(platformLabel('gitee')).toBe('Gitee')
    expect(platformLabel('github')).toBe('GitHub')
    expect(platformLabel('')).toBe('GitHub')
  })

  it('puts the platform into rate limit and refusal labels only', () => {
    expect(syncStatusLabel('failed', 'rate_limited', 'gitee')).toBe(
      '同步失败：Gitee 限流'
    )
    expect(syncStatusLabel('failed', 'forbidden', 'gitee')).toBe(
      '同步失败：Gitee 拒绝访问'
    )
    expect(syncStatusLabel('failed', 'network', 'gitee')).toBe(
      '同步失败：网络错误'
    )
    expect(syncStatusLabel('failed', 'rate_limited')).toBe(
      '同步失败：GitHub 限流'
    )
  })
})
