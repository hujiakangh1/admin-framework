import { describe, expect, it } from 'vitest'
import {
  articlePayload,
  casePayload,
  missingArticleFields,
  missingCaseFields,
  publicChannels
} from './editor'

describe('editor payload and publishing rules', () => {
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
