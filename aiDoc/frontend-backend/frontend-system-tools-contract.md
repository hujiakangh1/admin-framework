# 前端系统工具 API 类型契约

本记录用于 2026-10-18 前端 TypeScript 迁移。只修正客户端对现有接口的描述，不修改后端协议。

## 通用边界

- 普通接口仍为 `{ code, data, msg }`，成功 `code === 0`。
- 分页接口 `data` 为 `{ list, total, page, pageSize }`，不得套用到直接集合接口。
- Go nil slice 可能序列化为 null。集合消费前使用 `?? []`，不能以类型断言伪装成数组。
- 文件下载继续由请求拦截器返回完整 Axios 响应，Blob 位于 `.data`，不要将其声明为直接 Blob。

## 已核对接口

| 前端模块 | 接口 | 成功 data |
| --- | --- | --- |
| `api/sysDictionary.ts` | `/sysDictionary/getSysDictionaryList` | `SysDictionary[]`，直接数组，不是 `.list` |
| `api/api.ts` | `/api/getApiList` | 分页 `SysApi` 集合 |
| `api/api.ts` | `/api/getApiById` | `{ api: SysApi }` |
| `api/api.ts` | `/api/getAllApis` | `{ apis: SysApi[] \| null }`；严格授权且无匹配项时可为 null |
| `api/api.ts` | `/api/getApiGroups` | `{ groups: string[] \| null, apiGroupMap: Record<string, string> }` |
| `api/api.ts` | `/api/syncApi` | `{ newApis, deleteApis, ignoreApis }`，均为 SysApi 数组 |
| `api/autoCode.ts` | `/autoCode/getDB` | `{ dbs: DatabaseOption[] \| null, dbList: BusinessDatabase[] \| null }` |
| `api/autoCode.ts` | `/autoCode/getTables` | `{ tables: DatabaseTable[] \| null }` |
| `api/autoCode.ts` | `/autoCode/getColumn` | `{ columns: DatabaseColumn[] \| null }` |
| `api/autoCode.ts` | `/autoCode/preview` | `{ autoCode: Record<string, string> }` |
| `api/autoCode.ts` | `/autoCode/getMeta` | `{ meta: string }` |
| `api/autoCode.ts` | `/autoCode/mcpStatus`、`mcpStart`、`mcpStop` | MCP 状态与服务配置；带 omitempty 的状态字段可缺失 |
| `api/autoCode.ts` | `/autoCode/mcpList` | MCP 状态、服务配置与工具列表 |
| `api/autoCode.ts` | `/autoCode/mcpTest` | `MCPContent[]`，不是单个内容对象 |
| `api/autoCode.ts` | `/autoCode/getPackage` | `{ pkgs: AutoCodePackage[] }` |
| `api/autoCode.ts` | `/autoCode/getTemplates` | `string[]` |
| `api/autoCode.ts` | `/autoCode/getPluginList` | `PluginInfo[] \| null`，直接集合 |
| `api/system/sysError.ts` | `/sysError/findSysError` | 直接 SysError；form/info/solution 可为 null |

## 不稳定的上游数据

`llmAuto` 为上游数据透传，按 mode 可返回 JSON 文本或对象。页面需要先以 unknown 检查字符串/对象和实际字段，再解析使用；不能为了单一页面将所有模式统一声称为字符串或固定字段对象。

## 源码依据

- `server/api/v1/system/{sys_api,sys_dictionary,sys_auto_code,auto_code_mcp,auto_code_template}.go`
- `server/service/system/{sys_api,sys_dictionary,sys_auto_code_sqlite}.go`
- `server/model/system/response/{sys_api,sys_auto_code}.go`
- `server/mcp/standalone_manager.go`
- 前端共享声明：`web/src/types/autoCode.ts`、`web/src/api/api.ts` 及各领域 API 文件。
