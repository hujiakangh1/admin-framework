import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'
import type { AxiosResponse } from 'axios'
import { fallbackPolicies, normalizePolicies, type UploadPolicies } from '@/utils/uploadPolicy'
import type {
  FilePageResult,
  FileRecord,
  FileSearch,
  UploadFileResult
} from '@/types/file'

type MessageResponse = ApiResponse<RecordPayload>

export const getFileList = (data: FileSearch): Promise<ApiResponse<FilePageResult>> =>
  request({ url: '/fileUploadAndDownload/getFileList', method: 'post', data })

export const deleteFile = (data: Pick<FileRecord, 'ID'>): Promise<MessageResponse> =>
  request({ url: '/fileUploadAndDownload/deleteFile', method: 'post', data })

export const editFileName = (data: FileRecord): Promise<MessageResponse> =>
  request({ url: '/fileUploadAndDownload/editFileName', method: 'post', data })

export const importURL = (data: FileRecord[]): Promise<MessageResponse> =>
  request({ url: '/fileUploadAndDownload/importURL', method: 'post', data })

export const uploadFile = (
  data: FormData | RecordPayload
): Promise<ApiResponse<UploadFileResult>> =>
  request({
    url: '/fileUploadAndDownload/upload', method: 'post', data,
    ...(data instanceof FormData ? {
      transformRequest: [(payload, headers) => {
        headers.delete('Content-Type')
        return payload
      }]
    } : {})
  })

export const getUploadPolicy = (token?: string): Promise<ApiResponse<{ policies: UploadPolicies }>> =>
  request({
    url: '/fileUploadAndDownload/policy', method: 'get', donNotShowLoading: true,
    ...(token ? { publicRequest: true, headers: { 'x-token': token } } : {})
  })

const fetchPolicies = async (token?: string): Promise<UploadPolicies> => {
  const response = await getUploadPolicy(token)
  if (response.code !== 0) throw new Error('上传策略暂不可用')
  return normalizePolicies(response.data.policies)
}

let policiesPromise: Promise<UploadPolicies> | undefined
export const loadUploadPolicies = (token?: string): Promise<UploadPolicies> => {
  if (token) return fetchPolicies(token).catch(() => fallbackPolicies)
  policiesPromise ??= fetchPolicies().catch(() => {
    policiesPromise = undefined
    return fallbackPolicies
  })
  return policiesPromise
}

export const commitFiles = (fileIds: number[]): Promise<MessageResponse> =>
  request({ url: '/fileUploadAndDownload/commit', method: 'post', data: { fileIds } })

export const releaseFiles = (fileIds: number[]): Promise<MessageResponse> =>
  request({ url: '/fileUploadAndDownload/release', method: 'post', data: { fileIds } })

export const downloadManagedFile = async (fileId: number, name: string, thumbnail = false): Promise<void> => {
  const response = await request<AxiosResponse<Blob>>({
    url: `/fileUploadAndDownload/download/${fileId}`,
    method: 'get', responseType: 'blob', params: thumbnail ? { thumbnail: 1 } : undefined
  })
  if (!(response.data instanceof Blob)) throw new Error('下载文件失败')
  if (response.data.type.includes('application/json')) {
    const error = JSON.parse(await response.data.text()) as { msg?: string }
    throw new Error(error.msg || '下载文件失败')
  }
  const url = URL.createObjectURL(response.data)
  const link = document.createElement('a')
  link.href = url
  link.download = name
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
