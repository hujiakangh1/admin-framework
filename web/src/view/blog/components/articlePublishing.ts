import type { ContactChannel, SaveArticlePayload } from '@/types/blog'

export type ArticleDraft = Pick<
  SaveArticlePayload,
  'title' | 'slug' | 'summary' | 'contentMarkdown'
>

export type RequiredArticleField = keyof ArticleDraft

type Publish = (_id: number, _data?: { publishedAt?: string }) =>
  | Promise<unknown>
  | unknown

const requiredArticleFields: RequiredArticleField[] = [
  'title',
  'slug',
  'summary',
  'contentMarkdown'
]

export const getMissingArticleFields = (
  draft: ArticleDraft
): RequiredArticleField[] =>
  requiredArticleFields.filter((field) => !draft[field].trim())

export const publishArticleDraft = async (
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

export const getPublicContactChannels = (
  channels: ContactChannel[]
): ContactChannel[] => channels.filter((channel) => channel.isPublic)
