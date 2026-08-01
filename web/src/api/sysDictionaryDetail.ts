import { request } from '@/utils/request'
import type { ApiResponse, PageInfo, RecordPayload } from '@/types/api'
import type { SysDictionaryDetail } from '@/types/dictionary'

type MessageResponse = ApiResponse<RecordPayload>
type DictionaryDetailListResponse = ApiResponse<{
  list: SysDictionaryDetail[]
  total: number
  page: number
  pageSize: number
}>

export const createSysDictionaryDetail = (
  data: SysDictionaryDetail
): Promise<MessageResponse> =>
  request({ url: '/sysDictionaryDetail/createSysDictionaryDetail', method: 'post', data })

export const deleteSysDictionaryDetail = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/sysDictionaryDetail/deleteSysDictionaryDetail', method: 'delete', data })

export const updateSysDictionaryDetail = (
  data: SysDictionaryDetail
): Promise<MessageResponse> =>
  request({ url: '/sysDictionaryDetail/updateSysDictionaryDetail', method: 'put', data })

export const findSysDictionaryDetail = (
  params: RecordPayload
): Promise<ApiResponse<{ reSysDictionaryDetail: SysDictionaryDetail }>> =>
  request({ url: '/sysDictionaryDetail/findSysDictionaryDetail', method: 'get', params })

export const getSysDictionaryDetailList = (
  params: PageInfo & RecordPayload
): Promise<DictionaryDetailListResponse> =>
  request({ url: '/sysDictionaryDetail/getSysDictionaryDetailList', method: 'get', params })

export const getDictionaryTreeList = (
  params: RecordPayload
): Promise<ApiResponse<SysDictionaryDetail[]>> =>
  request({ url: '/sysDictionaryDetail/getDictionaryTreeList', method: 'get', params })

export const getDictionaryTreeListByType = (
  params: RecordPayload
): Promise<ApiResponse<SysDictionaryDetail[]>> =>
  request({ url: '/sysDictionaryDetail/getDictionaryTreeListByType', method: 'get', params })

export const getDictionaryDetailsByParent = (
  params: RecordPayload
): Promise<ApiResponse<SysDictionaryDetail[]>> =>
  request({ url: '/sysDictionaryDetail/getDictionaryDetailsByParent', method: 'get', params })

export const getDictionaryPath = (
  params: RecordPayload
): Promise<ApiResponse<SysDictionaryDetail[]>> =>
  request({ url: '/sysDictionaryDetail/getDictionaryPath', method: 'get', params })
