import type { RouteLocationRaw } from 'vue-router'

export async function resolveAdminEntry(
  token: string,
  fullPath: string,
  ready: boolean,
  setup: () => Promise<boolean>,
  defaultRoute: () => string | undefined
): Promise<RouteLocationRaw | false> {
  if (!token) return { name: 'Login', query: { redirect: fullPath } }
  if (!ready && !(await setup())) return false
  const name = defaultRoute()
  return name ? { name } : { path: '/layout/404' }
}
