export interface AuthorityTreeNode {
  authorityId: number | string
  authorityName: string
  children?: AuthorityTreeNode[]
  [key: string]: unknown
}

export interface AuthorityRecord extends AuthorityTreeNode {
  parentId: number | string
  defaultRouter?: string
  dataAuthorityId?: Array<{ authorityId: number | string }>
  children?: AuthorityRecord[]
}

export interface AuthorityForm {
  authorityId: number
  authorityName: string
  parentId: number | string
}

export interface AuthorityOption {
  authorityId: number | string
  authorityName: string
  disabled?: boolean
  children?: AuthorityOption[]
}

export interface AuthorityPanel {
  needConfirm: boolean
  enterAndNext(): void | Promise<void>
}
