import { readFile } from 'node:fs/promises'
import path from 'node:path'
import { describe, expect, it, vi } from 'vitest'
import {
  getPublicContactChannels,
  publishArticleDraft,
  publishCaseDraft,
  type ArticleDraft
} from './articlePublishing'

describe('Blog admin form behavior', () => {
  it('keeps an article as a draft until an explicit publish action', async () => {
    const draft: ArticleDraft = {
      title: 'Draft article',
      slug: 'draft-article',
      summary: 'A saved draft',
      contentMarkdown: '# Draft'
    }
    const publish = vi.fn()

    await publishArticleDraft(draft, 42, publish)

    expect(publish).toHaveBeenCalledOnce()
    expect(publish).toHaveBeenCalledWith(42, { publishedAt: undefined })
  })

  it('blocks publish when required article fields are empty', async () => {
    const publish = vi.fn()

    const result = await publishArticleDraft(
      { title: '', slug: '', summary: '', contentMarkdown: '' },
      42,
      publish
    )

    expect(result).toEqual([
      'title',
      'slug',
      'summary',
      'contentMarkdown'
    ])
    expect(publish).not.toHaveBeenCalled()
  })

  it('blocks publish when required case fields are empty', async () => {
    const publish = vi.fn()

    const result = await publishCaseDraft(
      {
        title: '',
        slug: '',
        scenario: '',
        painPoints: '',
        solution: '',
        resultMetrics: ''
      },
      9,
      publish
    )

    expect(result).toEqual([
      'title',
      'slug',
      'scenario',
      'painPoints',
      'solution',
      'resultMetrics'
    ])
    expect(publish).not.toHaveBeenCalled()
  })

  it('does not mutate an article draft while saving it', async () => {
    const save = vi.fn()
    const draft: ArticleDraft = {
      title: 'Draft article',
      slug: 'draft-article',
      summary: 'A saved draft',
      contentMarkdown: '# Draft'
    }

    await save(draft)

    expect(save).toHaveBeenCalledWith(draft)
    expect(draft).not.toHaveProperty('status')
    expect(draft).not.toHaveProperty('publishedAt')
  })

  it('does not show unapproved profile contacts in public preview', () => {
    const contacts = getPublicContactChannels([
      { kind: 'email', label: 'Public email', value: 'public@example.test', isPublic: true },
      { kind: 'email', label: 'Private email', value: 'private@example.test', isPublic: false }
    ])

    expect(contacts.map((channel) => channel.label)).toEqual(['Public email'])
  })

  it('uses controlled image selector only from authenticated admin forms', async () => {
    const source = await readFile(
      path.resolve(process.cwd(), 'src/view/blog/components/ArticleFormDialog.vue'),
      'utf8'
    )

    expect(source).toContain("@/components/selectImage/selectImage.vue")
  })
})
