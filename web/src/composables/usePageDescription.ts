import { onScopeDispose, watch } from 'vue'

let siteDescription = ''
let owner: symbol | null = null

/**
 * Shows the open article's description in the page head, and the site's own one
 * from index.html again when there is no text or the page is left.
 */
export function usePageDescription(source: () => string | undefined): void {
  const page = Symbol('page')
  const show = (text?: string) => {
    const meta = document.querySelector<HTMLMetaElement>(
      'meta[name="description"]'
    )
    if (!meta) return
    if (text) {
      if (!owner) siteDescription = meta.content
      owner = page
      meta.content = text
    } else if (owner === page) {
      // The next page may already have taken over; leave its text alone.
      owner = null
      meta.content = siteDescription
    }
  }
  watch(source, show, { immediate: true })
  onScopeDispose(() => show())
}
