import type { LLMStreamOptions } from '@/api/autoCode'

export type WorkflowTab = 'analysis' | 'workflow'
export type FlowType = 'gva_codegen' | 'gva_polish' | 'mcp_assist'

export type AnalysisForm = {
  requirement: string
  packageType: string
  businessScene: string
  extraConstraints: string
  hasClientPage: boolean
  clientPageDescription: string
  clientPageConstraints: string
}

export type WorkflowForm = {
  source: string
  flowType: FlowType
  extraConstraints: string
}

export type ModuleField = {
  name: string
  label: string
  type: string
  required: boolean
  description: string
  dictionary?: string
  relation?: string
}

export type AnalysisModule = {
  name: string
  label: string
  description: string
  fields: ModuleField[]
}

export type ClientPageField = {
  name: string
  label: string
  sourceModule: string
  sourceField: string
  displayType: string
  required: boolean
  description: string
}

export type ClientPage = {
  name: string
  label: string
  description: string
  pageType: string
  targetModules: string[]
  fields: ClientPageField[]
  interactions: string[]
  relations: string[]
}

export type AnalysisResult = {
  summary: string
  recommendedPackageType: string
  missingInfo: string[]
  suggestions: string[]
  modules: AnalysisModule[]
  clientPages: ClientPage[]
  rawText: string
  rawJson: string
}

export type WorkflowStep = {
  title: string
  goal: string
  prompt: string
  expectedOutput: string
  suggestedTool: string
  autoExecutable: boolean
}

export type WorkflowResult = {
  summary: string
  steps: WorkflowStep[]
  rawText: string
  rawJson: string
}

export type MessageRole = 'user' | 'assistant'

export type WorkflowMessage = {
  id: string
  role: MessageRole
  content: string
  snapshot: Record<string, unknown>
  conversationId: string
  messageId: string
  createdAt: string
}

export type WorkflowSession = {
  id: number
  tab: WorkflowTab
  title: string
  summary: string
  conversationId: string
  messageId: string
  currentNodeId: string
  formData: Record<string, unknown>
  resultData: Record<string, unknown>
  messages: WorkflowMessage[]
}

export type SessionListItem = {
  ID?: number
  id?: number
  tab?: string
  title?: string
  summary?: string
  UpdatedAt?: string
  updatedAt?: string
}

export type SendChatOptions = {
  tab: WorkflowTab
  query: string
  inputs: Record<string, unknown>
  onProgress?: LLMStreamOptions['onMessage']
}

export type ChatResult = {
  answerText: string
  structured: unknown
  conversationId: string
  messageId: string
}
