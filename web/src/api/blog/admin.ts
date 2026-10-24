import { request } from '@/utils/request'
import type { ApiResponse } from '@/types/api'
import type {
  AdminArticle,
  AdminArticlePageResult,
  AdminCaseStudy,
  AdminCaseStudyPageResult,
  AdminListParams,
  AdminSiteProfile,
  PublishPayload,
  SaveArticlePayload,
  SaveCaseStudyPayload,
  SaveSiteProfilePayload
} from '@/types/blog'

type MessageResponse = ApiResponse<null>

export const getAdminArticles = (
  params: AdminListParams
): Promise<ApiResponse<AdminArticlePageResult>> =>
  request({ url: '/blog/articles', method: 'get', params })

export const createAdminArticle = (
  data: SaveArticlePayload
): Promise<ApiResponse<AdminArticle>> =>
  request({ url: '/blog/articles', method: 'post', data })

export const getAdminArticle = (id: number): Promise<ApiResponse<AdminArticle>> =>
  request({ url: `/blog/articles/${id}`, method: 'get' })

export const updateAdminArticle = (
  id: number,
  data: SaveArticlePayload
): Promise<ApiResponse<AdminArticle>> =>
  request({ url: `/blog/articles/${id}`, method: 'put', data })

export const deleteAdminArticle = (id: number): Promise<MessageResponse> =>
  request({ url: `/blog/articles/${id}`, method: 'delete' })

export const publishAdminArticle = (
  id: number,
  data?: PublishPayload
): Promise<MessageResponse> =>
  request({ url: `/blog/articles/${id}/publish`, method: 'post', data })

export const offlineAdminArticle = (id: number): Promise<MessageResponse> =>
  request({ url: `/blog/articles/${id}/offline`, method: 'post' })

export const getAdminCases = (
  params: AdminListParams
): Promise<ApiResponse<AdminCaseStudyPageResult>> =>
  request({ url: '/blog/cases', method: 'get', params })

export const createAdminCase = (
  data: SaveCaseStudyPayload
): Promise<ApiResponse<AdminCaseStudy>> =>
  request({ url: '/blog/cases', method: 'post', data })

export const getAdminCase = (id: number): Promise<ApiResponse<AdminCaseStudy>> =>
  request({ url: `/blog/cases/${id}`, method: 'get' })

export const updateAdminCase = (
  id: number,
  data: SaveCaseStudyPayload
): Promise<ApiResponse<AdminCaseStudy>> =>
  request({ url: `/blog/cases/${id}`, method: 'put', data })

export const deleteAdminCase = (id: number): Promise<MessageResponse> =>
  request({ url: `/blog/cases/${id}`, method: 'delete' })

export const publishAdminCase = (
  id: number,
  data?: PublishPayload
): Promise<MessageResponse> =>
  request({ url: `/blog/cases/${id}/publish`, method: 'post', data })

export const offlineAdminCase = (id: number): Promise<MessageResponse> =>
  request({ url: `/blog/cases/${id}/offline`, method: 'post' })

export const getAdminSiteProfile = (): Promise<ApiResponse<AdminSiteProfile>> =>
  request({ url: '/blog/site-profile', method: 'get' })

export const saveAdminSiteProfile = (
  data: SaveSiteProfilePayload
): Promise<ApiResponse<AdminSiteProfile>> =>
  request({ url: '/blog/site-profile', method: 'put', data })
