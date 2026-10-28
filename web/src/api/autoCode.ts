import { request } from '@/utils/request'
import type { ApiResponse, PageInfo, RecordPayload } from '@/types/api'
import type {
  DatabaseColumn,
  DatabaseResponse,
  DatabaseTable,
  MCPContent,
  MCPOverview
} from '@/types/autoCode'
import type { BaseMenu } from '@/types/menu'
import type { SysDictionary } from '@/types/dictionary'
import type { SysApi } from '@/api/api'
import { useUserStore } from '@/pinia/modules/user'

type MessageResponse = ApiResponse<RecordPayload>

export type AutoCodeHistory = {
  ID: number
  CreatedAt: string
  structName: string
  description: string
  tableName: string
  flag: number
  request: string
}

export type AutoCodePackage = {
  ID: number
  packageName: string
  template: string
  label: string
  desc: string
}

export type PluginInfo = {
  pluginName: string
  pluginType: 'server' | 'web' | 'full'
  apis: SysApi[] | null
  menus: BaseMenu[] | null
  dictionaries: SysDictionary[] | null
}

export type PluginInstallResponse = ApiResponse<
  { code: number; msg: string }[] | null
>

type AutoCodeHistoryPage = {
  list: AutoCodeHistory[]
  total: number
  page: number
  pageSize: number
}

const DEFAULT_LLM_TIMEOUT = 1000 * 60 * 10

const LLM_AUTO_URL = '/autoCode/llmAuto'
const LLM_AUTO_SSE_URL = '/autoCode/llmAutoSSE'
const timerHost = typeof window !== 'undefined' ? window : globalThis

/** LLM 流式返回的事件载荷（兼容多种后端字段命名） */
export interface LLMStreamEvent {
  event?: string
  type?: string
  answer?: string
  text?: string
  content?: string
  output?: string
  delta?: string
  chunk?: string
  msg?: string
  message?: string
  error?: string
  status?: string
  conversation_id?: string
  conversationId?: string
  message_id?: string
  messageId?: string
  [key: string]: unknown
}

/** onMessage 回调收到的流式消息 */
export interface LLMStreamMessage {
  event: string
  data: LLMStreamEvent | string
  rawData: string
  text: string
  conversationId: string
  messageId: string
}

/** 流式请求可配置项 */
export interface LLMStreamOptions {
  controller?: AbortController
  timeout?: number
  headers?: Record<string, string>
  onMessage?: (_message: LLMStreamMessage) => void
}

/** llmAuto 非流式请求可配置项 */
export interface LLMAutoOptions {
  timeout?: number
  donNotShowLoading?: boolean
}

interface LLMStreamState {
  answerText: string
  conversationId: string
  messageId: string
  lastPayload: LLMStreamEvent | null
}

const firstText = (...values: unknown[]): string => {
  const found = values.find((item) => typeof item === 'string' && item.trim())
  return typeof found === 'string' ? found : ''
}

const mergeStreamText = (current: string, incoming: unknown): string => {
  const next = String(incoming || '')
  if (!next) return current
  if (!current) return next
  if (next === current) return current
  if (next.length > current.length && next.startsWith(current)) return next
  return `${current}${next}`
}

const pickStreamText = (payload: unknown): string => {
  if (typeof payload === 'string') return payload
  if (!payload || typeof payload !== 'object') return ''
  const record = payload as LLMStreamEvent
  return firstText(
    record.answer,
    record.text,
    record.content,
    record.output,
    record.delta,
    record.chunk
  )
}

const parseFetchBody = async (response: Response): Promise<RecordPayload | string> => {
  const contentType = String(response.headers.get('content-type') || '').toLowerCase()
  if (contentType.includes('application/json')) {
    return (await response.json()) as RecordPayload
  }
  return response.text()
}

const buildFetchError = async (response: Response): Promise<Error> => {
  const body = await parseFetchBody(response)
  const bodyRecord = (typeof body === 'object' && body !== null ? body : {}) as RecordPayload
  const message =
    firstText(bodyRecord.msg, bodyRecord.message, bodyRecord.error) ||
    (typeof body === 'string' ? body.trim() : '') ||
    response.statusText ||
    'Request failed'
  return new Error(message)
}

const buildLLMStreamResult = (state: LLMStreamState): RecordPayload => {
  const payload: RecordPayload =
    state.lastPayload && typeof state.lastPayload === 'object'
      ? { ...state.lastPayload }
      : {}

  if (state.answerText) {
    payload.answer = state.answerText
  }
  if (state.conversationId && !firstText(payload.conversation_id, payload.conversationId)) {
    payload.conversation_id = state.conversationId
  }
  if (state.messageId && !firstText(payload.message_id, payload.messageId)) {
    payload.message_id = state.messageId
  }
  return payload
}

const createLLMFetchHeaders = (
  extraHeaders: Record<string, string> = {}
): Record<string, string> => {
  const userStore = useUserStore()
  return {
    'Content-Type': 'application/json',
    Accept: 'text/event-stream',
    'x-token': userStore.token || '',
    'x-user-id': String(userStore.userInfo.ID || userStore.userInfo.id || ''),
    ...extraHeaders
  }
}

export const preview = (data: RecordPayload): Promise<ApiResponse<{ autoCode: Record<string, string> }>> =>
  request({ url: '/autoCode/preview', method: 'post', data })

export const createTemp = (data: RecordPayload): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/autoCode/createTemp', method: 'post', data })

export const getDB = (params: RecordPayload = {}): Promise<ApiResponse<DatabaseResponse>> =>
  request({ url: '/autoCode/getDB', method: 'get', params })

export const getTable = (params: RecordPayload): Promise<ApiResponse<{ tables: DatabaseTable[] | null }>> =>
  request({ url: '/autoCode/getTables', method: 'get', params })

export const getColumn = (params: RecordPayload): Promise<ApiResponse<{ columns: DatabaseColumn[] | null }>> =>
  request({ url: '/autoCode/getColumn', method: 'get', params })

export const getSysHistory = (
  data: PageInfo
): Promise<ApiResponse<AutoCodeHistoryPage>> =>
  request({ url: '/autoCode/getSysHistory', method: 'post', data })

export const rollback = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/autoCode/rollback', method: 'post', data })

export const getMeta = (data: RecordPayload): Promise<ApiResponse<{ meta: string }>> =>
  request({ url: '/autoCode/getMeta', method: 'post', data })

export const delSysHistory = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/autoCode/delSysHistory', method: 'post', data })

export const createPackageApi = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/autoCode/createPackage', method: 'post', data })

export const saveAIWorkflowSession = (
  data: RecordPayload
): Promise<MessageResponse> =>
  request({
    url: '/autoCode/saveAIWorkflowSession',
    method: 'post',
    data,
    donNotShowLoading: true
  })

export const getAIWorkflowSessionList = (
  data: RecordPayload
): Promise<ApiResponse<RecordPayload>> =>
  request({
    url: '/autoCode/getAIWorkflowSessionList',
    method: 'post',
    data,
    donNotShowLoading: true
  })

export const getAIWorkflowSessionDetail = (
  data: RecordPayload
): Promise<ApiResponse<RecordPayload>> =>
  request({
    url: '/autoCode/getAIWorkflowSessionDetail',
    method: 'post',
    data,
    donNotShowLoading: true
  })

export const deleteAIWorkflowSession = (data: RecordPayload): Promise<MessageResponse> =>
  request({
    url: '/autoCode/deleteAIWorkflowSession',
    method: 'post',
    data,
    donNotShowLoading: true
  })

export const dumpAIWorkflowMarkdown = (
  data: RecordPayload
): Promise<MessageResponse> =>
  request({ url: '/autoCode/dumpAIWorkflowMarkdown', method: 'post', data })

export const getPackageApi = (): Promise<
  ApiResponse<{ pkgs: AutoCodePackage[] }>
> =>
  request({ url: '/autoCode/getPackage', method: 'post' })

export const deletePackageApi = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/autoCode/delPackage', method: 'post', data })

export const getTemplatesApi = (): Promise<ApiResponse<string[]>> =>
  request({ url: '/autoCode/getTemplates', method: 'get' })

export const installPlug = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/autoCode/installPlug', method: 'post', data })

export const pubPlug = (params: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/autoCode/pubPlug', method: 'post', params })

export const llmAuto = (
  data: RecordPayload,
  options: LLMAutoOptions = {}
): Promise<ApiResponse<RecordPayload>> =>
  request({
    url: LLM_AUTO_URL,
    method: 'post',
    data: { ...data },
    timeout: options.timeout ?? DEFAULT_LLM_TIMEOUT,
    loadingOption: {
      lock: true,
      fullscreen: true,
      persistLoading: true,
      text: '小淼正在思考，请稍候...'
    },
    donNotShowLoading: options.donNotShowLoading ?? false
  })

const streamLLMRequest = async (
  url: string,
  data: RecordPayload,
  options: LLMStreamOptions = {}
): Promise<RecordPayload> => {
  const controller = options.controller || new AbortController()
  const timeout = options.timeout ?? DEFAULT_LLM_TIMEOUT
  let timeoutId: ReturnType<typeof setTimeout> | null = null
  let timeoutTriggered = false

  if (timeout > 0) {
    timeoutId = setTimeout(() => {
      timeoutTriggered = true
      controller.abort()
    }, timeout)
  }

  const state: LLMStreamState = {
    answerText: '',
    conversationId: '',
    messageId: '',
    lastPayload: null
  }

  const handleSSEEvent = (event: LLMStreamEvent) => {
    const eventName = firstText(event.event, event.type) || 'message'
    const text = pickStreamText(event)

    state.lastPayload = event
    state.conversationId =
      firstText(event.conversation_id, event.conversationId) || state.conversationId
    state.messageId = firstText(event.message_id, event.messageId) || state.messageId

    if (text) {
      state.answerText = mergeStreamText(state.answerText, text)
    }

    if (eventName === 'error' || event.error || event.status === 'error') {
      throw new Error(firstText(event.message, event.msg, event.error) || 'LLM stream failed')
    }

    options.onMessage?.({
      event: eventName,
      data: event,
      rawData: JSON.stringify(event),
      text: state.answerText,
      conversationId: state.conversationId,
      messageId: state.messageId
    })
  }

  try {
    const fetchUrl = `${import.meta.env.VITE_BASE_API || ''}${url}`
    console.debug('[SSE] fetch →', fetchUrl)

    const response = await fetch(fetchUrl, {
      method: 'POST',
      headers: createLLMFetchHeaders(options.headers),
      body: JSON.stringify({
        ...data,
        response_mode: data?.response_mode || 'streaming'
      }),
      signal: controller.signal
    })

    if (!response.ok) {
      throw await buildFetchError(response)
    }

    const contentType = String(response.headers.get('content-type') || '').toLowerCase()
    if (!contentType.includes('text/event-stream') || !response.body) {
      console.warn(
        '[SSE] 响应非 SSE 格式，Content-Type:',
        contentType,
        '| 降级为普通 JSON 解析'
      )
      const body = await parseFetchBody(response)
      const bodyRecord = (
        typeof body === 'object' && body !== null ? body : {}
      ) as RecordPayload
      if (typeof bodyRecord.code !== 'undefined' && bodyRecord.code !== 0) {
        throw new Error(firstText(bodyRecord.msg) || 'LLM request failed')
      }
      return bodyRecord
    }
    console.debug('[SSE] 已进入流式读取模式')

    const reader = response.body.getReader()
    const decoder = new TextDecoder()
    let buffer = ''
    let done = false

    while (!done) {
      const result = await reader.read()
      done = result.done
      if (done) break

      buffer += decoder.decode(result.value, { stream: true })
      const lines = buffer.split('\n')
      // 最后一个元素可能是不完整的行，保留到下次
      buffer = lines.pop() || ''

      for (const line of lines) {
        const trimmed = line.trim()
        if (!trimmed) continue
        if (trimmed.startsWith('data:')) {
          const dataStr = trimmed.slice(5).trim()
          if (!dataStr || dataStr === '[DONE]') continue
          try {
            const event = JSON.parse(dataStr) as LLMStreamEvent
            handleSSEEvent(event)
          } catch {
            // 非 JSON 数据，作为文本处理
            if (dataStr) {
              state.answerText += dataStr
              options.onMessage?.({
                event: 'message',
                data: dataStr,
                rawData: dataStr,
                text: state.answerText,
                conversationId: state.conversationId,
                messageId: state.messageId
              })
            }
          }
        }
      }
    }

    // 处理 buffer 中剩余的数据
    if (buffer.trim()) {
      const trimmed = buffer.trim()
      if (trimmed.startsWith('data:')) {
        const dataStr = trimmed.slice(5).trim()
        if (dataStr && dataStr !== '[DONE]') {
          try {
            const event = JSON.parse(dataStr) as LLMStreamEvent
            handleSSEEvent(event)
          } catch {
            state.answerText += dataStr
          }
        }
      }
    }

    return buildLLMStreamResult(state)
  } catch (error) {
    if (controller.signal.aborted && timeoutTriggered) {
      throw new Error('LLM stream request timed out')
    }
    throw error
  } finally {
    if (timeoutId) timerHost.clearTimeout(timeoutId)
  }
}

export const llmAutoStream = async (
  data: RecordPayload,
  options: LLMStreamOptions = {}
): Promise<RecordPayload> => streamLLMRequest(LLM_AUTO_URL, data, options)

export const llmAutoSSEStream = async (
  data: RecordPayload,
  options: LLMStreamOptions = {}
): Promise<RecordPayload> => streamLLMRequest(LLM_AUTO_SSE_URL, data, options)

export const analyzeRequirementByAI = (
  data: RecordPayload,
  options: LLMAutoOptions = {}
): Promise<ApiResponse<RecordPayload>> =>
  llmAuto(
    {
      mode: 'analysisChat',
      ...data
    },
    {
      ...options,
      donNotShowLoading: options.donNotShowLoading ?? true
    }
  )

export const analyzeRequirementByAIStream = (
  data: RecordPayload,
  options: LLMStreamOptions = {}
): Promise<RecordPayload> =>
  llmAutoStream(
    {
      mode: 'analysisChat',
      ...data
    },
    options
  )

export const analyzeRequirementByAISSEStream = (
  data: RecordPayload,
  options: LLMStreamOptions = {}
): Promise<RecordPayload> =>
  llmAutoSSEStream(
    {
      mode: 'analysisChat',
      ...data
    },
    options
  )

export const generatePromptFlowByAI = (
  data: RecordPayload,
  options: LLMAutoOptions = {}
): Promise<ApiResponse<RecordPayload>> =>
  llmAuto(
    {
      mode: 'workflowPromptChat',
      ...data
    },
    {
      ...options,
      donNotShowLoading: options.donNotShowLoading ?? true
    }
  )

export const generatePromptFlowByAIStream = (
  data: RecordPayload,
  options: LLMStreamOptions = {}
): Promise<RecordPayload> =>
  llmAutoStream(
    {
      mode: 'workflowPromptChat',
      ...data
    },
    options
  )

export const generatePromptFlowByAISSEStream = (
  data: RecordPayload,
  options: LLMStreamOptions = {}
): Promise<RecordPayload> =>
  llmAutoSSEStream(
    {
      mode: 'workflowPromptChat',
      ...data
    },
    options
  )

export const addFunc = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/autoCode/addFunc', method: 'post', data })

export const initMenu = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/autoCode/initMenu', method: 'post', data })

export const initAPI = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/autoCode/initAPI', method: 'post', data })

export const initDictionary = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/autoCode/initDictionary', method: 'post', data })

export const mcp = (data: RecordPayload): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/autoCode/mcp', method: 'post', data })

export const mcpStatus = (): Promise<ApiResponse<MCPOverview>> =>
  request({ url: '/autoCode/mcpStatus', method: 'post' })

export const mcpStart = (): Promise<ApiResponse<MCPOverview>> =>
  request({ url: '/autoCode/mcpStart', method: 'post' })

export const mcpStop = (): Promise<ApiResponse<MCPOverview>> =>
  request({ url: '/autoCode/mcpStop', method: 'post' })

export const mcpList = (data: RecordPayload = {}): Promise<ApiResponse<MCPOverview>> =>
  request({ url: '/autoCode/mcpList', method: 'post', data })

export const mcpTest = (data: RecordPayload): Promise<ApiResponse<MCPContent[]>> =>
  request({ url: '/autoCode/mcpTest', method: 'post', data })

export const getPluginList = (): Promise<ApiResponse<PluginInfo[] | null>> =>
  request({ url: '/autoCode/getPluginList', method: 'get' })

export const removePlugin = (params: {
  pluginName: string
  pluginType: PluginInfo['pluginType']
}): Promise<MessageResponse> =>
  request({ url: '/autoCode/removePlugin', method: 'post', params })
