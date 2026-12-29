import { request } from '@/utils/request'
import type { ApiResponse } from '@/types/api'
import type {
  PageResult,
  PublicArticleSummary,
  PublicArticleDetail,
  PublicCaseSummary,
  PublicCaseDetail,
  PublicSiteProfile,
  PublicListParams,
  PublicGitHubProject,
  RecordVisitPayload
} from '@/types/blog'

const config = {
  method: 'get',
  publicRequest: true,
  donNotShowLoading: true,
  timeout: 15000
} as const
export const getPublicSiteProfile = () =>
  request<ApiResponse<PublicSiteProfile>>({
    ...config,
    url: '/public/site-profile'
  })
export const getPublicArticles = (params: PublicListParams = {}) =>
  request<ApiResponse<PageResult<PublicArticleSummary>>>({
    ...config,
    url: '/public/articles',
    params
  })
export const getPublicArticle = (slug: string) =>
  request<ApiResponse<PublicArticleDetail>>({
    ...config,
    url: `/public/articles/${encodeURIComponent(slug)}`
  })
export const getPublicCases = (params: PublicListParams = {}) =>
  request<ApiResponse<PageResult<PublicCaseSummary>>>({
    ...config,
    url: '/public/cases',
    params
  })
export const getPublicCase = (slug: string) =>
  request<ApiResponse<PublicCaseDetail>>({
    ...config,
    url: `/public/cases/${encodeURIComponent(slug)}`
  })
export const getPublicProjects = (params: PublicListParams = {}) =>
  request<ApiResponse<PageResult<PublicGitHubProject>>>({
    ...config,
    url: '/public/projects',
    params
  })
export const recordPublicVisit = (data: RecordVisitPayload) =>
  request<ApiResponse>({
    ...config,
    method: 'post',
    url: '/public/visits',
    data
  })
