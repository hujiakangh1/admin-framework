export interface AuthorityTreeNode {
  authorityId: number | string
  authorityName: string
  children?: AuthorityTreeNode[]
  [key: string]: unknown
}
