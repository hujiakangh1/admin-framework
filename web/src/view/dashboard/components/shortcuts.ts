import { Files, Link, Memo, Menu, Service, User } from '@element-plus/icons-vue'

const shortcuts = [
  { icon: Menu, title: '菜单管理', name: 'menu' },
  { icon: Link, title: 'API管理', name: 'api' },
  { icon: Service, title: '角色管理', name: 'authority' },
  { icon: User, title: '用户管理', name: 'user' },
  { icon: Files, title: '媒体库', name: 'upload' },
  { icon: Memo, title: '文章管理', name: 'blogArticle' }
]

/** 只保留当前角色菜单里有的页面；没有菜单就没有路由，点击会报错。 */
export const availableShortcuts = (routeMap: Record<string, unknown>) =>
  shortcuts.filter((item) => routeMap[item.name])
