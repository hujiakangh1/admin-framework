import type { VisitPage } from '@/types/blog'

const TRAIL_LENGTH = 5

/** The code can follow any public address; the link itself names nobody. */
export const visitorLinkUrl = (
  code: string,
  origin: string = window.location.origin
) => `${origin}/?ref=${code}`

export function pageTrail(pages: VisitPage[]): string {
  if (!pages.length) return '—'
  const trail = pages
    .slice(0, TRAIL_LENGTH)
    .map((page) => page.title)
    .join(' → ')
  return pages.length > TRAIL_LENGTH
    ? `${trail} … 共 ${pages.length} 页`
    : trail
}
