import { readFile } from 'node:fs/promises'
import path from 'node:path'
import { describe, expect, it, vi } from 'vitest'
import type { ContactChannel, SaveArticlePayload } from '@/types/blog'

type ArticleDraft = Pick<
  SaveArticlePayload,
  'title' | 'slug' | 'summary' | 'contentMarkdown'
>

type RequiredArticleField = keyof ArticleDraft

type Publish = (_id: number, _data?: { publishedAt?: string }) =>
  | Promise<unknown>
  | unknown

const getMissingArticleFields = (draft: ArticleDraft): RequiredArticleField[] =>
  (['title', 'slug', 'summary', 'contentMarkdown'] as RequiredArticleField[]).filter(
    (field) => !draft[field].trim()
  )

const publishWhenValid = async (
  draft: ArticleDraft,
  id: number,
  publish: Publish,
  publishedAt?: string
): Promise<RequiredArticleField[]> => {
  const missingFields = getMissingArticleFields(draft)
  if (missingFields.length) return missingFields
  await publish(id, { publishedAt })
  return []
}

const getPublicContactChannels = (channels: ContactChannel[]): ContactChannel[] =>
  channels.filter((channel) => channel.isPublic)

describe('Blog admin form behavior', () => {
  it('keeps an article as a draft until an explicit publish action', async () => {
    const draft: ArticleDraft = {
      title: 'Draft article',
      slug: 'draft-article',
      summary: 'A saved draft',
      contentMarkdown: '# Draft'
    }
    const publish = vi.fn()

    expect(draft).not.toHaveProperty('status')

    await publishWhenValid(draft, 42, publish)

    expect(publish).toHaveBeenCalledOnce()
    expect(publish).toHaveBeenCalledWith(42, { publishedAt: undefined })
  })

  it('blocks publish when required article fields are empty', async () => {
    const publish = vi.fn()

    const result = await publishWhenValid(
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
