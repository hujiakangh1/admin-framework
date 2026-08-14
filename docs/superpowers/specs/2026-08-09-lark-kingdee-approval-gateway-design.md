# 飞书审批 × 金蝶云星空财务单据集成网关设计

## 1. 背景与目标

用户在咸鱼接到较多“飞书审批对接金蝶”的需求，希望把该能力从一次性项目脚本沉淀为可重复售卖的成品。

第一版产品定位为：客户本地私有化部署的“飞书审批 × 金蝶云星空财务单据集成网关”。它解决企业员工在飞书中发起费用报销或付款申请审批后，财务人员无需手工二次录入，系统自动把审批数据、附件、申请人、部门、金额、事由等信息同步到金蝶云星空/K3Cloud，生成应付或付款前置类单据。

核心目标：

- 减少财务重复录入。
- 审批数据自动落金蝶。
- 失败可追踪、可重试。
- 客户数据私有化部署，不经过第三方 SaaS。
- 按模板快速交付，避免每个客户重写一套。
- 架构上预留未来混合模式和多单据扩展。

## 2. MVP 范围

### 2.1 已确认决策

- 集成方向：飞书审批完成后，自动生成或更新金蝶单据。
- 第一业务范围：费用报销、付款申请。
- 第一金蝶目标：金蝶云星空/K3Cloud。
- 第一金蝶单据范围：其他应付、付款申请等付款前置/应付类单据，不直接生成财务凭证。
- 第一部署模式：私有化部署包为主。
- 架构预留：未来可演进为“本地连接器 + 云端授权/管控中心”的混合模式。
- 配置深度：半标准化模板配置。
- 商业交付：Docker 镜像或二进制包，不交源码；使用本地 license 文件授权。

### 2.2 支持的业务模板

第一版内置两个标准模板：

1. 费用报销审批 → 金蝶应付/付款前置单据
   - 差旅报销
   - 日常费用报销
   - 招待费报销
   - 办公用品报销
   - 员工垫付款报销
2. 付款申请审批 → 金蝶应付/付款前置单据
   - 供应商付款申请
   - 合同付款申请
   - 服务费付款申请
   - 预付款申请
   - 其他对公付款申请

### 2.3 第一版支持能力

- 飞书应用授权配置。
- 飞书审批定义绑定。
- 接收审批通过事件。
- 拉取审批实例详情。
- 拉取审批附件信息。
- 金蝶 K3Cloud 账号、账套、数据中心配置。
- 金蝶登录与 session 管理。
- 审批字段到金蝶字段的映射。
- 固定默认值配置。
- 基础资料映射：
  - 飞书用户 → 金蝶员工/申请人。
  - 飞书部门 → 金蝶部门。
  - 飞书供应商字段 → 金蝶供应商。
  - 费用类型 → 金蝶费用项目或辅助核算项。
- 金蝶单据保存。
- 可选金蝶单据提交。
- 同步任务状态记录。
- 同步失败日志。
- 手动重试。
- 本地 license 文件校验。
- 管理后台查看配置、任务、日志。

### 2.4 第一版暂不支持

- 任意飞书审批模板到任意金蝶单据的无代码拖拽配置。
- 金蝶星辰、精斗云、EAS、K3 WISE 等其他金蝶产品。
- 直接生成财务凭证。
- 金蝶单据反向驱动飞书审批。
- 完整 SaaS 多租户平台。
- 复杂表达式引擎。
- 多级流程编排引擎。
- 自动安装飞书审批定义。
- 金蝶 BOS 插件深度定制。
- 客户自助在线购买/续费系统。

### 2.5 第一版成功标准

- 新客户基础信息准备齐全后，1-2 天内完成部署和首个模板配置。
- 审批通过后，系统能稳定生成金蝶单据。
- 同一审批实例重复回调不会重复生成单据。
- 同步失败可以在后台看到原因，并可人工修正配置后重试。
- 交付物为 Docker 镜像或二进制包、配置文档、license 文件，而不是源码。
- 至少支持费用报销和付款申请两套标准演示模板。

## 3. 总体架构

第一版采用客户本地私有化部署的一体化集成网关。

```text
飞书审批事件/实例
        ↓
飞书审批 × 金蝶集成网关
        ↓
字段映射 / 基础资料映射 / 幂等任务 / 重试日志
        ↓
金蝶 K3Cloud WebAPI
        ↓
应付/付款前置单据
```

部署形态：

```text
客户服务器 / 客户内网
├── gateway-api       后端服务
├── gateway-web       管理后台
├── mysql/postgres    配置、任务、日志
├── redis，可选       任务锁、缓存、限流
└── license.lic       本地授权文件
```

如果基于当前 GVA 项目实现，应保持现有后端分层：

```text
Router -> API -> Service -> Model
```

并作为独立业务模块或插件模块实现，避免污染系统基础能力。

## 4. 模块边界

### 4.1 飞书连接模块

职责：

- 保存飞书 App ID、App Secret、Encrypt Key、Verification Token。
- 接收飞书事件回调。
- 校验回调签名或解密消息。
- 解析审批实例 ID、审批定义 Code、事件状态。
- 拉取审批实例详情。
- 拉取附件元信息。

不负责：目标单据选择、字段转换、金蝶接口调用。

### 4.2 审批事件处理模块

职责：

- 判断事件是否属于已绑定审批定义。
- 过滤非通过状态。
- 创建同步任务。
- 生成幂等键。
- 控制审批实例处理状态。

任务幂等键：

```text
tenant_id + template_id + lark_instance_code
```

### 4.3 模板配置模块

内置模板类型：

- `expense_reimbursement`：费用报销。
- `payment_request`：付款申请。

每个模板配置包括：

- 绑定的飞书审批定义。
- 目标金蝶单据类型。
- 是否自动提交金蝶单据。
- 字段映射方案。
- 基础资料映射方案。
- 默认值配置。
- 启用/停用状态。

模板采用半标准化设计：系统知道模板业务类型，但允许客户配置字段来源、默认值、基础资料对应关系。

### 4.4 字段映射模块

第一版支持四类映射：

1. 直接字段映射：飞书字段直接映射到金蝶字段。
2. 默认值映射：金蝶组织、币别、单据类型等固定值。
3. 字典映射：费用类型、付款方式等枚举值转换。
4. 简单转换：金额、日期、多行明细等格式转换。

第一版不实现完整表达式引擎，仅支持有限转换函数：

- `trim`
- `date_format`
- `decimal`
- `split_items`
- `sum`
- `constant`
- `dictionary_lookup`

### 4.5 基础资料映射模块

维护飞书对象与金蝶基础资料之间的对应关系。

第一版支持：

- 飞书用户 open_id/user_id → 金蝶员工编码。
- 飞书部门 open_department_id → 金蝶部门编码。
- 飞书供应商名称/编码字段 → 金蝶供应商编码。
- 飞书费用类型 → 金蝶费用项目/辅助核算项。
- 飞书付款账户/收款账户字段 → 金蝶银行账号/往来单位。

匹配方式：

1. 精确编码匹配。
2. 名称映射表匹配。
3. 默认值兜底。

### 4.6 同步任务模块

职责：

- 记录每一次审批同步任务。
- 维护任务状态机。
- 防重复执行。
- 失败重试。
- 人工重试。
- 保存请求/响应摘要。

任务状态：

- `pending`：待处理。
- `processing`：处理中。
- `success`：成功。
- `partial_success`：部分成功，例如 Save 成功但 Submit 或附件失败。
- `failed`：失败。
- `ignored`：忽略。
- `retrying`：重试中。
- `cancelled`：已取消。

错误类型：

- `config_error`
- `mapping_error`
- `master_data_error`
- `lark_error`
- `kingdee_error`
- `system_error`

### 4.7 金蝶适配器模块

职责：

- K3Cloud 登录。
- session/token 管理。
- Save 接口调用。
- Submit 接口调用，可配置是否启用。
- 查询单据结果。
- 标准化金蝶错误信息。
- 未来扩展其他金蝶产品适配器。

适配器接口：

```text
KingdeeAdapter
├── Login()
├── SaveBill()
├── SubmitBill()
├── QueryBill()
└── NormalizeError()
```

第一版只实现 `kingdee-k3cloud-adapter`。

### 4.8 附件处理模块

职责：

- 从飞书审批附件获取文件元信息。
- 可选下载附件。
- 可选上传到金蝶附件接口。
- 记录附件同步结果。

第一版建议附件作为可选增强项：

- 标准版：只同步附件链接/文件名到备注或附件字段。
- 专业版：下载并上传到金蝶附件。

### 4.9 授权 license 模块

职责：

- 加载本地 license 文件。
- 校验签名。
- 校验授权有效期。
- 校验客户名称、飞书 App ID、金蝶账套 ID。
- 限制审批模板数、月同步单量、启用模块。
- 后台展示授权状态。

license 内容示例：

```json
{
  "customerName": "某某公司",
  "edition": "standard/pro/enterprise",
  "expireAt": "2027-08-09",
  "allowedLarkAppIds": ["cli_xxx"],
  "allowedKingdeeAccountIds": ["xxx"],
  "maxTemplates": 2,
  "monthlySyncLimit": 3000,
  "modules": ["expense_reimbursement", "payment_request"]
}
```

### 4.10 管理后台

第一版后台包含：

- 仪表盘。
- 飞书配置。
- 金蝶配置。
- 审批模板配置。
- 字段映射配置。
- 基础资料映射。
- 同步任务列表。
- 同步详情。
- 失败重试。
- 授权信息。
- 操作日志。

## 5. 核心数据流

主流程：

```text
1. 飞书审批通过
2. 飞书向集成网关发送审批事件
3. 网关校验事件签名/解密事件
4. 判断审批定义是否已绑定模板
5. 判断审批状态是否为“通过”
6. 根据审批实例 ID 创建同步任务
7. 拉取飞书审批实例详情
8. 解析表单字段、明细、附件、申请人、部门
9. 执行字段映射
10. 执行基础资料映射
11. 组装金蝶 K3Cloud 单据 JSON
12. 调用金蝶 Save 接口
13. 可选调用金蝶 Submit 接口
14. 保存金蝶返回的单据编号/内码/状态
15. 标记同步成功
```

飞书事件只负责触发，不直接执行业务同步。回调接口收到事件后快速写入事件日志和同步任务，然后立即返回飞书；后台任务异步执行金蝶同步。

本地事务只保证本地一致性，跨系统一致性依赖幂等键、任务状态、重试机制、金蝶返回单号记录和人工补偿。

## 6. 幂等设计

### 6.1 事件幂等

事件日志唯一键优先使用飞书事件 ID。若没有稳定事件 ID，则使用：

```text
lark_approval_code + lark_instance_code + event_type + event_status + event_time
```

重复事件只增加重复次数并返回成功。

### 6.2 任务幂等

同步任务唯一键：

```text
tenant_id + template_id + lark_instance_code
```

同一审批实例只允许生成一个目标金蝶单据。重复触发时：

- 任务已成功：忽略。
- 任务失败：不由重复事件自动重试，允许人工重试。
- 任务待处理、处理中或重试中：不重复创建任务。

### 6.3 金蝶侧幂等

建议在金蝶单据上写入外部来源字段或备注：

```text
来源系统：FeishuApprovalGateway
飞书审批实例号：xxx
飞书审批标题：xxx
```

若客户允许增加自定义字段，建议增加：

- `F_LARK_INSTANCE_CODE`
- `F_LARK_TEMPLATE_ID`

第一版以本地任务表为主幂等，金蝶自定义字段或备注为辅助幂等。

## 7. 异常处理与重试补偿

### 7.1 错误分类

- `config_error`：模板、默认值、license、目标单据等配置错误。不自动重试，修正配置后人工重试。
- `mapping_error`：金额、日期、必填字段、明细解析错误。不自动重试，修正映射或源数据后人工重试。
- `master_data_error`：员工、部门、供应商、费用类型等基础资料缺失。不自动重试，补充映射后人工重试。
- `lark_error`：飞书 token、权限、限流、附件下载等问题。网络/限流可自动重试，权限类需人工处理。
- `kingdee_error`：登录失败、session 失效、Save/Submit 校验失败等。登录/session 可自动重试一次，业务校验错误需人工处理。
- `system_error`：数据库、队列、程序异常等。自动重试并记录堆栈摘要。

### 7.2 自动重试

只针对临时性错误：网络超时、飞书限流、金蝶 session 失效、金蝶短暂不可用、数据库临时连接失败。

建议节奏：

- 第 1 次：1 分钟后。
- 第 2 次：5 分钟后。
- 第 3 次：15 分钟后。
- 第 4 次：60 分钟后。

超过次数后进入 `failed`。

### 7.3 人工重试

适用于修改字段映射、补充基础资料映射、修正金蝶配置、飞书重新授权后的重试。

人工重试必须记录操作人、操作时间、重试前状态、重试原因和结果。

### 7.4 补偿方案

- Save 成功、Submit 失败：任务标记为 `partial_success`，保存金蝶单据编号/内码，允许后台重新 Submit 或人工在金蝶处理。
- 金蝶成功但本地记录失败：重试前先查询金蝶是否已有对应来源审批实例号的单据，存在则回写本地任务状态。
- 附件失败：附件不阻断主单据成功，任务可标记为 `partial_success`，附件单独重试。

## 8. 核心数据模型

### 8.1 `integration_instance`

用于未来从私有化部署演进到混合模式。

关键字段：

- `id`
- `instance_code`
- `customer_name`
- `edition`
- `deployment_mode`
- `app_version`
- `license_id`
- `status`
- `created_at`
- `updated_at`

### 8.2 `lark_connection`

关键字段：

- `id`
- `name`
- `app_id`
- `app_secret_encrypted`
- `encrypt_key_encrypted`
- `verification_token_encrypted`
- `tenant_key`
- `status`
- `last_check_at`
- `last_check_result`

密钥类字段必须加密存储。

### 8.3 `kingdee_connection`

关键字段：

- `id`
- `name`
- `server_url`
- `data_center_id`
- `account_id`
- `username`
- `password_encrypted`
- `locale`
- `organization_code`
- `status`
- `last_login_at`
- `last_check_result`

### 8.4 `approval_template`

关键字段：

- `id`
- `template_code`
- `template_type`
- `template_name`
- `lark_connection_id`
- `lark_approval_code`
- `kingdee_connection_id`
- `target_bill_type`
- `auto_submit`
- `status`
- `remark`

唯一约束：

```text
lark_connection_id + lark_approval_code + template_type
```

### 8.5 `field_mapping`

关键字段：

- `id`
- `template_id`
- `target_path`
- `source_type`
- `source_key`
- `transform_type`
- `required`
- `default_value`
- `sort`
- `status`

### 8.6 `master_data_mapping`

关键字段：

- `id`
- `template_id`
- `mapping_type`
- `source_code`
- `source_name`
- `target_code`
- `target_name`
- `status`

建议支持 Excel 导入导出。

### 8.7 `lark_event_log`

关键字段：

- `id`
- `event_key`
- `event_type`
- `approval_code`
- `instance_code`
- `event_status`
- `raw_payload`
- `received_at`
- `duplicate_count`
- `process_result`

唯一约束：`event_key`。

### 8.8 `sync_task`

关键字段：

- `id`
- `task_no`
- `idempotency_key`
- `template_id`
- `lark_instance_code`
- `lark_approval_code`
- `applicant_user`
- `applicant_department`
- `target_system`
- `target_bill_type`
- `target_bill_no`
- `target_bill_id`
- `status`
- `error_type`
- `error_message`
- `retry_count`
- `next_retry_at`
- `last_run_at`
- `success_at`

唯一约束：`idempotency_key`。

### 8.9 `sync_task_log`

关键字段：

- `id`
- `task_id`
- `step`
- `status`
- `request_summary`
- `response_summary`
- `error_type`
- `error_message`
- `started_at`
- `ended_at`

### 8.10 `attachment_sync`

关键字段：

- `id`
- `task_id`
- `lark_file_token`
- `file_name`
- `file_size`
- `sync_mode`
- `target_attachment_id`
- `status`
- `error_message`

### 8.11 `license_info`

关键字段：

- `id`
- `license_id`
- `customer_name`
- `edition`
- `expire_at`
- `allowed_lark_app_ids`
- `allowed_kingdee_account_ids`
- `max_templates`
- `monthly_sync_limit`
- `modules`
- `signature_valid`
- `loaded_at`

## 9. 后端接口契约

后台接口保持统一响应：

```json
{
  "code": 0,
  "data": {},
  "msg": "success"
}
```

分页保持：

```json
{
  "page": 1,
  "pageSize": 10,
  "total": 100,
  "list": []
}
```

### 9.1 飞书回调接口

```http
POST /integration/lark/events
```

职责：飞书事件校验、challenge 响应、事件入库、创建同步任务、快速返回。

该接口通常不走后台登录鉴权，而是走飞书签名或加密校验。

### 9.2 配置接口

```http
GET    /integration/lark-connections
POST   /integration/lark-connections
PUT    /integration/lark-connections/:id
POST   /integration/lark-connections/:id/test
```

```http
GET    /integration/kingdee-connections
POST   /integration/kingdee-connections
PUT    /integration/kingdee-connections/:id
POST   /integration/kingdee-connections/:id/test
```

```http
GET    /integration/approval-templates
POST   /integration/approval-templates
PUT    /integration/approval-templates/:id
POST   /integration/approval-templates/:id/enable
POST   /integration/approval-templates/:id/disable
```

### 9.3 映射接口

```http
GET    /integration/templates/:id/field-mappings
POST   /integration/templates/:id/field-mappings
PUT    /integration/field-mappings/:id
DELETE /integration/field-mappings/:id
POST   /integration/templates/:id/test-mapping
```

```http
GET    /integration/master-data-mappings
POST   /integration/master-data-mappings
PUT    /integration/master-data-mappings/:id
DELETE /integration/master-data-mappings/:id
POST   /integration/master-data-mappings/import
GET    /integration/master-data-mappings/export
```

### 9.4 同步任务接口

```http
GET  /integration/sync-tasks
GET  /integration/sync-tasks/:id
POST /integration/sync-tasks/:id/retry
POST /integration/sync-tasks/:id/cancel
POST /integration/sync-tasks/:id/resubmit-kingdee
```

查询条件包括时间范围、模板、状态、错误类型、申请人、金蝶单据编号、飞书审批实例号。

### 9.5 授权接口

```http
GET  /integration/license
POST /integration/license/upload
POST /integration/license/reload
```

### 9.6 仪表盘接口

```http
GET /integration/dashboard/summary
```

返回示例：

```json
{
  "todayTotal": 20,
  "todaySuccess": 18,
  "todayFailed": 2,
  "pending": 1,
  "monthTotal": 600,
  "monthlyLimit": 3000,
  "licenseExpireAt": "2027-08-09"
}
```

## 10. 后台页面设计

菜单结构：

```text
飞书金蝶集成
├── 仪表盘
├── 连接配置
│   ├── 飞书连接
│   └── 金蝶连接
├── 审批模板
├── 字段映射
├── 基础资料映射
├── 同步任务
├── 附件同步
├── 授权信息
└── 操作日志
```

### 10.1 仪表盘

展示今日同步总数、成功数、失败数、待处理数、本月同步量/授权上限、license 到期提醒、最近失败任务、最近成功任务。

### 10.2 审批模板配置页

采用配置向导：

1. 连接飞书。
2. 连接金蝶。
3. 绑定审批定义。
4. 配置字段映射。
5. 配置基础资料映射。
6. 测试同步。

### 10.3 字段映射页

按金蝶字段分组展示：

- 单据头字段：申请人、申请部门、付款组织、币别、申请日期、备注。
- 明细字段：费用项目、金额、税额、付款用途、供应商/收款方。

每行配置目标字段、来源类型、飞书字段、默认值、字典映射、转换方式、必填状态。

### 10.4 基础资料映射页

支持按类型维护映射、批量导入、批量导出、检查未映射数据、从失败任务一键创建映射。

### 10.5 同步任务详情页

包含审批信息、金蝶单据信息、映射结果、错误与重试、步骤日志五个区块。

## 11. 私有化部署方案

### 11.1 Docker Compose 部署包

推荐作为主交付方式。

```text
feishu-kingdee-gateway/
├── docker-compose.yml
├── .env.example
├── license.lic
├── gateway-api.tar
├── gateway-web.tar
├── mysql-init/
├── config/
├── logs/
└── docs/
    ├── deployment.md
    ├── lark-app-setup.md
    ├── kingdee-api-setup.md
    ├── template-config-guide.md
    └── troubleshooting.md
```

客户服务器执行：

```text
docker load -i gateway-api.tar
docker load -i gateway-web.tar
docker compose up -d
```

### 11.2 单二进制 + 静态前端部署包

适合不方便使用 Docker 的客户，作为特殊交付选项加价。

```text
gateway/
├── gateway.exe 或 gateway
├── web/
├── config.yaml
├── license.lic
├── migrations/
├── logs/
└── docs/
```

## 12. License 授权与防复制

采用本地 license 文件 + 镜像/二进制不交源码。

授权绑定：

- 客户名称。
- 授权版本。
- 有效期。
- 飞书 App ID。
- 金蝶账套/数据中心 ID。
- 最大审批模板数。
- 最大月同步单量。
- 启用模块。
- 部署实例 ID。
- 签发时间。
- 授权编号。

校验时机：

- 系统启动：校验签名、有效期并写入 `license_info`。
- 保存配置：校验飞书 App ID、金蝶账套、模板数量。
- 任务执行：校验模块、月同步量、授权有效期。

到期策略：

- 到期前 30/15/7/1 天后台提醒。
- 到期后进入 7 天宽限期。
- 宽限期后后台可登录、配置和历史任务可查看，但新同步任务暂停。
- 上传新 license 后恢复。

## 13. 售卖版本设计

### 13.1 标准版

- 1 个飞书应用。
- 1 个金蝶账套。
- 最多 2 个审批模板。
- 费用报销 + 付款申请。
- 基础字段映射。
- 基础资料映射。
- 手动重试。
- 基础同步日志。
- 本地 license。
- Docker 部署。

### 13.2 专业版

增加多审批模板、多组织配置、附件上传到金蝶、自动重试、映射导入导出、未映射基础资料检查、同步失败告警、更长日志留存、更多月同步量。

### 13.3 企业版

增加多账套、多飞书应用、云端授权中心、远程健康上报、专属单据模板、金蝶 BOS 插件扩展、高级审计、SLA 支持、私有定制字段包。

### 13.4 商业包装

建议采用：

- 产品授权包：标准软件能力、首次部署、标准模板、1 年授权。
- 实施服务包：额外审批模板、额外金蝶单据、基础资料初始化、附件上传、BOS 自定义字段、客户服务器部署协助。
- 年费续费：license 续期、小版本升级、问题修复、远程支持、文档更新。

## 14. 版本演进路线

### V1.0：可售卖 MVP

私有化部署、飞书事件接收、审批实例拉取、金蝶 K3Cloud Save、可选 Submit、半标准化模板配置、字段映射、基础资料映射、任务状态、失败日志、手动重试、本地 license。

### V1.1：交付效率增强

配置向导、映射导入导出、基础资料批量导入、测试同步、常见错误解释、失败任务一键生成映射、完善部署脚本。

### V1.2：稳定性增强

自动重试、附件同步、告警通知、健康检查、日志清理、配置备份恢复、金蝶 session 池优化。

### V2.0：混合模式

云端授权中心、客户实例登记、版本管理、健康状态上报、非敏感指标统计、远程配置备份、续费/授权管理后台。

### V3.0：平台化扩展

更多飞书审批模板、更多金蝶单据、金蝶星辰/精斗云适配、合同/采购/库存场景、插件式单据适配器、更强规则引擎。

## 15. 测试与验收方案

### 15.1 单元测试

覆盖 license 校验、幂等键生成、字段映射、日期/金额转换、字典映射、错误分类、金蝶响应解析。

### 15.2 集成测试

覆盖飞书事件回调解析、审批实例详情拉取、金蝶登录、金蝶 Save、金蝶 Submit、附件链接/附件上传、失败重试。

### 15.3 端到端验收

标准演示流程：

1. 飞书发起费用报销审批。
2. 审批通过。
3. 网关收到事件。
4. 后台生成同步任务。
5. 系统拉取审批详情。
6. 系统完成字段和基础资料映射。
7. 系统调用金蝶生成单据。
8. 后台显示成功。
9. 金蝶中可查询到对应单据。
10. 重复推送同一审批事件，不重复生成单据。

### 15.4 异常验收

必须演示：

- 飞书重复回调不重复生成单据。
- 基础资料缺失时任务失败并提示原因。
- 补充映射后可人工重试成功。
- 金蝶登录失败时展示明确错误。
- license 到期、超模板数、超单量时阻止新增任务或新增配置。
- Save 成功 Submit 失败时标记 `partial_success`，并可重新提交。

## 16. 风险与控制

### 16.1 客户金蝶单据差异

不同客户金蝶启用模块、单据字段、BOS 自定义差异较大。

控制策略：

- 第一版只承诺应付/付款前置类单据。
- 标准字段做模板。
- 自定义字段作为实施服务加价。
- 映射配置导入导出。
- 每个客户交付前做接口连通性检查。

### 16.2 基础资料不一致

飞书和金蝶的员工、部门、供应商、费用类型很难天然一致。

控制策略：

- 把基础资料映射作为产品核心页面。
- 支持批量导入。
- 支持失败任务反向生成映射。
- 首次交付时要求客户提供基础资料对应表。

### 16.3 客户环境复杂

客户服务器、防火墙、金蝶内网、飞书回调公网地址都会影响交付。

控制策略：

- Docker 标准部署。
- 提供部署检查清单。
- 支持公网回调域名/反向代理说明。
- 支持客户内网代理配置。
- 提供连通性测试页面。

## 17. 最终架构结论

第一版最适合的架构是客户本地私有化部署的一体化集成网关。

技术形态：

```text
GVA 后台系统
+ 飞书审批接入模块
+ 金蝶 K3Cloud 适配器
+ 模板化字段映射
+ 基础资料映射
+ 异步同步任务
+ 幂等和重试状态机
+ 本地 license 授权
+ Docker/二进制交付
```

商业形态：

```text
标准产品授权
+ 首次实施配置
+ 模板扩展收费
+ 年费续费
+ 专业版/企业版升级
```

长期演进：

```text
私有化部署
→ 本地连接器 + 云端授权中心
→ 多客户混合管控
→ 多金蝶产品 / 多业务模板集成平台
```
