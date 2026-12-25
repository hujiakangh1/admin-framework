import type { Info } from '@/plugin/announcement/api/info'
import type { ApiResponse } from '@/types/api'
import { formatTimeToStr } from '@/utils/date'

export interface Notice {
  id: number
  title: string
  content: string
  date: string
}

export interface NoticeResult {
  state: 'ready' | 'denied' | 'failed'
  items: Notice[]
}

type InfoPage = { list: (Info & { ID: number })[] }

// 后端 CasbinHandler 拒绝访问时返回的提示
const DENIED_MESSAGE = '权限不足'

export const readNotices = async (
  fetch: () => Promise<ApiResponse<InfoPage>>
): Promise<NoticeResult> => {
  try {
    const res = await fetch()
    if (res.code !== 0) {
      return { state: res.msg === DENIED_MESSAGE ? 'denied' : 'failed', items: [] }
    }
    const items = res.data.list.map((item) => ({
      id: item.ID,
      title: item.title,
      content: item.content,
      date: item.CreatedAt ? formatTimeToStr(item.CreatedAt, 'yyyy-MM-dd') : ''
    }))
    return { state: 'ready', items }
  } catch {
    return { state: 'failed', items: [] }
  }
}
