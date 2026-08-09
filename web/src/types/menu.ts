export interface MenuMeta {
  title?: string
  path?: string
  keepAlive?: boolean
  defaultMenu?: boolean
  hidden?: boolean
  btns?: unknown[]
  closeTab?: boolean
  [key: string]: unknown
}

export interface MenuRecord {
  ID?: number
  path: string
  name: string
  hidden?: boolean
  btns?: unknown[]
  component?: string
  meta: MenuMeta
  children?: MenuRecord[]
  parent?: MenuRecord
}

export interface BaseMenu extends MenuRecord {
  menuId?: number
  parentId?: number
  sort?: number
}

export interface MenuRoleAssignments {
  authorityIds: number[]
  defaultRouterAuthorityIds: number[]
}
