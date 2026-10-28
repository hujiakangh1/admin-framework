import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'

// 分类列表
export const getCategoryList = (): Promise<ApiResponse<RecordPayload[]>> =>
  request({ url: '/attachmentCategory/getCategoryList', method: 'get' })

// 添加/编辑分类
export const addCategory = (data: RecordPayload): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/attachmentCategory/addCategory', method: 'post', data })

// 删除分类
export const deleteCategory = (data: RecordPayload): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/attachmentCategory/deleteCategory', method: 'post', data })
