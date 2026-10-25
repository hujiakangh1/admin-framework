// Shared editor state follows server/model/system/request/sys_auto_code.go.
export interface AutoCodeDataSource {
  dbName: string
  association: number
  table: string
  label: string
  value: string
  hasDeletedAt: boolean
}

export interface AutoCodeField {
  fieldName: string
  fieldDesc: string
  fieldType: string
  dataType?: string
  fieldJson: string
  columnName: string
  dataTypeLong: string
  comment: string
  defaultValue?: string
  require: boolean
  sort?: boolean
  form: boolean
  desc: boolean
  table: boolean
  excel: boolean
  errorText: string
  primaryKey: boolean
  clearable: boolean
  fieldSearchType: string
  fieldSearchHide?: boolean
  fieldIndexType: string
  dictType: string
  dataSource: AutoCodeDataSource
  onlyNumber?: string
  disabled?: boolean
}

export interface AutoCodeForm {
  structName: string
  tableName: string
  packageName: string
  package: string
  abbreviation: string
  description: string
  businessDB: string
  autoCreateApiToSql: boolean
  autoCreateMenuToSql: boolean
  autoCreateBtnAuth: boolean
  autoMigrate: boolean
  gvaModel: boolean
  autoCreateResource: boolean
  onlyTemplate: boolean
  isTree: boolean
  generateWeb: boolean
  generateServer: boolean
  treeJson: string
  fields: AutoCodeField[]
  humpPackageName?: string
  primaryField?: AutoCodeField | null
  isAdd?: boolean
}

export interface AutoCodeOption {
  label: string
  value: string
  disabled?: boolean
}

export type {
  BusinessDatabase,
  DatabaseOption,
  DatabaseTable,
  DatabaseColumn,
  DatabaseResponse,
  MCPServiceStatus,
  MCPServerConfig,
  MCPToolProperty,
  MCPTool,
  MCPOverview,
  MCPContent
} from '@/types/autoCode'
export type { AutoCodePackage } from '@/api/autoCode'
