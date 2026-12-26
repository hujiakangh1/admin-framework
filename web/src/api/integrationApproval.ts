import { request } from '@/utils/request'
import type { ApiResponse } from '@/types/api'
import type {
  ApprovalDefinition,
  ApprovalForm,
  ApprovalForms,
  ApprovalTrial,
  EnableApprovalForm,
  RecentApproval,
  SaveApprovalForm,
  TrialPayload
} from '@/types/integrationApproval'

const base = '/integration/approval'

export const getApprovalForms = () =>
  request<ApiResponse<ApprovalForms>>({
    url: `${base}/formList`,
    method: 'get'
  })

export const saveApprovalForm = (data: SaveApprovalForm) =>
  request<ApiResponse<ApprovalForm>>({
    url: `${base}/form`,
    method: 'post',
    data
  })

export const setApprovalFormEnabled = (data: EnableApprovalForm) =>
  request<ApiResponse<ApprovalForm>>({
    url: `${base}/form/enabled`,
    method: 'post',
    data
  })

export const getApprovalDefinition = (approvalCode: string) =>
  request<ApiResponse<ApprovalDefinition>>({
    url: `${base}/definition`,
    method: 'get',
    params: { approvalCode }
  })

export const getRecentApprovals = (approvalCode: string) =>
  request<ApiResponse<RecentApproval[]>>({
    url: `${base}/recent`,
    method: 'get',
    params: { approvalCode }
  })

export const runApprovalTrial = (data: TrialPayload) =>
  request<ApiResponse<ApprovalTrial>>({
    url: `${base}/trial`,
    method: 'post',
    data
  })
