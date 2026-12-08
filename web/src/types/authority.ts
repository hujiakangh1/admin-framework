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

// 角色配置抽屉中每个标签页暴露的方法
export interface AuthorityPanel {
  /** 是否有未保存的修改 */
  needConfirm: boolean
  /** 保存当前修改，成功返回 true */
  save(): Promise<boolean>
  /** 放弃未保存的修改，恢复到上次保存的状态 */
  reset(): void
}
