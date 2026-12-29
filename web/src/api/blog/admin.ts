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
  AdminListParams,
  AdminGitHubProject,
  AdminProjectListResult,
  SaveGitHubProjectPayload,
  AdminVisit,
  VisitListParams,
  VisitSummary,
  VisitorLink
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

// Existing integrations may continue using the master API export names.
export const createAdminArticle = createArticle
export const updateAdminArticle = updateArticle
export const deleteAdminArticle = deleteArticle
export const publishAdminArticle = publishArticle
export const offlineAdminArticle = offlineArticle
export const createAdminCase = createCase
export const updateAdminCase = updateCase
export const deleteAdminCase = deleteCase
export const publishAdminCase = publishCase
export const offlineAdminCase = offlineCase
export const saveAdminSiteProfile = updateSiteProfile
export const getAdminProjects = (params: AdminListParams = {}) =>
  request<ApiResponse<AdminProjectListResult>>({
    url: '/blog/projects',
    method: 'get',
    params
  })
export const getAdminProject = (id: number) =>
  request<ApiResponse<AdminGitHubProject>>({
    url: `/blog/projects/${id}`,
    method: 'get'
  })
export const createProject = (data: SaveGitHubProjectPayload) =>
  request<ApiResponse<AdminGitHubProject>>({
    url: '/blog/projects',
    method: 'post',
    data
  })
export const updateProject = (id: number, data: SaveGitHubProjectPayload) =>
  request<ApiResponse<AdminGitHubProject>>({
    url: `/blog/projects/${id}`,
    method: 'put',
    data
  })
export const deleteProject = (id: number) =>
  request<ApiResponse>({ url: `/blog/projects/${id}`, method: 'delete' })
export const syncProject = (id: number) =>
  request<ApiResponse<AdminGitHubProject>>({
    url: `/blog/projects/${id}/sync`,
    method: 'post'
  })
export const syncAllProjects = () =>
  request<ApiResponse<{ started: boolean }>>({
    url: '/blog/projects/sync',
    method: 'post'
  })
export const getVisits = (params: VisitListParams = {}) =>
  request<ApiResponse<PageResult<AdminVisit>>>({
    url: '/blog/visits',
    method: 'get',
    params
  })
export const getVisitSummary = () =>
  request<ApiResponse<VisitSummary>>({
    url: '/blog/visits/summary',
    method: 'get'
  })
export const getVisitorLinks = () =>
  request<ApiResponse<{ list: VisitorLink[] }>>({
    url: '/blog/visitor-links',
    method: 'get'
  })
export const createVisitorLink = (name: string) =>
  request<ApiResponse<VisitorLink>>({
    url: '/blog/visitor-links',
    method: 'post',
    data: { name }
  })
export const renameVisitorLink = (id: number, name: string) =>
  request<ApiResponse<VisitorLink>>({
    url: `/blog/visitor-links/${id}`,
    method: 'put',
    data: { name }
  })
export const deleteVisitorLink = (id: number) =>
  request<ApiResponse>({ url: `/blog/visitor-links/${id}`, method: 'delete' })
