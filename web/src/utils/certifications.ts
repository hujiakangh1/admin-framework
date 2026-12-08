import type { Certification, PublicCertification } from '@/types/blog'

type DisplayCertification = Readonly<PublicCertification> & {
  readonly isPublic?: boolean
}

export function publicCertifications(
  items?: readonly DisplayCertification[] | null
): PublicCertification[] {
  return (items ?? [])
    .filter((item) => item.isPublic === undefined || item.isPublic === true)
    .map((item) => {
      // Deliberately project public fields so previews cannot carry private flags.
      const {
        name,
        issuer,
        certificateNumber,
        issuedOn,
        expiresOn,
        imageUrl,
        verificationUrl,
        sortOrder,
        featured
      } = item
      return {
        name,
        issuer,
        // Records saved before this field existed have no number.
        certificateNumber: certificateNumber || '',
        issuedOn,
        expiresOn,
        imageUrl,
        verificationUrl,
        sortOrder,
        featured
      }
    })
    .sort((a, b) => a.sortOrder - b.sortOrder)
}

export function featuredCertifications(
  items?:
    | readonly (Readonly<Certification> | Readonly<PublicCertification>)[]
    | null
): PublicCertification[] {
  return publicCertifications(items)
    .filter((item) => item.featured)
    .slice(0, 4)
}

export function isCertificationExpired(
  expiresOn: string,
  now = new Date()
): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(expiresOn)) return false
  const parsed = new Date(`${expiresOn}T00:00:00Z`)
  if (
    Number.isNaN(parsed.getTime()) ||
    parsed.toISOString().slice(0, 10) !== expiresOn
  )
    return false
  const parts = new Intl.DateTimeFormat('en', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit'
  }).formatToParts(now)
  const value = (type: string) =>
    parts.find((part) => part.type === type)?.value
  return expiresOn < `${value('year')}-${value('month')}-${value('day')}`
}
