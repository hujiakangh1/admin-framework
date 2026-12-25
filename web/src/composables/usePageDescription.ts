import { onScopeDispose, watch } from 'vue'
import config from '@/core/config'

let owner: symbol | null = null

/**
 * Shows the open article's description in the page head, and the site's own one
 * again when there is no text or the page is left. The head cannot tell us the
 * site's one: on a directly opened article the server has replaced it.
 */
export function usePageDescription(source: () => string | undefined): void {
  const page = Symbol('page')
  const show = (text?: string) => {
    const meta = document.querySelector<HTMLMetaElement>(
      'meta[name="description"]'
    )
    if (!meta) return
    if (text) {
      owner = page
      meta.content = text
    } else if (owner === page) {
      // The next page may already have taken over; leave its text alone.
      owner = null
      meta.content = config.blogDescription
    }
  }
  watch(source, show, { immediate: true })
  onScopeDispose(() => show())
}
