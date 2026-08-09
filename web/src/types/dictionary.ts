export interface SysDictionary {
  ID?: number
  parentID?: number | null
  name: string
  type: string
  status: boolean
  desc: string
  [key: string]: unknown
}

export interface SysDictionaryDetail {
  ID?: number
  sysDictionaryID: number
  parentID: number | null
  label: string
  value: string
  extend: string
  status: boolean
  sort: number
  children?: SysDictionaryDetail[]
  [key: string]: unknown
}

export interface SysParams {
  ID?: number
  name: string
  key: string
  value: string
  desc: string
  [key: string]: unknown
}
