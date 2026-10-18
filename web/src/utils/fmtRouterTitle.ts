import type { RouteLocationNormalizedLoaded } from 'vue-router'

export const fmtTitle = (
  title: string,
  now: RouteLocationNormalizedLoaded
): string => {
  const reg = /\$\{(.+?)\}/
  const reg_g = /\$\{(.+?)\}/g
  const result = title.match(reg_g)
  if (result) {
    result.forEach((item) => {
      const key = item.match(reg)?.[1] || ''
      const value = now.params[key] || now.query[key]
      title = title.replace(item, String(value))
    })
  }
  return title
}
