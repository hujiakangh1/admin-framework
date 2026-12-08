type UrlParts = Pick<Location, 'pathname' | 'search' | 'hash'>

// The site used hash routing before it moved to clean history URLs, so old
// bookmarks and shared links look like `/#/login`. Return the clean path such
// a link stands for, or null when the URL is already clean or is an ordinary
// in-page anchor.
export function legacyHashUrl({ pathname, hash }: UrlParts): string | null {
  if (pathname !== '/' && pathname !== '/index.html') return null
  if (!hash.startsWith('#/')) return null
  const path = hash.slice(1)
  // `//host` and `/\host` are read by browsers as another origin.
  if (/^\/[/\\]/.test(path)) return null
  return path
}
