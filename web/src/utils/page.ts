import { fmtTitle } from '@/utils/fmtRouterTitle'
import type { RouteLocationNormalizedLoaded } from 'vue-router'
import config from '@/core/config'

export default function getPageTitle(
  pageTitle: string | undefined,
  route: RouteLocationNormalizedLoaded
): string {
  // 公开博客页面使用个人品牌站名称，后台页面使用管理后台名称
  const siteName = route.meta.public ? config.blogName : config.appName
  if (pageTitle) {
    const title = fmtTitle(pageTitle, route)
    return `${title} - ${siteName}`
  }
  return siteName
}
