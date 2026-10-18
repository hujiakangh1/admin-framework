import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'

type MessageResponse = ApiResponse<RecordPayload>
type CustomerListResponse = ApiResponse<{
  list: RecordPayload[]
  total: number
  page: number
  pageSize: number
}>

// 创建客户
export const createExaCustomer = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/customer/customer', method: 'post', data })

// 更新客户信息
export const updateExaCustomer = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/customer/customer', method: 'put', data })

// 删除客户
export const deleteExaCustomer = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/customer/customer', method: 'delete', data })

// 获取单一客户信息
export const getExaCustomer = (params: RecordPayload): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/customer/customer', method: 'get', params })

// 获取权限客户列表
export const getExaCustomerList = (params: RecordPayload): Promise<CustomerListResponse> =>
  request({ url: '/customer/customerList', method: 'get', params })
