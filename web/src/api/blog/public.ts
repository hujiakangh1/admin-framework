import { request } from '@/utils/request'
import type { ApiResponse } from '@/types/api'
import type {
  ArticlePageResult,
  CasePageResult,
  PublicArticleDetail,
  PublicCaseDetail,
  PublicListParams,
  PublicSiteProfile
} from '@/types/blog'

export const getPublicSiteProfile = (): Promise<ApiResponse<PublicSiteProfile>> =>
  request({ url: '/public/site-profile', method: 'get' })

export const getPublicArticles = (
  params: PublicListParams
): Promise<ApiResponse<ArticlePageResult>> =>
  request({ url: '/public/articles', method: 'get', params })

export const getPublicArticle = (
  slug: string
): Promise<ApiResponse<PublicArticleDetail>> =>
  request({
    url: `/public/articles/${encodeURIComponent(slug)}`,
    method: 'get'
  })

export const getPublicCases = (
  params: PublicListParams
): Promise<ApiResponse<CasePageResult>> =>
  request({ url: '/public/cases', method: 'get', params })

export const getPublicCase = (slug: string): Promise<ApiResponse<PublicCaseDetail>> =>
  request({
    url: `/public/cases/${encodeURIComponent(slug)}`,
    method: 'get'
  })
