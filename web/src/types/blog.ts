export type PublicationStatus = 'draft' | 'published'
export interface PageResult<T> {
  list: T[]
  total: number
  page: number
  pageSize: number
}
export interface PublicArticleSummary {
  title: string
  slug: string
  summary: string
  coverImageUrl: string
  publishedAt: string | null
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
  myRole: string
  coverImageUrl: string
  featured: boolean
}
export interface PublicCaseDetail extends PublicCaseSummary {
  painPoints: string
  solution: string
  technicalImplementation: string
  resultMetrics: string
  technologyStack: string[]
  publishedAt: string | null
}
export interface ContactChannel {
  kind: 'email' | 'qrCode' | 'externalLink'
  label: string
  value: string
  isPublic: boolean
}
export interface PublicCertification {
  name: string
  issuer: string
  certificateNumber: string
  issuedOn: string
  expiresOn: string
  imageUrl: string
  verificationUrl: string
  sortOrder: number
  featured: boolean
}
export interface Certification extends PublicCertification {
  isPublic: boolean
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
  certifications: PublicCertification[]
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
export interface AdminSiteProfile
  extends Omit<PublicSiteProfile, 'certifications'> {
  certifications: Certification[]
  id: 1
  createdAt: string
  updatedAt: string
}
export type SaveArticlePayload = Omit<PublicArticleDetail, 'publishedAt'>
export type SaveCaseStudyPayload = Omit<PublicCaseDetail, 'publishedAt'> & {
  sortOrder: number
}
export type SaveSiteProfilePayload = Omit<
  PublicSiteProfile,
  'certifications'
> & {
  certifications: Certification[]
}
export interface PublishPayload {
  publishedAt?: string
}
export interface PublicListParams {
  page?: number
  pageSize?: number
  featured?: boolean
}
export interface AdminListParams {
  page?: number
  pageSize?: number
  status?: PublicationStatus | ''
}

// Retain the existing API contract names for consumers already on master.
export type ArticlePageResult = PageResult<PublicArticleSummary>
export type CasePageResult = PageResult<PublicCaseSummary>
export type AdminArticlePageResult = PageResult<AdminArticle>
export type AdminCaseStudyPageResult = PageResult<AdminCaseStudy>

export type RepoPlatform = 'github' | 'gitee'
export interface PublicGitHubProject {
  platform: RepoPlatform
  owner: string
  name: string
  url: string
  description: string
  language: string
  stars: number
  forks: number
  topics: string[]
  homepageUrl: string
  archived: boolean
  pushedAt: string | null
  featured: boolean
}
export type GitHubSyncStatus = 'pending' | 'ok' | 'not_found' | 'failed'
export interface AdminGitHubProject extends PublicGitHubProject {
  id: number
  repositoryUrl: string
  customDescription: string
  githubDescription: string
  sortOrder: number
  isPublic: boolean
  syncStatus: GitHubSyncStatus
  syncError: string
  syncedAt: string | null
  lastAttemptAt: string | null
  createdAt: string
  updatedAt: string
}
export type AdminProjectListResult = PageResult<AdminGitHubProject> & {
  syncAllRunning: boolean
}
export interface SaveGitHubProjectPayload {
  repositoryUrl: string
  customDescription: string
  sortOrder: number
  isPublic: boolean
  featured: boolean
}

export interface RecordVisitPayload {
  visitorId: string
  path: string
  referrer: string
  ref: string
}
export interface VisitPage {
  path: string
  title: string
  viewedAt: string
}
export interface AdminVisit {
  id: number
  startedAt: string
  lastSeenAt: string
  source: string
  linkId: number
  linkName: string
  region: string
  ip: string
  device: string
  browser: string
  pages: VisitPage[]
}
export interface VisitListParams {
  page?: number
  pageSize?: number
  linkId?: number
}
export interface VisitCount {
  visitors: number
  views: number
}
export interface PopularPage {
  path: string
  title: string
  views: number
}
export interface VisitSummary {
  today: VisitCount
  last7Days: VisitCount
  last30Days: VisitCount
  popular: PopularPage[]
}
export interface VisitorLink {
  id: number
  name: string
  code: string
  visits: number
  lastVisitAt: string | null
  createdAt: string
}
