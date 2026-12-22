import { describe, expect, it } from 'vitest'
import {
  articlePayload,
  casePayload,
  missingArticleFields,
  missingCaseFields,
  publicChannels,
  profilePayload,
  certificationPayload
} from './editor'

describe('editor payload and publishing rules', () => {
  it('defaults certifications to private and clones saved profile data', () => {
    const item = certificationPayload({ name: '金蝶云星空财务中级实施认证' })
    expect(item.isPublic).toBe(false)
    expect(item.featured).toBe(false)
    const value = {
      certifications: [item],
      capabilities: ['ERP'],
      contactChannels: []
    }
    const result = profilePayload(value)
    result.certifications[0].name = 'edited'
    result.capabilities.push('another')
    expect(value.certifications[0].name).toBe('金蝶云星空财务中级实施认证')
    expect(value.capabilities).toEqual(['ERP'])
    expect(profilePayload().certifications).toEqual([])
  })
  it('keeps the certificate number and defaults it to empty', () => {
    expect(certificationPayload().certificateNumber).toBe('')
    expect(
      certificationPayload({ certificateNumber: 'CERT-2026-000001' })
        .certificateNumber
    ).toBe('CERT-2026-000001')
    expect(
      profilePayload({
        certifications: [
          certificationPayload({ certificateNumber: 'CERT-2026-000001' })
        ]
      }).certifications[0].certificateNumber
    ).toBe('CERT-2026-000001')
  })
  it('save never sends a publication state and strips server-controlled fields', () => {
    const draft = articlePayload({
      id: 1,
      title: 'Title',
      slug: 'hello-world',
      summary: 'Summary',
      contentMarkdown: '# Body',
      status: 'published'
    })
    expect(draft).toEqual({
      title: 'Title',
      slug: 'hello-world',
      summary: 'Summary',
      contentMarkdown: '# Body',
      coverImageUrl: '',
      seoDescription: '',
      featured: false
    })
    expect(missingArticleFields(draft)).toEqual([])
  })
  it('blocks incomplete content before publication', () => {
    expect(missingArticleFields(articlePayload())).toEqual([
      '标题',
      'Slug',
      '摘要',
      '正文'
    ])
    expect(missingCaseFields(casePayload())).toEqual([
      '标题',
      'Slug',
      '行业/场景',
      '背景与痛点',
      '解决方案',
      '成果指标'
    ])
  })
  it('keeps the optional case role so saving the sort order cannot clear it', () => {
    expect(casePayload({ myRole: '接口联调', sortOrder: 3 }).myRole).toBe(
      '接口联调'
    )
    expect(casePayload().myRole).toBe('')
    expect(missingCaseFields(casePayload())).not.toContain('我的角色')
  })
  it('previews only explicitly public supported contact channels', () => {
    expect(
      publicChannels([
        {
          kind: 'email',
          label: '公开',
          value: 'public@example.test',
          isPublic: true
        },
        {
          kind: 'email',
          label: '私密',
          value: 'private@example.test',
          isPublic: false
        }
      ])
    ).toEqual([
      {
        kind: 'email',
        label: '公开',
        value: 'public@example.test',
        isPublic: true
      }
    ])
  })
})
