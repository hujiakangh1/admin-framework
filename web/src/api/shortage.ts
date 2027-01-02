import { useUserStore } from '@/pinia/modules/user'
import type { ApiResponse } from '@/types/api'
import type {
  ShortageAsk,
  ShortageCall,
  ShortageKey,
  ShortageLine,
  ShortageList,
  ShortageQuery,
  ShortageReply
} from '@/types/shortage'
import { readEvents } from '@/utils/eventStream'
import { request } from '@/utils/request'

const get = <T>(url: string, params: object, quiet = true) =>
  request<ApiResponse<T>>({
    url: `/shortage${url}`,
    method: 'get',
    params,
    silentError: quiet,
    donNotShowLoading: true
  })

// The page shows what is wrong in its place, so these requests stay quiet.
export const getShortages = (query: ShortageQuery) =>
  get<ShortageList>('/list', query)
export const getShortage = (key: ShortageKey) =>
  get<ShortageLine>('/detail', key)
export const getShortageAsks = (pageSize: number) =>
  get<{ list: ShortageAsk[]; total: number }>('/asks', { pageSize })
export const refreshShortages = () =>
  request<ApiResponse>({
    url: '/shortage/refresh',
    method: 'post',
    silentError: true,
    donNotShowLoading: true
  })

// Asks a question. onCall gets every use of a tool while the answer is still
// being worked out. Errors carry a message for the user.
export async function askShortage(
  question: string,
  conversation: string,
  onCall: (call: ShortageCall) => void,
  signal: AbortSignal
): Promise<ShortageReply> {
  const user = useUserStore()
  const response = await fetch(
    `${import.meta.env.VITE_BASE_API || ''}/shortage/ask`,
    {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Accept: 'text/event-stream',
        'x-token': user.token || ''
      },
      body: JSON.stringify({ question, conversation }),
      signal
    }
  )
  const token = response.headers.get('new-token')
  if (token) user.setToken(token)
  const type = response.headers.get('Content-Type') ?? ''
  if (!response.ok || !type.includes('text/event-stream') || !response.body) {
    const refused = (await response.json().catch(() => null)) as {
      msg?: string
    } | null
    throw new Error(refused?.msg || '提问失败，请重试')
  }
  let reply: ShortageReply | undefined
  let problem = ''
  await readEvents(response.body, (name, data) => {
    if (name === 'call') onCall(data as ShortageCall)
    else if (name === 'answer') reply = data as ShortageReply
    else if (name === 'error') problem = (data as { message: string }).message
  })
  if (!reply) throw new Error(problem || '连接中断，没有收到回答，请重试')
  return reply
}
