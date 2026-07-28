# GVA 2.4.4 Upgrade High-Risk Repair Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Repair the high-risk regressions introduced by the GVA 2.4.4 technical-stack upgrade so the project is safer to deploy and can be verified again.

**Architecture:** Restore the old deployment/security contracts at the smallest compatible seams: config flags in `config.System`, env override application in `core.Viper`, route registration in router files, auth cleanup in frontend stores/interceptors, and verification scripts/tests. Avoid broad refactors; keep existing Router -> API -> Service -> Model boundaries.

**Tech Stack:** Go 1.24-era Gin/GORM backend, Viper configuration, gin-vue-admin JWT/Casbin middleware, Vue 3 + Vite + Pinia frontend, npm scripts.

## Global Constraints

- High-risk-first only: fix exposure controls, Docker/runtime config, auth-state regressions, verification commands, route/deployment compatibility.
- Do not migrate HRMS business modules.
- Do not read or modify `node_modules/` implementation files.
- Preserve GVA response shape `{ code, data, msg }`.
- Preserve GVA pagination shape `{ page, pageSize, total, list }` where existing APIs use pagination.
- Keep backend layering `Router -> API -> Service -> Model`.
- Service layer must not gain new `gin.Context` dependencies.
- Workspace is not a git repository; commit steps are replaced with checkpoint notes unless a git repo is initialized before execution.

---

### Task 1: Restore config flags, env overrides, and gated init/Swagger/CORS routes

**Files:**
- Modify: `server/config/system.go`
- Modify: `server/core/viper.go`
- Modify: `server/config.yaml`
- Modify: `server/config.docker.yaml`
- Modify: `server/initialize/router.go`

**Interfaces:**
- Consumes: `global.GVA_CONFIG.System` and Viper-loaded YAML config.
- Produces:
  - `config.System.EnableInitDB bool`
  - `config.System.EnableSwagger bool`
  - `config.System.EnableCors bool`
  - `core.applyEnvOverrides()` internal helper called after config unmarshal.

- [ ] **Step 1: Add system config fields**

Update `server/config/system.go` so `System` includes the exposure flags immediately after `RouterPrefix`:

```go
type System struct {
	DbType             string `mapstructure:"db-type" json:"db-type" yaml:"db-type"`    // 数据库类型:mysql(默认)|sqlite|sqlserver|postgresql
	OssType            string `mapstructure:"oss-type" json:"oss-type" yaml:"oss-type"` // Oss类型
	RouterPrefix       string `mapstructure:"router-prefix" json:"router-prefix" yaml:"router-prefix"`
	EnableInitDB       bool   `mapstructure:"enable-initdb" json:"enable-initdb" yaml:"enable-initdb"`       // 是否开启初始化数据库路由
	EnableSwagger      bool   `mapstructure:"enable-swagger" json:"enable-swagger" yaml:"enable-swagger"`    // 是否开启Swagger
	EnableCors         bool   `mapstructure:"enable-cors" json:"enable-cors" yaml:"enable-cors"`             // 是否开启跨域
	Addr               int    `mapstructure:"addr" json:"addr" yaml:"addr"` // 端口值
	LimitCountIP       int    `mapstructure:"iplimit-count" json:"iplimit-count" yaml:"iplimit-count"`
	LimitTimeIP        int    `mapstructure:"iplimit-time" json:"iplimit-time" yaml:"iplimit-time"`
	UseMultipoint      bool   `mapstructure:"use-multipoint" json:"use-multipoint" yaml:"use-multipoint"`                   // 多点登录拦截
	UseRedis           bool   `mapstructure:"use-redis" json:"use-redis" yaml:"use-redis"`                                  // 使用redis
	UseMongo           bool   `mapstructure:"use-mongo" json:"use-mongo" yaml:"use-mongo"`                                  // 使用mongo
	UseStrictAuth      bool   `mapstructure:"use-strict-auth" json:"use-strict-auth" yaml:"use-strict-auth"`                // 使用树形角色分配模式
	DisableAutoMigrate bool   `mapstructure:"disable-auto-migrate" json:"disable-auto-migrate" yaml:"disable-auto-migrate"` // 自动迁移数据库表结构，生产环境建议设为false，手动迁移
}
```

- [ ] **Step 2: Add YAML defaults**

In both `server/config.yaml` and `server/config.docker.yaml`, add these keys under the `system:` block near `router-prefix` / `addr`:

```yaml
    enable-initdb: false
    enable-swagger: false
    enable-cors: false
```

If the existing local development config intentionally needs Swagger, set only `server/config.yaml` to:

```yaml
    enable-swagger: true
```

Keep `server/config.docker.yaml` disabled by default.

- [ ] **Step 3: Restore env overrides in Viper**

In `server/core/viper.go`, add imports:

```go
import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/flipped-aurora/gin-vue-admin/server/core/internal"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/fsnotify/fsnotify"
	"github.com/spf13/viper"
)
```

Then add these helper functions below `Viper()`:

```go
func applyEnvOverrides() {
	setStringFromEnv("GVA_JWT_SIGNING_KEY", &global.GVA_CONFIG.JWT.SigningKey)

	setStringFromEnv("GVA_MYSQL_PATH", &global.GVA_CONFIG.Mysql.Path)
	setStringFromEnv("GVA_MYSQL_PORT", &global.GVA_CONFIG.Mysql.Port)
	setStringFromEnv("GVA_MYSQL_DBNAME", &global.GVA_CONFIG.Mysql.Dbname)
	setStringFromEnv("GVA_MYSQL_USERNAME", &global.GVA_CONFIG.Mysql.Username)
	setStringFromEnv("GVA_MYSQL_PASSWORD", &global.GVA_CONFIG.Mysql.Password)

	setStringFromEnv("GVA_REDIS_ADDR", &global.GVA_CONFIG.Redis.Addr)
	setStringFromEnv("GVA_REDIS_PASSWORD", &global.GVA_CONFIG.Redis.Password)
	setIntFromEnv("GVA_REDIS_DB", &global.GVA_CONFIG.Redis.DB)

	setBoolFromEnv("GVA_ENABLE_INITDB", &global.GVA_CONFIG.System.EnableInitDB)
	setBoolFromEnv("GVA_ENABLE_SWAGGER", &global.GVA_CONFIG.System.EnableSwagger)
	setBoolFromEnv("GVA_ENABLE_CORS", &global.GVA_CONFIG.System.EnableCors)
}

func setStringFromEnv(key string, target *string) {
	if value := os.Getenv(key); value != "" {
		*target = value
	}
}

func setBoolFromEnv(key string, target *bool) {
	value := os.Getenv(key)
	if value == "" {
		return
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		fmt.Printf("忽略无效的布尔环境变量 %s=%s: %v\n", key, value, err)
		return
	}
	*target = parsed
}

func setIntFromEnv(key string, target *int) {
	value := os.Getenv(key)
	if value == "" {
		return
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		fmt.Printf("忽略无效的整数环境变量 %s=%s: %v\n", key, value, err)
		return
	}
	*target = parsed
}
```

- [ ] **Step 4: Call env overrides after unmarshal and reload**

In `server/core/viper.go`, update both config unmarshal sites:

```go
v.OnConfigChange(func(e fsnotify.Event) {
	fmt.Println("config file changed:", e.Name)
	if err = v.Unmarshal(&global.GVA_CONFIG); err != nil {
		fmt.Println(err)
		return
	}
	applyEnvOverrides()
})
if err = v.Unmarshal(&global.GVA_CONFIG); err != nil {
	panic(fmt.Errorf("fatal error unmarshal config: %w", err))
}
applyEnvOverrides()
```

- [ ] **Step 5: Gate router exposure**

In `server/initialize/router.go`, replace unconditional CORS/Swagger/init registration with:

```go
if global.GVA_CONFIG.System.EnableCors {
	Router.Use(middleware.Cors())
	global.GVA_LOG.Info("use middleware cors")
}

if global.GVA_CONFIG.System.EnableSwagger {
	docs.SwaggerInfo.BasePath = global.GVA_CONFIG.System.RouterPrefix
	Router.GET(global.GVA_CONFIG.System.RouterPrefix+"/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	global.GVA_LOG.Info("register swagger handler")
}
```

And replace:

```go
systemRouter.InitBaseRouter(PublicGroup) // 注册基础功能路由 不做鉴权
systemRouter.InitInitRouter(PublicGroup) // 自动初始化相关
```

with:

```go
systemRouter.InitBaseRouter(PublicGroup) // 注册基础功能路由 不做鉴权
if global.GVA_CONFIG.System.EnableInitDB {
	systemRouter.InitInitRouter(PublicGroup) // 自动初始化相关
}
```

- [ ] **Step 6: Run backend compile smoke test**

Run:

```bash
cd gin-vue-admin-2.4.4/server && go test ./config ./core ./initialize
```

Expected before later test cleanup: these packages compile or report `[no test files]`; no new compile errors from `System.Enable*` or `applyEnvOverrides`.

- [ ] **Step 7: Checkpoint**

Because this workspace is not a git repo, record a checkpoint note in the session instead of committing:

```text
Checkpoint Task 1: config flags, env overrides, and route exposure gates implemented.
```

---
