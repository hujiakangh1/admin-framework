import { request } from '@/utils/request'
import type { ApiResponse } from '@/types/api'
import type {
  PageResult,
  AdminArticle,
  AdminCaseStudy,
  AdminSiteProfile,
  SaveArticlePayload,
  SaveCaseStudyPayload,
  SaveSiteProfilePayload,
  PublishPayload,
  AdminListParams
} from '@/types/blog'

export const getAdminArticles = (params: AdminListParams = {}) =>
  request<ApiResponse<PageResult<AdminArticle>>>({
    url: '/blog/articles',
    method: 'get',
    params
  })
export const getAdminArticle = (id: number) =>
  request<ApiResponse<AdminArticle>>({
    url: `/blog/articles/${id}`,
    method: 'get'
  })
export const createArticle = (data: SaveArticlePayload) =>
  request<ApiResponse<AdminArticle>>({
    url: '/blog/articles',
    method: 'post',
    data
  })
export const updateArticle = (id: number, data: SaveArticlePayload) =>
  request<ApiResponse<AdminArticle>>({
    url: `/blog/articles/${id}`,
    method: 'put',
    data
  })
export const deleteArticle = (id: number) =>
  request<ApiResponse>({ url: `/blog/articles/${id}`, method: 'delete' })
export const publishArticle = (id: number, data: PublishPayload = {}) =>
  request<ApiResponse>({
    url: `/blog/articles/${id}/publish`,
    method: 'post',
    data
  })
export const offlineArticle = (id: number) =>
  request<ApiResponse>({ url: `/blog/articles/${id}/offline`, method: 'post' })
export const getAdminCases = (params: AdminListParams = {}) =>
  request<ApiResponse<PageResult<AdminCaseStudy>>>({
    url: '/blog/cases',
    method: 'get',
    params
  })
export const getAdminCase = (id: number) =>
  request<ApiResponse<AdminCaseStudy>>({
    url: `/blog/cases/${id}`,
    method: 'get'
  })
export const createCase = (data: SaveCaseStudyPayload) =>
  request<ApiResponse<AdminCaseStudy>>({
    url: '/blog/cases',
    method: 'post',
    data
  })
export const updateCase = (id: number, data: SaveCaseStudyPayload) =>
  request<ApiResponse<AdminCaseStudy>>({
    url: `/blog/cases/${id}`,
    method: 'put',
    data
  })
export const deleteCase = (id: number) =>
  request<ApiResponse>({ url: `/blog/cases/${id}`, method: 'delete' })
export const publishCase = (id: number, data: PublishPayload = {}) =>
  request<ApiResponse>({
    url: `/blog/cases/${id}/publish`,
    method: 'post',
    data
  })
export const offlineCase = (id: number) =>
  request<ApiResponse>({ url: `/blog/cases/${id}/offline`, method: 'post' })
export const getAdminSiteProfile = () =>
  request<ApiResponse<AdminSiteProfile>>({
    url: '/blog/site-profile',
    method: 'get'
  })
export const updateSiteProfile = (data: SaveSiteProfilePayload) =>
  request<ApiResponse<AdminSiteProfile>>({
    url: '/blog/site-profile',
    method: 'put',
    data
  })
