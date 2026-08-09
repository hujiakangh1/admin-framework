import { request } from '@/utils/request'
import type { ApiResponse, PageInfo, RecordPayload } from '@/types/api'
import type { SysDictionary } from '@/types/dictionary'

type MessageResponse = ApiResponse<RecordPayload>
type DictionaryListResponse = ApiResponse<{
  list: SysDictionary[]
  total: number
  page: number
  pageSize: number
}>

export const createSysDictionary = (data: SysDictionary): Promise<MessageResponse> =>
  request({ url: '/sysDictionary/createSysDictionary', method: 'post', data })

export const deleteSysDictionary = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/sysDictionary/deleteSysDictionary', method: 'delete', data })

export const updateSysDictionary = (data: SysDictionary): Promise<MessageResponse> =>
  request({ url: '/sysDictionary/updateSysDictionary', method: 'put', data })

export const findSysDictionary = (
  params: RecordPayload
): Promise<ApiResponse<{ resysDictionary: SysDictionary }>> =>
  request({ url: '/sysDictionary/findSysDictionary', method: 'get', params })

export const getSysDictionaryList = (params: PageInfo & RecordPayload): Promise<DictionaryListResponse> =>
  request({ url: '/sysDictionary/getSysDictionaryList', method: 'get', params })

export const exportSysDictionary = (params: RecordPayload): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/sysDictionary/exportSysDictionary', method: 'get', params })

export const importSysDictionary = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/sysDictionary/importSysDictionary', method: 'post', data })
