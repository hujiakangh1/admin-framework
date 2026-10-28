export interface BusinessDatabase {
  aliasName: string
  dbName: string
  dbtype: string
  disable: boolean
}

export interface DatabaseOption {
  database: string
}

export interface DatabaseTable {
  tableName: string
}

export interface DatabaseColumn {
  columnName: string
  columnComment: string
  dataType: string
  dataTypeLong: string
  primaryKey: boolean
}

export interface DatabaseResponse {
  dbs: DatabaseOption[] | null
  dbList: BusinessDatabase[] | null
}

export interface MCPServiceStatus {
  state: string
  managed: boolean
  reachable: boolean
  starting: boolean
  baseURL: string
  healthURL: string
  listenAddr: string
  path: string
  authHeader: string
  pid?: number
  logPath?: string
  startedAt?: string
  lastError?: string
  message?: string
}

export interface MCPServerConfig {
  mcpServers: Record<string, { url: string; headers?: Record<string, string> }>
}

export interface MCPToolProperty {
  type?: string
  description?: string
  enum?: string[]
  default?: unknown
}

export interface MCPTool {
  name: string
  description?: string
  inputSchema: {
    properties?: Record<string, MCPToolProperty>
    required?: string[]
  }
}

export interface MCPOverview {
  status?: Partial<MCPServiceStatus>
  mcpServerConfig?: MCPServerConfig
  list?: { tools: MCPTool[] }
}

export interface MCPContent {
  type: string
  text?: string
  data?: string
  mimeType?: string
  [key: string]: unknown
}
