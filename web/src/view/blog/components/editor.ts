import type {
  AdminArticle,
  AdminCaseStudy,
  ContactChannel,
  SaveArticlePayload,
  SaveCaseStudyPayload,
  SaveSiteProfilePayload
} from '@/types/blog'

export function articlePayload(
  value: Partial<AdminArticle> = {}
): SaveArticlePayload {
  return {
    title: value.title || '',
    slug: value.slug || '',
    summary: value.summary || '',
    contentMarkdown: value.contentMarkdown || '',
    coverImageUrl: value.coverImageUrl || '',
    seoDescription: value.seoDescription || '',
    featured: value.featured ?? false
  }
}
export function casePayload(
  value: Partial<AdminCaseStudy> = {}
): SaveCaseStudyPayload {
  return {
    title: value.title || '',
    slug: value.slug || '',
    scenario: value.scenario || '',
    resultSummary: value.resultSummary || '',
    painPoints: value.painPoints || '',
    solution: value.solution || '',
    technicalImplementation: value.technicalImplementation || '',
    resultMetrics: value.resultMetrics || '',
    technologyStack: [...(value.technologyStack || [])],
    coverImageUrl: value.coverImageUrl || '',
    featured: value.featured ?? false,
    sortOrder: value.sortOrder ?? 0
  }
}
export function profilePayload(): SaveSiteProfilePayload {
  return {
    brandName: '',
    roleDescription: '',
    heroTitle: '',
    heroSummary: '',
    avatarUrl: '',
    brandLogoUrl: '',
    capabilities: [],
    biography: '',
    professionalFocus: '',
    collaborationApproach: '',
    contactChannels: []
  }
}
export function missingArticleFields(value: SaveArticlePayload): string[] {
  return (['title', 'slug', 'summary', 'contentMarkdown'] as const).flatMap(
    (key, index) =>
      value[key].trim() ? [] : [['标题', 'Slug', '摘要', '正文'][index]]
  )
}
export function missingCaseFields(value: SaveCaseStudyPayload): string[] {
  return (
    [
      'title',
      'slug',
      'scenario',
      'painPoints',
      'solution',
      'resultMetrics'
    ] as const
  ).flatMap((key, index) =>
    value[key].trim()
      ? []
      : [
          ['标题', 'Slug', '行业/场景', '背景与痛点', '解决方案', '成果指标'][
            index
          ]
        ]
  )
}
export function publicChannels(channels: ContactChannel[]): ContactChannel[] {
  return channels.filter(
    (channel) =>
      channel.isPublic &&
      ['email', 'qrCode', 'externalLink'].includes(channel.kind)
  )
}
