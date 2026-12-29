import { fetchExcel } from '@/utils/excelDownload'
import { request } from '@/utils/request'
import type { ApiResponse } from '@/types/api'
import type {
  RdAdjustment,
  RdAdjustmentInput,
  RdMember,
  RdMonth,
  RdPerson,
  RdPersonWeek,
  RdPhaseInput,
  RdProject,
  RdProjectDetail,
  RdProjectInput,
  RdReviewInput,
  RdReviewItem
} from '@/types/rdProject'

const get = <T>(url: string, params?: Record<string, unknown>) =>
  request<ApiResponse<T>>({ url: `/rd${url}`, method: 'get', params })
const send = <T = unknown>(
  method: 'post' | 'put',
  url: string,
  data: unknown
) => request<ApiResponse<T>>({ url: `/rd${url}`, method, data })

export const getRdProjects = () => get<RdProject[]>('/project/list')
export const getRdProject = (id: number) =>
  get<RdProjectDetail>('/project/detail', { id })
export const createRdProject = (data: RdProjectInput) =>
  send<number>('post', '/project', data)
export const updateRdProject = (data: RdProjectInput) =>
  send('put', '/project', data)
export const saveRdMembers = (data: {
  projectId: number
  members: RdMember[]
  approvalNo: string
  reason: string
}) => send('put', '/project/members', data)
export const setRdPhase = (
  kind: 'status' | 'stage' | 'treatment',
  data: RdPhaseInput
) => send('post', `/project/${kind}`, data)

export const getRdPeople = () => get<RdPerson[]>('/person/list')
export const saveRdPeople = (people: RdPerson[]) =>
  send('post', '/person', { people })
export const getRdBenefits = () => get<string[]>('/benefit')
export const saveRdBenefits = (departments: string[]) =>
  send('put', '/benefit', { departments })

export const getRdProgress = (monday: string) =>
  get<RdPersonWeek[]>('/timesheet/progress', { monday })
export const getRdReviews = (status: string) =>
  get<RdReviewItem[]>('/timesheet/reviewList', { status })
export const reviewRdTimesheets = (data: RdReviewInput) =>
  send('post', '/timesheet/review', data)
export const getRdMonth = (month: string) =>
  get<RdMonth>('/timesheet/month', { month })
export const lockRdMonth = (month: string) =>
  send('post', '/timesheet/lock', { month })
export const getRdAdjustments = (month: string) =>
  get<RdAdjustment[]>('/timesheet/adjustments', { month })
export const addRdAdjustment = (data: RdAdjustmentInput) =>
  send('post', '/timesheet/adjustment', data)

export const exportRdMonth = (month: string) =>
  fetchExcel('/rd/timesheet/export', { month })
