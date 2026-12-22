import type {
  AdminArticle,
  AdminCaseStudy,
  AdminSiteProfile,
  Certification,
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
    myRole: value.myRole || '',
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
export function certificationPayload(
  value: Partial<Certification> = {}
): Certification {
  return {
    name: value.name || '',
    issuer: value.issuer || '',
    certificateNumber: value.certificateNumber || '',
    issuedOn: value.issuedOn || '',
    expiresOn: value.expiresOn || '',
    imageUrl: value.imageUrl || '',
    verificationUrl: value.verificationUrl || '',
    sortOrder: value.sortOrder ?? 0,
    isPublic: value.isPublic ?? false,
    featured: value.featured ?? false
  }
}
export function profilePayload(
  value: Partial<AdminSiteProfile> = {}
): SaveSiteProfilePayload {
  return {
    brandName: value.brandName || '',
    roleDescription: value.roleDescription || '',
    heroTitle: value.heroTitle || '',
    heroSummary: value.heroSummary || '',
    avatarUrl: value.avatarUrl || '',
    brandLogoUrl: value.brandLogoUrl || '',
    capabilities: [...(value.capabilities || [])],
    biography: value.biography || '',
    professionalFocus: value.professionalFocus || '',
    collaborationApproach: value.collaborationApproach || '',
    contactChannels: (value.contactChannels || []).map((item) => ({ ...item })),
    certifications: (value.certifications || []).map(certificationPayload)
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
