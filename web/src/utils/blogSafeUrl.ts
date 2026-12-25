// Address checks shared by public pages. Keep this free of the Markdown
// renderer, so pages without article text do not download it.
const hasControls = (value: string) =>
  [...value].some(
    (char) => char.charCodeAt(0) < 32 || char.charCodeAt(0) === 127
  )
export function sanitizeBlogHref(value: string): string {
  if (
    !value ||
    value !== value.trim() ||
    hasControls(value) ||
    value.includes('\\') ||
    value.startsWith('//')
  )
    return ''
  if (value.startsWith('#') || value.startsWith('/')) return value
  try {
    const url = new URL(value)
    if (
      ['https:', 'http:', 'mailto:'].includes(url.protocol) &&
      !url.username &&
      !url.password
    )
      return value
  } catch {
    /* Invalid destinations have no href. */
  }
  return ''
}
const hasDotSegment = (value: string) =>
  value
    .split(/[?#]/)[0]
    .split('/')
    .some((part) =>
      ['.', '..'].includes(part.toLowerCase().replace(/%2e/g, '.'))
    )
export function safeBlogImage(value: string): string {
  if (hasDotSegment(value)) return ''
  if (
    /^[a-zA-Z0-9_-]+\//.test(value) &&
    !value.split('/').some((part) => part === '..' || part === '.')
  )
    value = `/${value}`
  const safe = sanitizeBlogHref(value)
  if (!safe || safe.startsWith('#') || safe.startsWith('mailto:')) return ''
  try {
    const parsed = new URL(safe, window.location.origin)
    return /\.(png|jpe?g|gif|webp|avif)$/i.test(parsed.pathname) ? safe : ''
  } catch {
    return ''
  }
}
