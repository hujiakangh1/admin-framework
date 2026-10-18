import { fmtTitle } from '@/utils/fmtRouterTitle'
import type { RouteLocationNormalizedLoaded } from 'vue-router'
import config from '@/core/config'

export default function getPageTitle(
  pageTitle: string | undefined,
  route: RouteLocationNormalizedLoaded
): string {
  if (pageTitle) {
    const title = fmtTitle(pageTitle, route)
    return `${title} - ${config.appName}`
  }
  return `${config.appName}`
}
