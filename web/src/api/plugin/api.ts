import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'

type ShopPluginListResponse = ApiResponse<{
  list: RecordPayload[]
  total: number
  page: number
  pageSize: number
}>

export const getShopPluginList = (params: RecordPayload): Promise<ShopPluginListResponse> =>
  request({
    baseURL: 'plugin',
    url: '/shopPlugin/getShopPluginList',
    method: 'get',
    params
  })
