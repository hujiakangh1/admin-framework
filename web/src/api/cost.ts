import { fetchExcel } from '@/utils/excelDownload'
import { request } from '@/utils/request'
import type { ApiResponse } from '@/types/api'
import type {
  CostDetail,
  CostLimits,
  CostMonth,
  CostNoteInput
} from '@/types/cost'

const get = <T>(url: string, params?: Record<string, unknown>) =>
  request<ApiResponse<T>>({ url: `/cost${url}`, method: 'get', params })
const send = (method: 'post' | 'put', url: string, data: unknown) =>
  request<ApiResponse>({ url: `/cost${url}`, method, data })

export const getCostMonth = (month: string) =>
  get<CostMonth>('/month', { month })
export const getCostProduct = (id: number) =>
  get<CostDetail>('/product', { id })
export const getCostLimits = () => get<CostLimits>('/limits')
export const saveCostLimits = (data: CostLimits) => send('put', '/limits', data)
export const saveCostNote = (data: CostNoteInput) => send('post', '/note', data)
export const closeCostMonth = (month: string) =>
  send('post', '/close', { month })
export const reopenCostMonth = (month: string, reason: string) =>
  send('post', '/reopen', { month, reason })

// The page shows what is wrong with a file, one problem in each line.
export function importCost(month: string, file: File) {
  const data = new FormData()
  data.append('month', month)
  data.append('file', file)
  return request<ApiResponse>({
    url: '/cost/import',
    method: 'post',
    data,
    silentError: true,
    transformRequest: [
      (payload, headers) => {
        headers.delete('Content-Type') // the browser adds the boundary
        return payload
      }
    ]
  })
}

export const getCostTemplate = (month: string) =>
  fetchExcel('/cost/template', { month })
export const exportCost = (month: string) =>
  fetchExcel('/cost/export', { month })
