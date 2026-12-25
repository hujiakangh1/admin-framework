import type { Router } from 'vue-router'

const isPlainClick = (event: MouseEvent) =>
  event.button === 0 &&
  !event.metaKey &&
  !event.ctrlKey &&
  !event.shiftKey &&
  !event.altKey

/** Uses browser back when the previous page is `path`; false if it is not. */
export function returnToPrevious(
  event: MouseEvent,
  router: Router,
  path: string
): boolean {
  if (!isPlainClick(event) || window.history.state?.back !== path) return false
  event.preventDefault()
  router.back()
  return true
}

/**
 * Follows `#heading` links without adding history entries, so one step back
 * still leaves the article.
 */
export function jumpToAnchor(event: MouseEvent, router: Router): void {
  if (!isPlainClick(event)) return
  const link = (event.target as Element).closest('a[href^="#"]')
  if (!link) return
  let id = link.getAttribute('href')!.slice(1)
  try {
    id = decodeURIComponent(id)
  } catch {
    // A literal percent sign: use the text as written.
  }
  const heading = document.getElementById(id)
  if (!heading) return
  event.preventDefault()
  heading.scrollIntoView()
  // Keyboard users continue from the heading, as with a native anchor.
  heading.tabIndex = -1
  heading.focus({ preventScroll: true })
  void router.replace({ hash: `#${id}` })
}
