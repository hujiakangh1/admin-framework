import { request } from '@/utils/request'
import type { AxiosResponse } from 'axios'
import type { ApiResponse, RecordPayload } from '@/types/api'

type MessageResponse = ApiResponse<RecordPayload>

export interface SkillTool {
  key: string
  label: string
}

export interface SkillMeta {
  name: string
  description: string
  allowedTools: string
  context: string
  agent: string
}

export interface SkillDetail {
  tool: string
  skill: string
  meta: SkillMeta
  markdown: string
  scripts: string[] | null
  resources: string[] | null
  references: string[] | null
  templates: string[] | null
}

export type SkillTarget = { tool: string; skill: string }
export type SkillFileTarget = SkillTarget & { fileName: string }
export type SkillSaveRequest = SkillTarget & {
  meta: SkillMeta
  markdown: string
  syncTools?: string[]
}
type SkillFileContent = { content: string }
type SkillFileCreated = SkillFileContent & { fileName: string }

export const getSkillTools = (): Promise<ApiResponse<{ tools: SkillTool[] }>> =>
  request({ url: '/skills/getTools', method: 'get' })

export const getSkillList = (data: { tool: string }): Promise<ApiResponse<{ skills: string[] | null }>> =>
  request({ url: '/skills/getSkillList', method: 'post', data })

export const getSkillDetail = (data: SkillTarget): Promise<ApiResponse<{ detail: SkillDetail }>> =>
  request({ url: '/skills/getSkillDetail', method: 'post', data })

export const saveSkill = (data: SkillSaveRequest): Promise<MessageResponse> =>
  request({ url: '/skills/saveSkill', method: 'post', data })

export const deleteSkill = (data: SkillTarget): Promise<MessageResponse> =>
  request({ url: '/skills/deleteSkill', method: 'post', data })

export const createSkillScript = (data: SkillFileTarget & { scriptType: string }): Promise<ApiResponse<SkillFileCreated>> =>
  request({ url: '/skills/createScript', method: 'post', data })

export const getSkillScript = (data: SkillFileTarget): Promise<ApiResponse<SkillFileContent>> =>
  request({ url: '/skills/getScript', method: 'post', data })

export const saveSkillScript = (data: SkillFileTarget & SkillFileContent): Promise<MessageResponse> =>
  request({ url: '/skills/saveScript', method: 'post', data })

export const createSkillResource = (data: SkillFileTarget): Promise<ApiResponse<SkillFileCreated>> =>
  request({ url: '/skills/createResource', method: 'post', data })

export const getSkillResource = (data: SkillFileTarget): Promise<ApiResponse<SkillFileContent>> =>
  request({ url: '/skills/getResource', method: 'post', data })

export const saveSkillResource = (data: SkillFileTarget & SkillFileContent): Promise<MessageResponse> =>
  request({ url: '/skills/saveResource', method: 'post', data })

export const createSkillReference = (data: SkillFileTarget): Promise<ApiResponse<SkillFileCreated>> =>
  request({ url: '/skills/createReference', method: 'post', data })

export const getSkillReference = (data: SkillFileTarget): Promise<ApiResponse<SkillFileContent>> =>
  request({ url: '/skills/getReference', method: 'post', data })

export const saveSkillReference = (data: SkillFileTarget & SkillFileContent): Promise<MessageResponse> =>
  request({ url: '/skills/saveReference', method: 'post', data })

export const createSkillTemplate = (data: SkillFileTarget): Promise<ApiResponse<SkillFileCreated>> =>
  request({ url: '/skills/createTemplate', method: 'post', data })

export const getSkillTemplate = (data: SkillFileTarget): Promise<ApiResponse<SkillFileContent>> =>
  request({ url: '/skills/getTemplate', method: 'post', data })

export const saveSkillTemplate = (data: SkillFileTarget & SkillFileContent): Promise<MessageResponse> =>
  request({ url: '/skills/saveTemplate', method: 'post', data })

export const getGlobalConstraint = (
  data: { tool: string }
): Promise<ApiResponse<SkillFileContent & { exists: boolean }>> =>
  request({ url: '/skills/getGlobalConstraint', method: 'post', data })

export const saveGlobalConstraint = (data: { tool: string; content: string; syncTools: string[] }): Promise<MessageResponse> =>
  request({ url: '/skills/saveGlobalConstraint', method: 'post', data })

export const packageSkill = (data: SkillTarget): Promise<AxiosResponse<Blob>> =>
  request({ url: '/skills/packageSkill', method: 'post', data, responseType: 'blob' })

export const downloadOnlineSkill = (data: { tool: string; id: number; version: string }): Promise<MessageResponse> =>
  request({ url: '/skills/downloadOnlineSkill', method: 'post', data })
