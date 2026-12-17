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
const giteeOwnerPattern = /^[A-Za-z0-9][A-Za-z0-9._-]{0,38}$/
const giteeRepoPattern = /^[A-Za-z0-9._-]{1,94}$/
const githubPrefixes = [
  'https://github.com/',
  'https://www.github.com/',
  'github.com/',
  'www.github.com/'
]
const giteePrefixes = [
  'https://gitee.com/',
  'https://www.gitee.com/',
  'gitee.com/',
  'www.gitee.com/'
]

// Mirrors the server's ParseRepository so obvious mistakes show before saving;
// the server stays the authority.
export function isLikelyRepositoryUrl(input: string): boolean {
  let value = input.trim()
  if (!value || /[?#@\s]/.test(value)) return false
  const lower = value.toLowerCase()
  let gitee = false
  const giteePrefix = giteePrefixes.find((item) => lower.startsWith(item))
  const githubPrefix = githubPrefixes.find((item) => lower.startsWith(item))
  if (giteePrefix) {
    value = value.slice(giteePrefix.length)
    gitee = true
  } else if (githubPrefix) {
    value = value.slice(githubPrefix.length)
  } else if (value.includes('://')) {
    return false
  }
  if (value.endsWith('/')) value = value.slice(0, -1)
  if (value.endsWith('.git')) value = value.slice(0, -4)
  const parts = value.split('/')
  if (parts.length !== 2) return false
  const [owner, repo] = parts
  return (
    (gitee ? giteeOwnerPattern : ownerPattern).test(owner) &&
    (gitee ? giteeRepoPattern : repoPattern).test(repo) &&
    repo !== '.' &&
    repo !== '..'
  )
}

export function platformLabel(platform: string | undefined): string {
  return platform === 'gitee' ? 'Gitee' : 'GitHub'
}

const syncErrors: Record<string, string> = {
  rate_limited: '限流',
  forbidden: '拒绝访问',
  network: '网络错误',
  bad_response: '响应异常'
}
const platformErrors = new Set(['rate_limited', 'forbidden'])

export function syncStatusLabel(
  status: string,
  error: string,
  platform?: string
): string {
  if (status === 'ok') return '同步成功'
  if (status === 'pending') return '待同步'
  if (status === 'not_found') return '未找到仓库'
  const reason = syncErrors[error]
  if (!reason) return '同步失败：未知原因'
  return platformErrors.has(error)
    ? `同步失败：${platformLabel(platform)} ${reason}`
    : `同步失败：${reason}`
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
