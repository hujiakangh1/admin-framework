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
  path: string
  name: string
  hidden?: boolean
  btns?: unknown[]
  component?: string
  meta: MenuMeta
  children?: MenuRecord[]
  parent?: MenuRecord
}
