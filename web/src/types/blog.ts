import type { PageResult } from './user'

export type PublicationStatus = 'draft' | 'published'

export interface ContactChannel {
  kind: 'email' | 'qrCode' | 'externalLink'
  label: string
  value: string
  isPublic: boolean
}

export interface PublicArticleSummary {
  title: string
  slug: string
  summary: string
  coverImageUrl: string
  publishedAt: string
  featured: boolean
}

export interface PublicArticleDetail extends PublicArticleSummary {
  contentMarkdown: string
  seoDescription: string
}

export interface PublicCaseSummary {
  title: string
  slug: string
  scenario: string
  resultSummary: string
  coverImageUrl: string
  featured: boolean
}

export interface PublicCaseDetail extends PublicCaseSummary {
  painPoints: string
  solution: string
  technicalImplementation: string
  resultMetrics: string
  technologyStack: string[]
  publishedAt: string
}

export interface PublicSiteProfile {
  brandName: string
  roleDescription: string
  heroTitle: string
  heroSummary: string
  avatarUrl: string
  brandLogoUrl: string
  capabilities: string[]
  biography: string
  professionalFocus: string
  collaborationApproach: string
  contactChannels: ContactChannel[]
}

export interface AdminArticle extends PublicArticleDetail {
  id: number
  status: PublicationStatus
  createdAt: string
  updatedAt: string
}

export interface AdminCaseStudy extends PublicCaseDetail {
  id: number
  status: PublicationStatus
  sortOrder: number
  createdAt: string
  updatedAt: string
}

export interface AdminSiteProfile extends PublicSiteProfile {
  id: 1
  createdAt: string
  updatedAt: string
}

export interface PublicListParams {
  page: number
  pageSize: number
  featured?: boolean
}

export interface AdminListParams {
  page: number
  pageSize: number
  status?: PublicationStatus
}

export interface SaveArticlePayload {
  title: string
  slug: string
  summary: string
  contentMarkdown: string
  coverImageUrl: string
  seoDescription: string
  featured: boolean
}

export interface SaveCaseStudyPayload {
  title: string
  slug: string
  scenario: string
  resultSummary: string
  painPoints: string
  solution: string
  technicalImplementation: string
  resultMetrics: string
  technologyStack: string[]
  coverImageUrl: string
  sortOrder: number
  featured: boolean
}

export interface SaveSiteProfilePayload {
  brandName: string
  roleDescription: string
  heroTitle: string
  heroSummary: string
  avatarUrl: string
  brandLogoUrl: string
  capabilities: string[]
  biography: string
  professionalFocus: string
  collaborationApproach: string
  contactChannels: ContactChannel[]
}

export interface PublishPayload {
  publishedAt?: string
}

export type ArticlePageResult = PageResult<PublicArticleSummary>
export type CasePageResult = PageResult<PublicCaseSummary>
export type AdminArticlePageResult = PageResult<AdminArticle>
export type AdminCaseStudyPageResult = PageResult<AdminCaseStudy>
