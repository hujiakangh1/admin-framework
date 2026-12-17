# 发版自动升级（只增不减） Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 服务启动时自动补齐缺少的表、字段、索引，并在清单变化时登记集成和博客的接口、菜单与 888 权限。失败则拒绝启动。

**Architecture:**
- `initialize` 包新增 `AutoUpgrade(ctx)`，分两步执行：
  1. `upgradeSchema`：用 GORM Migrator 对 `RegisterTables()` 的同一份模型列表只做 CreateTable、AddColumn、CreateIndex；
  2. `upgradeAccess`：对每个登记程序的清单算 SHA-256，与 `sys_upgrade_records` 中的记录比较，变化时才调用 `Apply`。
- 在 `main.go` 的 `initializeSystem()` 和 `Reload()` 中，`RegisterTables()` 之后调用。

**Tech Stack:** Go、GORM（Migrator、schema 解析）、glebarez/sqlite 测试库、testify、zaptest/observer。

**Spec:** `docs/superpowers/specs/2026-12-17-release-auto-upgrade-design.md`

## Global Constraints

- **开关：** `config.System.DisableAutoUpgrade bool`，标签为 `mapstructure:"disable-auto-upgrade" json:"disable-auto-upgrade" yaml:"disable-auto-upgrade"`。零值（false）表示开启。
- **只增不减：** 只允许 CreateTable、AddColumn、CreateIndex，以及创建缺失的多对多关联表。禁止 AlterColumn、DropColumn、DropIndex、DropTable、RenameColumn，也禁止 `AutoMigrate` 已存在的表。
- **结构步骤的执行条件：** 只在 `DisableAutoMigrate == true` 时执行；权限步骤不受这个限制。
- **登记角色：** 固定为 `888`。
- **登记记录表：** `sys_upgrade_records`（模型 `system.SysUpgradeRecord`），字段为 `Key`（size 64，唯一）、`Fingerprint`（size 64）、`AppliedAt time.Time`，外加 `GVA_MODEL`。
- **登记程序的 key：** `integration-access`、`blog-access`。
- **失败处理：** 启动时失败写 Error 日志并 `os.Exit(1)`；`Reload()` 中失败则返回错误。
- **go.mod：** `go test -mod=mod` 会修改 `go.mod`，每次跑完执行 `git checkout -- go.mod`，不要提交它。
- **提交信息：** 格式为 `[File Name]: Info about commit.`，结尾带会话要求的两行署名。

## Review Focus

1. 已存在的列和模型定义不一致（长度、类型不同）：不能改，也不能报错 → Task 1 `TestUpgradeSchemaLeavesExistingColumnsAlone`。
2. 多对多关联表（如 `sys_authority_menus`）缺失：要能补建；已存在时不能动 → Task 1 `TestUpgradeSchemaCreatesMissingJoinTable`。
3. 唯一索引因已有重复数据建不上：返回的错误里要包含表名和索引名 → Task 1 `TestUpgradeSchemaReportsIndexFailureWithTable`。
4. 角色 888 不存在（新库尚未初始化角色）：跳过登记，不写指纹，下次再试 → Task 2 `TestUpgradeAccessSkipsWithoutAuthority`。
5. 管理员手动删除了集成菜单：清单未变时，重启后不能把菜单加回来 → Task 2 `TestUpgradeAccessDoesNotReapplyUnchangedManifest`。

---

### Task 1: 只增不减的结构升级

**Files:**
- Modify: `server/initialize/gorm.go`（把模型列表抽成 `systemModels() []interface{}`，`RegisterTables` 改为调用它）
- Modify: `server/initialize/gorm_biz.go`（抽出 `bizModels() []interface{}`，`bizModel()` 改为调用它）
- Create: `server/initialize/auto_upgrade_schema.go`
- Test: `server/initialize/auto_upgrade_schema_test.go`

**Interfaces:**
- Produces:
  - `func managedModels() []interface{}`：返回 `systemModels()` 与 `bizModels()` 合并后的列表。
  - `type schemaChanges struct { CreatedTables, AddedColumns, AddedIndexes []string }`：列和索引的记法为 `表.名`。
  - `func upgradeSchema(db *gorm.DB, models []interface{}) (schemaChanges, error)`

- [ ] **Step 1: 写失败的测试**

各测试使用 sqlite 内存库，并调用 `SetMaxOpenConns(1)`。测试模型定义在测试文件中，可以直接传给 `upgradeSchema`。

```go
func TestUpgradeSchemaCreatesMissingTables(t *testing.T)        // 空库 + managedModels()：每个模型都 HasTable；CreatedTables 含 "kdlx_schedules"；再执行一次所有切片为空
func TestUpgradeSchemaAddsMissingColumnAndIndex(t *testing.T)    // 测试模型 v1 {ID; Name}，建表后插一行；换 v2 {ID; Name; Code string `gorm:"size:32;index"`}（同 TableName）：AddedColumns==["upgrade_probes.code"]，AddedIndexes 含 "upgrade_probes.idx_upgrade_probes_code"；原行 Name 不变
func TestUpgradeSchemaLeavesExistingColumnsAlone(t *testing.T)   // 先用 Raw SQL 建 upgrade_probes(id integer primary key, name varchar(10))，模型声明 name size:200：执行成功，切片为空，列类型仍为 varchar(10)
func TestUpgradeSchemaCreatesMissingJoinTable(t *testing.T)      // 测试模型 A many2many:probe_links B；先建 A、B 两表但不建关联表：CreatedTables 含 "probe_links"，关联表存在
func TestUpgradeSchemaReportsIndexFailureWithTable(t *testing.T) // v1 {ID; Code string} 插入两行相同 Code；v2 Code 加 uniqueIndex：返回错误，err.Error() 同时包含 "upgrade_probes" 和索引名
```

- [ ] **Step 2: 运行，确认失败**

Run: `cd server && go test -mod=mod ./initialize/ -run UpgradeSchema -count=1; git checkout -- go.mod`
Expected: 编译失败，`upgradeSchema` 未定义。

- [ ] **Step 3: 实现**

对每个模型，先用 `db.Statement.Parse(model)` 拿到 schema，然后分两种情况处理：

- **表不存在**（`!Migrator().HasTable`）：
  - 调用 `Migrator().CreateTable(model)`，记入 CreatedTables；
  - 然后处理关联表：遍历 `schema.Relationships.Relations`，对 `rel.JoinTable != nil` 且 `!HasTable(rel.JoinTable.Table)` 的，参照 GORM `migrator.AutoMigrate` 中创建关联表的写法，以 `rel.JoinTable` 构造的模型建表，记入 CreatedTables。
- **表已存在**：
  - 遍历 `schema.DBNames`，跳过 `field.IgnoreMigration`，`!HasColumn` 的执行 `AddColumn(model, name)`；
  - 遍历 `schema.ParseIndexes()`，`!HasIndex` 的执行 `CreateIndex(model, name)`；
  - 关联表的处理同上。

所有错误都用 `fmt.Errorf("自动升级 %s.%s 失败: %w", table, name, err)` 包装。

- [ ] **Step 4: 运行，确认通过**

Run: `cd server && go test -mod=mod ./initialize/ -count=1; git checkout -- go.mod`
Expected: PASS。

- [ ] **Step 5: 提交**

提交信息：`server/initialize/auto_upgrade_schema.go: Add additive-only schema upgrade.`

---

### Task 2: 按清单指纹登记权限

**Files:**
- Create: `server/model/system/sys_upgrade_record.go`（`SysUpgradeRecord`，表名 `sys_upgrade_records`）
- Modify: `server/initialize/gorm.go`（把 `system.SysUpgradeRecord{}` 加入 `systemModels()`）
- Create: `server/initialize/auto_upgrade_access.go`
- Test: `server/initialize/auto_upgrade_access_test.go`

**Interfaces:**
- Consumes: Task 1 的 `managedModels()`（用于测试建表）；`integrationService.NewProvisioner`、`IntegrationAPIs`、`IntegrationMenus`、`IntegrationPolicies`；`blogService.NewProvisioner`、`BlogAPIs`、`BlogMenus`、`BlogPolicies`、`PublicGETPaths`。
- Produces:
  - `type accessStep struct { Key string; Manifest any; Apply func(ctx context.Context) error }`
  - `func defaultAccessSteps(db *gorm.DB) []accessStep`：
    - 两项分别为 `integration-access` 和 `blog-access`，角色 888；
    - `Manifest` 是由各模块的 APIs、Menus、Policies(888) 组成的结构体，博客的还包含 `PublicGETPaths()`；
    - 两个登记程序都保留默认的 Casbin 刷新。
  - `type accessResult struct { Applied, Unchanged []string; SkippedNoAuthority bool }`
  - `func upgradeAccess(ctx context.Context, db *gorm.DB, authorityID uint, steps []accessStep, now time.Time) (accessResult, error)`
  - `func manifestFingerprint(manifest any) (string, error)`：对 `json.Marshal` 的结果取 SHA-256，返回 hex 字符串。

- [ ] **Step 1: 写失败的测试**

各测试用 `upgradeSchema(db, managedModels())` 建表，并插入角色 888。`Apply` 使用假函数，记录调用次数。

```go
func TestUpgradeAccessAppliesOnceAndRecordsFingerprint(t *testing.T)   // 首次 Applied==["a"]，Apply 调用 1 次，sys_upgrade_records 有 key "a"、64 位 hex；同清单再执行：Unchanged==["a"]，Apply 仍 1 次
func TestUpgradeAccessReappliesWhenManifestChanges(t *testing.T)      // 改 Manifest 后再执行：Apply 2 次，指纹更新
func TestUpgradeAccessSkipsWithoutAuthority(t *testing.T)             // 无角色 888：SkippedNoAuthority==true，Apply 0 次，记录表为空，err==nil
func TestUpgradeAccessDoesNotRecordFailedApply(t *testing.T)          // Apply 返回错误：upgradeAccess 返回含 key 的错误，记录表无该 key
func TestUpgradeAccessDoesNotReapplyUnchangedManifest(t *testing.T)   // 用 defaultAccessSteps（真实登记程序，测试中把 Casbin 刷新设为 nil）执行一次 → 删除 sys_authority_menus 中 integrationSync 的关联 → 再执行：关联仍不存在，结果 Unchanged 含 "integration-access"
```

最后一个测试需要关掉 Casbin 刷新，所以 `defaultAccessSteps` 要能指定刷新函数：内部实现为 `defaultAccessStepsWith(db, reload func() error)`，生产代码传 `nil` 表示使用登记程序的默认刷新，测试传 `func() error { return nil }`。

- [ ] **Step 2: 运行，确认失败**

Run: `cd server && go test -mod=mod ./initialize/ -run UpgradeAccess -count=1; git checkout -- go.mod`
Expected: 编译失败，`upgradeAccess` 未定义。

- [ ] **Step 3: 实现模型和 `upgradeAccess`**

- 先查角色：`sys_authorities` 中 `authority_id = 888` 的行，不存在就直接返回 `SkippedNoAuthority`。
- 每一步的处理：
  - 算出指纹，与记录比较；相同则记入 Unchanged；
  - 不同则执行 `Apply`，成功后在同一函数内写入或更新记录（`Key` 唯一，用 `FirstOrCreate` 后再 `Updates`），记入 Applied。
- `Apply` 失败时返回 `fmt.Errorf("自动登记 %s 失败: %w", key, err)`。

- [ ] **Step 4: 运行，确认通过**

Run: `cd server && go test -mod=mod ./initialize/ -count=1; git checkout -- go.mod`
Expected: PASS。

- [ ] **Step 5: 提交**

提交信息：`server/initialize/auto_upgrade_access.go: Provision access when its manifest changes.`

---

### Task 3: `AutoUpgrade` 编排、开关与启动接入

**Files:**
- Modify: `server/config/system.go`（新增 `DisableAutoUpgrade`）
- Create: `server/initialize/auto_upgrade.go`
- Modify: `server/main.go`（`initializeSystem()` 中 `RegisterTables()` 之后调用）
- Modify: `server/initialize/reload.go`
- Modify: `server/config.yaml`、`server/config.init.yaml`、`server/config.docker.yaml`、`deploy/config/config.production.yaml.template`（在 `disable-auto-migrate` 旁加 `disable-auto-upgrade: false`，附一行注释）
- Test: `server/initialize/auto_upgrade_test.go`

**Interfaces:**
- Consumes: Task 1 的 `upgradeSchema`、`managedModels`；Task 2 的 `upgradeAccess`、`defaultAccessSteps`。
- Produces:
  - `func AutoUpgrade(ctx context.Context) error`：读取 `global.GVA_DB`、`global.GVA_CONFIG.System`、`global.GVA_LOG`。
  - `func runAutoUpgrade(ctx context.Context, db *gorm.DB, sys config.System, logger *zap.Logger, steps []accessStep, now time.Time) error`：可测试的内核。
  - `func upgradeSummary(schema schemaChanges, access accessResult) string`

固定文字：
- 有变化时，摘要以“自动升级完成：”开头，各部分用“；”连接：
  - “新建表 a, b”
  - “补字段 N 个（t.c, …）”
  - “补索引 N 个（…）”
  - “登记 integration-access”
  - 没有变化的部分省略。
- 完全无变化时：“自动升级：无需升级”。
- 跳过登记时，单独写一条 Warn：“自动升级：角色 888 不存在，跳过权限登记”。
- 启动失败时写 Error：“自动升级失败，服务不会启动”，并带上错误内容。

- [ ] **Step 1: 写失败的测试**

```go
func TestRunAutoUpgradeDoesNothingWhenDisabled(t *testing.T)        // sys.DisableAutoUpgrade=true，空库：无表被创建，steps 的 Apply 0 次
func TestRunAutoUpgradeSkipsSchemaWhenAutoMigrateEnabled(t *testing.T) // DisableAutoMigrate=false，空库：不建表；steps 仍执行（角色不存在 → Warn 一条）
func TestRunAutoUpgradeLogsSummary(t *testing.T)                    // DisableAutoMigrate=true（准备见下）：Info 日志以“自动升级完成：”开头且含 "kdlx_schedules"；再执行一次 Info 为“自动升级：无需升级”
func TestAutoUpgradeSkipsWithoutDatabase(t *testing.T)              // global.GVA_DB=nil：返回 nil
func TestUpgradeSummaryFormats(t *testing.T)                        // 只有 Applied ["integration-access"] → "自动升级完成：登记 integration-access"
```

`TestRunAutoUpgradeLogsSummary` 的准备：先用 `upgradeSchema` 建全部表并插入角色 888，再删掉 `kdlx_schedules` 表，然后执行 `runAutoUpgrade`。

- [ ] **Step 2: 运行，确认失败**

Run: `cd server && go test -mod=mod ./initialize/ -run 'AutoUpgrade|UpgradeSummary' -count=1; git checkout -- go.mod`
Expected: 编译失败。

- [ ] **Step 3: 实现，并接入启动和重载**

`main.go` 中：

```go
if err := initialize.AutoUpgrade(context.Background()); err != nil {
	global.GVA_LOG.Error("自动升级失败，服务不会启动", zap.Error(err))
	os.Exit(1)
}
```

这段放在 `if global.GVA_DB != nil { RegisterTables() }` 之后。`Reload()` 中失败则记录日志并返回错误。

- [ ] **Step 4: 运行后端全量测试**

Run: `cd server && go test -mod=mod ./... -count=1 2>&1 | grep -v '^ok' ; gofmt -l initialize config model/system main.go ; go vet -mod=mod ./initialize/ ; git checkout -- go.mod`
Expected:
- 测试：只有已登记的 `utils/ast TestPluginGenModel_Injection` 失败；
- gofmt：无输出；
- vet：无报错。

- [ ] **Step 5: 启动冒烟**

用 sqlite 和 `disable-auto-migrate: true` 的临时配置（放在 scratchpad），对一个空库启动 `go run -mod=mod . -c <临时配置>` 约 15 秒，然后结束进程。

Expected：
- 日志里有“自动升级完成：新建表 …”；
- 用同一个库再启动一次，日志为“自动升级：无需升级”，或只有登记被跳过的 Warn。

做完删除临时配置和数据库文件，执行 `git checkout -- go.mod`。

- [ ] **Step 6: 提交**

提交信息：`server/initialize/auto_upgrade.go: Run additive upgrade on startup.`

---

### Task 4: 文档与需求记录

**Files:**
- Modify: `docs/windows-server-2016-cicd.md`
  - 新增“发版自动升级”一节：范围、只增不减的边界、开关 `system.disable-auto-upgrade`、失败表现（服务不启动 → 健康检查失败 → 自动回滚）、仍需手动处理的变更类型；
  - 把“已知偏差与待办”中的“首次建表”一项改为“首次建表用 init-schema.ps1，之后发版自动补齐”。
- Modify: `docs/integration-connections.md`：“开通菜单与权限”改为“发版后自动完成”，手动命令仅在关闭自动升级时使用；“自动同步”一节末尾的手动命令说明同样处理。
- Modify: `docs/operations/blog-provision.md`、`docs/operations/local-attachments.md`：发布步骤中的手动迁移和登记改为“自动完成；关闭自动升级时按原步骤手动执行”。
- Modify: `aiDoc/memory/business/demand-index.md`，Create: `aiDoc/memory/business/2026-12-17-release-auto-upgrade.md`
- Modify: `docs/superpowers/specs/2026-12-17-release-auto-upgrade-design.md` §5.6（补上 operations 下的两份文档）

- [ ] **Step 1: 更新文档**
- [ ] **Step 2: 检查 diff 无敏感信息**：`git diff --cached` 中没有真实地址、账号、密码。
- [ ] **Step 3: 提交**：`docs/windows-server-2016-cicd.md: Document release auto-upgrade.`
