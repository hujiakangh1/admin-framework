import { recordPublicVisit } from '@/api/blog/public'

const VISITOR_KEY = 'blog-visitor'
const OWNER_KEY = 'blog-visit-ignore'
const UUID = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/

// Storage can be unavailable in private mode.
function read(key: string): string {
  try {
    return window.localStorage.getItem(key) ?? ''
  } catch {
    return ''
  }
}
function write(key: string, value: string) {
  try {
    window.localStorage.setItem(key, value)
  } catch {
    // The value then lasts until the page is closed.
  }
}

function newId(): string {
  // Browsers offer randomUUID on https pages only.
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  const hex = Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) =>
    byte.toString(16).padStart(2, '0')
  ).join('')
  return hex.replace(/^(.{8})(.{4})(.{4})(.{4})(.{12})$/, '$1-$2-$3-$4-$5')
}

let currentId = ''
function visitorId(): string {
  if (currentId) return currentId
  const saved = read(VISITOR_KEY)
  currentId = UUID.test(saved) ? saved : newId()
  if (currentId !== saved) write(VISITOR_KEY, currentId)
  return currentId
}

/** The site owner's browser stays uncounted after signing out, too. */
function isOwner(): boolean {
  if (read(OWNER_KEY)) return true
  const signedIn =
    Boolean(read('token')) || /(^|;\s*)x-token=[^;]/.test(document.cookie)
  if (signedIn) write(OWNER_KEY, '1')
  return signedIn
}

function referrerHost(): string {
  try {
    const { hostname } = new URL(document.referrer)
    return hostname === window.location.hostname ? '' : hostname
  } catch {
    return ''
  }
}

let arrived = false

/** Tells the backend that a public page was opened. Failures stay silent. */
export function reportVisit(path: string, ref?: unknown): void {
  if (isOwner()) return
  const referrer = arrived ? '' : referrerHost()
  arrived = true
  recordPublicVisit({
    visitorId: visitorId(),
    path,
    referrer,
    ref: typeof ref === 'string' ? ref : ''
  }).catch(() => {})
}
