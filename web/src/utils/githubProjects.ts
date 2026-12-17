const shanghaiDate = new Intl.DateTimeFormat('en-CA', {
  timeZone: 'Asia/Shanghai',
  year: 'numeric',
  month: '2-digit',
  day: '2-digit'
})

export function formatCount(value: number): string {
  if (value < 1000) return String(value)
  const thousands = value / 1000
  const rounded =
    thousands >= 10 ? Math.round(thousands) : Math.round(thousands * 10) / 10
  return `${rounded}k`
}

export function formatUpdatedDate(iso: string | null | undefined): string {
  if (!iso) return ''
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return ''
  return shanghaiDate.format(date)
}

const ownerPattern = /^[A-Za-z0-9](?:[A-Za-z0-9]|-[A-Za-z0-9]){0,38}$/
const repoPattern = /^[A-Za-z0-9._-]{1,100}$/
const prefixes = [
  'https://github.com/',
  'https://www.github.com/',
  'github.com/'
]

// Mirrors the server's ParseRepository so obvious mistakes show before saving;
// the server stays the authority.
export function isLikelyRepositoryUrl(input: string): boolean {
  let value = input.trim()
  if (!value || /[?#@\s]/.test(value)) return false
  const lower = value.toLowerCase()
  if (
    value.includes('://') ||
    lower.startsWith('github.com/') ||
    lower.startsWith('www.github.com/')
  ) {
    const prefix = prefixes.find((item) => lower.startsWith(item))
    if (!prefix) return false
    value = value.slice(prefix.length)
  }
  if (value.endsWith('/')) value = value.slice(0, -1)
  if (value.endsWith('.git')) value = value.slice(0, -4)
  const parts = value.split('/')
  if (parts.length !== 2) return false
  const [owner, repo] = parts
  return (
    ownerPattern.test(owner) &&
    repoPattern.test(repo) &&
    repo !== '.' &&
    repo !== '..'
  )
}

const syncErrors: Record<string, string> = {
  rate_limited: 'GitHub 限流',
  forbidden: 'GitHub 拒绝访问',
  network: '网络错误',
  bad_response: '响应异常'
}

export function syncStatusLabel(status: string, error: string): string {
  if (status === 'ok') return '同步成功'
  if (status === 'pending') return '待同步'
  if (status === 'not_found') return '未找到仓库'
  return `同步失败：${syncErrors[error] || '未知原因'}`
}

export interface SyncAllSummary {
  type: 'success' | 'warning'
  message: string
}

// Summarize the projects after a sync-all finishes; anything not "ok" failed.
export function summarizeSyncAll(
  rows: ReadonlyArray<{ syncStatus: string }>
): SyncAllSummary {
  const ok = rows.filter((row) => row.syncStatus === 'ok').length
  const failed = rows.length - ok
  if (!failed) return { type: 'success', message: `全部同步完成：${ok} 个成功` }
  return {
    type: 'warning',
    message: `全部同步完成：${ok} 个成功，${failed} 个失败`
  }
}
