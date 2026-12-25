import { nextTick, onScopeDispose, readonly, ref, type Ref } from 'vue'
import { useRouter } from 'vue-router'

interface Visit {
  key: string
  path: string
  top: number
}

// vue-router numbers every browser history entry of the app.
const entryPosition = () => Number(window.history.state?.position ?? 0)

/**
 * Gives each opened page its own key. Browser back and forward get the old key
 * and scroll position again, so a kept-alive page returns as it was left;
 * opening the page from a link starts over with fresh data at the top.
 */
export function usePublicVisits(portal: Ref<HTMLElement | null>) {
  const router = useRouter()
  const visits = new Map<number, Visit>()
  let serial = 0
  const open = (path: string): Visit => ({
    key: `${++serial}:${path}`,
    path,
    top: 0
  })

  let visit = open(router.currentRoute.value.path)
  visits.set(entryPosition(), visit)
  const visitKey = ref(visit.key)

  // A popstate listener would be too late: browsers finish the navigation's
  // microtasks between two listeners. The router's own history calls both in
  // one go, before the navigation continues.
  let popped = false
  const stopHistory = router.options.history.listen(() => {
    popped = true
  })

  const stop = router.afterEach(async (to, _from, failure) => {
    const isPop = popped
    popped = false
    if (failure) return
    const position = entryPosition()
    if (to.path === visit.path) {
      // Only the anchor changed: same page, possibly a new history entry.
      visits.set(position, visit)
      return
    }
    visit.top = portal.value?.scrollTop ?? 0
    const previous = isPop ? visits.get(position) : undefined
    if (previous?.path === to.path) visit = previous
    else {
      if (!isPop)
        for (const entry of [...visits.keys()])
          if (entry >= position) visits.delete(entry)
      visit = open(to.path)
      visits.set(position, visit)
    }
    visitKey.value = visit.key
    await nextTick()
    if (portal.value) portal.value.scrollTop = visit.top
  })

  onScopeDispose(() => {
    stopHistory()
    stop()
  })

  return { visitKey: readonly(visitKey) }
}
