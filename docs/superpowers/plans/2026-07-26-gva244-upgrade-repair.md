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

## File Structure

### Backend configuration and route exposure

- Modify `server/config/system.go`
  - Add `EnableInitDB`, `EnableSwagger`, and `EnableCors` to `config.System`.
- Modify `server/core/viper.go`
  - Add `applyEnvOverrides()` and helpers for bool/int env parsing.
  - Call overrides after initial unmarshal and config reload.
- Modify `server/config.yaml`
  - Add explicit default exposure flags.
- Modify `server/config.docker.yaml`
  - Add explicit Docker exposure flags.
- Modify `server/initialize/router.go`
  - Gate Swagger, CORS, and init routes by config.
- Modify `server/router/system/sys_skills.go`
  - Move online skill download to private router.
- Modify `server/router/system/sys_auto_code.go`
  - Move plugin initialization endpoints to private router.
- Modify `server/router/system/sys_api.go`
  - Move `freshCasbin` to private router.

### Backend auth and tests

- Modify `server/middleware/jwt.go`
  - Restore deleted/disabled user invalidation.
  - Blacklist old token during multipoint refresh.
- Modify `server/mcp/client/client_test.go`
  - Replace dynamic `Fatalf` format string with constant format.
- Modify `server/utils/json_test.go`
  - Replace dynamic `Errorf` format strings with constants.
- Modify `server/service/system/auto_code_package_test.go`
  - Replace dynamic `Logf` format strings with constants.
- Modify `server/utils/ast/ast_test.go`
  - Point test fixture to an existing plugin or skip fixture-only tests when plugin fixture is absent.
- Modify `server/utils/ast/plugin_enter_test.go`
  - Point test fixture to an existing plugin or skip fixture-only tests when plugin fixture is absent.

### Docker deployment

- Modify `docker-compose.yaml`
  - Update server uploads/logs volume mount paths to the new server Dockerfile workdir.

### Frontend auth/router/deployment/verification

- Modify `web/src/utils/request.js`
  - Restore `data.reload === true` logout cleanup for GVA non-zero responses.
- Modify `web/src/pinia/modules/user.js`
  - Explicitly set/remove the `x-token` cookie key.
- Modify `web/src/pinia/modules/router.js`
  - Restore hidden `/layout/404` child route.
- Modify `web/vite.config.js`
  - Make `base` configurable by env and default to relative-compatible deployment.
- Modify `web/.env.development`
  - Add `VITE_BASE=./` or equivalent if absent.
- Modify `web/.env.production`
  - Add `VITE_BASE=./` or equivalent if absent.
- Modify `web/package.json`
  - Add a `lint` script using the existing flat ESLint config.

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

### Task 2: Move mutation-capable public endpoints behind auth/Casbin

**Files:**
- Modify: `server/router/system/sys_skills.go`
- Modify: `server/router/system/sys_auto_code.go`
- Modify: `server/router/system/sys_api.go`

**Interfaces:**
- Consumes: `initialize.Routers()` passes `PrivateGroup` and `PublicGroup` into system router initializers.
- Produces: protected route registrations for skill download, plugin init, and Casbin refresh.

- [ ] **Step 1: Move online skill download to private skills router**

In `server/router/system/sys_skills.go`, replace:

```go
skillsRouterPub := pubRouter.Group("skills")
```

with:

```go
_ = pubRouter
```

Then move the public route into the private block. The final function should be:

```go
func (s *SkillsRouter) InitSkillsRouter(Router *gin.RouterGroup, pubRouter *gin.RouterGroup) {
	skillsRouter := Router.Group("skills")
	_ = pubRouter
	{
		skillsRouter.GET("getTools", skillsApi.GetTools)
		skillsRouter.POST("getSkillList", skillsApi.GetSkillList)
		skillsRouter.POST("getSkillDetail", skillsApi.GetSkillDetail)
		skillsRouter.POST("saveSkill", skillsApi.SaveSkill)
		skillsRouter.POST("deleteSkill", skillsApi.DeleteSkill)
		skillsRouter.POST("createScript", skillsApi.CreateScript)
		skillsRouter.POST("getScript", skillsApi.GetScript)
		skillsRouter.POST("saveScript", skillsApi.SaveScript)
		skillsRouter.POST("createResource", skillsApi.CreateResource)
		skillsRouter.POST("getResource", skillsApi.GetResource)
		skillsRouter.POST("saveResource", skillsApi.SaveResource)
		skillsRouter.POST("createReference", skillsApi.CreateReference)
		skillsRouter.POST("getReference", skillsApi.GetReference)
		skillsRouter.POST("saveReference", skillsApi.SaveReference)
		skillsRouter.POST("createTemplate", skillsApi.CreateTemplate)
		skillsRouter.POST("getTemplate", skillsApi.GetTemplate)
		skillsRouter.POST("saveTemplate", skillsApi.SaveTemplate)
		skillsRouter.POST("getGlobalConstraint", skillsApi.GetGlobalConstraint)
		skillsRouter.POST("saveGlobalConstraint", skillsApi.SaveGlobalConstraint)
		skillsRouter.POST("packageSkill", skillsApi.PackageSkill)
		skillsRouter.POST("downloadOnlineSkill", skillsApi.DownloadOnlineSkill)
	}
}
```

- [ ] **Step 2: Move plugin init endpoints to private autoCode router**

In `server/router/system/sys_auto_code.go`, change:

```go
publicAutoCodeRouter.POST("initMenu", autoCodePluginApi.InitMenu)
publicAutoCodeRouter.POST("initAPI", autoCodePluginApi.InitAPI)
publicAutoCodeRouter.POST("initDictionary", autoCodePluginApi.InitDictionary)
```

into:

```go
autoCodeRouter.POST("initMenu", autoCodePluginApi.InitMenu)
autoCodeRouter.POST("initAPI", autoCodePluginApi.InitAPI)
autoCodeRouter.POST("initDictionary", autoCodePluginApi.InitDictionary)
```

Leave `llmAuto` and `llmAutoSSE` public only if they are intentionally usable before login; if there is no documented pre-login requirement, move them private too:

```go
autoCodeRouter.POST("llmAuto", autoCodeApi.LLMAuto)
autoCodeRouter.POST("llmAutoSSE", autoCodeApi.LLMAutoSSE)
```

- [ ] **Step 3: Move freshCasbin to private API router**

In `server/router/system/sys_api.go`, replace:

```go
apiPublicRouterWithoutRecord := RouterPub.Group("api")
```

with:

```go
_ = RouterPub
```

Replace:

```go
apiPublicRouterWithoutRecord.GET("freshCasbin", apiRouterApi.FreshCasbin) // 刷新casbin权限
```

with:

```go
apiRouterWithoutRecord.GET("freshCasbin", apiRouterApi.FreshCasbin) // 刷新casbin权限
```

- [ ] **Step 4: Run targeted compile test**

Run:

```bash
cd gin-vue-admin-2.4.4/server && go test ./router/system
```

Expected: package compiles with `[no test files]` or `ok`; no unused `pubRouter` / `RouterPub` errors.

- [ ] **Step 5: Checkpoint**

```text
Checkpoint Task 2: public mutation endpoints moved to authenticated route groups.
```

---

### Task 3: Fix Docker runtime paths and compose/config compatibility

**Files:**
- Modify: `docker-compose.yaml`
- Review only: `server/Dockerfile`
- Review only: `server/config.docker.yaml`

**Interfaces:**
- Consumes: server Dockerfile runtime `WORKDIR /go/src/github.com/flipped-aurora/gin-vue-admin/server`.
- Produces: compose volume mounts aligned with runtime paths.

- [ ] **Step 1: Update compose volume mount paths**

In `docker-compose.yaml`, replace:

```yaml
      - server_uploads:/go/src/gin-vue-admin/uploads
      - server_logs:/go/src/gin-vue-admin/log
```

with:

```yaml
      - server_uploads:/go/src/github.com/flipped-aurora/gin-vue-admin/server/uploads
      - server_logs:/go/src/github.com/flipped-aurora/gin-vue-admin/server/log
```

- [ ] **Step 2: Verify env variables match Task 1 override keys**

Ensure the `server` service environment keeps these names:

```yaml
      GVA_MYSQL_PATH: '${GVA_MYSQL_PATH:-mysql}'
      GVA_MYSQL_PORT: '${GVA_MYSQL_PORT:-3306}'
      GVA_MYSQL_DBNAME: '${GVA_MYSQL_DBNAME:-gva}'
      GVA_MYSQL_USERNAME: '${GVA_MYSQL_USERNAME:-root}'
      GVA_MYSQL_PASSWORD: '${GVA_MYSQL_PASSWORD:-123456}'
      GVA_REDIS_ADDR: '${GVA_REDIS_ADDR:-redis:6379}'
      GVA_REDIS_PASSWORD: '${GVA_REDIS_PASSWORD:-}'
      GVA_JWT_SIGNING_KEY: '${GVA_JWT_SIGNING_KEY:-qmPlus}'
      GVA_ENABLE_INITDB: '${GVA_ENABLE_INITDB:-false}'
      GVA_ENABLE_SWAGGER: '${GVA_ENABLE_SWAGGER:-false}'
      GVA_ENABLE_CORS: '${GVA_ENABLE_CORS:-false}'
```

If `GVA_REDIS_DB` is absent and needed, add:

```yaml
      GVA_REDIS_DB: '${GVA_REDIS_DB:-0}'
```

- [ ] **Step 3: Validate compose syntax**

Run:

```bash
cd gin-vue-admin-2.4.4 && docker compose config
```

Expected if Docker is available: exit 0 and rendered config includes the new workdir volume paths.

If Docker is not available, record the blocker exactly:

```text
Docker compose syntax check skipped: docker command unavailable in this environment.
```

- [ ] **Step 4: Checkpoint**

```text
Checkpoint Task 3: Docker compose paths and env override names aligned with upgraded server workdir/config.
```

---

### Task 4: Restore backend JWT invalidation behavior

**Files:**
- Modify: `server/middleware/jwt.go`

**Interfaces:**
- Consumes:
  - `userService.FindUserByUuid(uuid string) (*system.SysUser, error)`
  - `jwtService.JsonInBlacklist(system.JwtBlacklist) error`
  - `utils.SetRedisJWT(jwt string, userName string) error`
- Produces: invalid JWT response with `gin.H{"reload": true}` and old-token blacklist on refresh.

- [ ] **Step 1: Restore deleted/disabled user check**

In `server/middleware/jwt.go`, replace the commented block:

```go
//if user, err := userService.FindUserByUuid(claims.UUID.String()); err != nil || user.Enable == 2 {
//	_ = jwtService.JsonInBlacklist(system.JwtBlacklist{Jwt: token})
//	response.FailWithDetailed(gin.H{"reload": true}, err.Error(), c)
//	c.Abort()
//}
```

with:

```go
if user, err := userService.FindUserByUuid(claims.UUID.String()); err != nil || user.Enable == 2 {
	_ = jwtService.JsonInBlacklist(system.JwtBlacklist{Jwt: token})
	message := "用户不存在或已被禁用"
	if err != nil {
		message = err.Error()
	}
	response.FailWithDetailed(gin.H{"reload": true}, message, c)
	c.Abort()
	return
}
```

- [ ] **Step 2: Blacklist old token when multipoint refreshes**

In the refresh block, replace:

```go
if global.GVA_CONFIG.System.UseMultipoint {
	// 记录新的活跃jwt
	_ = utils.SetRedisJWT(newToken, newClaims.Username)
}
```

with:

```go
if global.GVA_CONFIG.System.UseMultipoint {
	_ = jwtService.JsonInBlacklist(system.JwtBlacklist{Jwt: token})
	// 记录新的活跃jwt
	_ = utils.SetRedisJWT(newToken, newClaims.Username)
}
```

- [ ] **Step 3: Run middleware compile test**

Run:

```bash
cd gin-vue-admin-2.4.4/server && go test ./middleware
```

Expected: package compiles with `[no test files]` or `ok`.

- [ ] **Step 4: Checkpoint**

```text
Checkpoint Task 4: JWT deleted/disabled-user invalidation and multipoint old-token blacklist restored.
```

---

### Task 5: Restore frontend auth cleanup and missing `/layout/404` behavior

**Files:**
- Modify: `web/src/utils/request.js`
- Modify: `web/src/pinia/modules/user.js`
- Modify: `web/src/pinia/modules/router.js`

**Interfaces:**
- Consumes:
  - `useUserStore().ClearStorage(): Promise<void>`
  - Vue Router route name `Login`
- Produces:
  - `handleReloadLogout(): Promise<void>` internal response-interceptor behavior.
  - User store cleanup removes `x-token` cookie.
  - Dynamic router includes hidden child route `path: '404'`, `name: '404'`.

- [ ] **Step 1: Fix cookie set/remove key consistency**

In `web/src/pinia/modules/user.js`, replace:

```js
const setToken = (val) => {
  token.value = val
  xToken.value = val
}
```

with:

```js
const setToken = (val) => {
  token.value = val
  xToken.set('x-token', val)
}
```

Replace:

```js
const ClearStorage = async () => {
  token.value = ''
  // 使用remove方法正确删除cookie
  xToken.remove()
  sessionStorage.clear()
  // 清理所有相关的localStorage项
  localStorage.removeItem('originSetting')
  localStorage.removeItem('token')
}
```

with:

```js
const ClearStorage = async () => {
  token.value = ''
  xToken.remove('x-token')
  sessionStorage.clear()
  localStorage.removeItem('originSetting')
  localStorage.removeItem('token')
}
```

- [ ] **Step 2: Restore reload logout handling in response interceptor**

In `web/src/utils/request.js`, after the successful response branch and before `ElMessage({ ... })`, insert:

```js
if (response.data.data?.reload) {
  userStore.ClearStorage()
  router.push({ name: 'Login', replace: true })
  return response.data
}
```

The non-zero branch should become:

```js
if (response.data.data?.reload) {
  userStore.ClearStorage()
  router.push({ name: 'Login', replace: true })
  return response.data
}

ElMessage({
  showClose: true,
  message: response.data.msg || decodeURI(response.headers.msg),
  type: 'error'
})

return response.data.msg ? response.data : response
```

- [ ] **Step 3: Restore hidden layout 404 route**

In `web/src/pinia/modules/router.js`, after the existing `Reload` push block and before `formatRouter(asyncRouter, routeMap)`, add:

```js
asyncRouter &&
  asyncRouter.push({
    path: '404',
    name: '404',
    hidden: true,
    meta: {
      title: '404',
      closeTab: true
    },
    component: 'view/error/index.vue'
  })
```

- [ ] **Step 4: Run frontend static grep checks**

Run:

```bash
cd gin-vue-admin-2.4.4/web && python - <<'PY'
from pathlib import Path
checks = {
    'src/pinia/modules/user.js': ["xToken.set('x-token'", "xToken.remove('x-token')"],
    'src/utils/request.js': ["response.data.data?.reload", "router.push({ name: 'Login', replace: true })"],
    'src/pinia/modules/router.js': ["path: '404'", "name: '404'", "component: 'view/error/index.vue'"]
}
for file, needles in checks.items():
    text = Path(file).read_text(encoding='utf-8')
    for needle in needles:
        if needle not in text:
            raise SystemExit(f'missing {needle!r} in {file}')
print('frontend auth/router static checks passed')
PY
```

Expected:

```text
frontend auth/router static checks passed
```

- [ ] **Step 5: Checkpoint**

```text
Checkpoint Task 5: frontend reload logout, cookie cleanup, and /layout/404 route restored.
```

---

### Task 6: Make Vite asset base configurable and restore lint script

**Files:**
- Modify: `web/vite.config.js`
- Modify: `web/.env.development`
- Modify: `web/.env.production`
- Modify: `web/package.json`

**Interfaces:**
- Consumes: Vite `loadEnv(mode, process.cwd())` result.
- Produces:
  - Vite config `base` from `VITE_BASE`, default `./`.
  - npm script `lint`.

- [ ] **Step 1: Make Vite base configurable**

In `web/vite.config.js`, replace:

```js
const base = '/'
```

with:

```js
const base = env.VITE_BASE || './'
```

Keep this existing line unchanged so SVG builder uses the same base:

```js
svgBuilder(['./src/plugin/', './src/assets/icons/'], base, outDir, 'assets', mode),
```

- [ ] **Step 2: Add VITE_BASE to env files**

In `web/.env.development`, add if absent:

```env
VITE_BASE=./
```

In `web/.env.production`, add if absent:

```env
VITE_BASE=./
```

- [ ] **Step 3: Add lint script**

In `web/package.json`, update the `scripts` block to include:

```json
"lint": "eslint . --ext .js,.mjs,.vue"
```

The scripts block should include at least:

```json
"scripts": {
  "dev": "vite --host --mode development",
  "serve": "vite --host --mode development",
  "build": "vite build --mode production",
  "lint": "eslint . --ext .js,.mjs,.vue",
  "limit-build": "npm install increase-memory-limit-fixbug cross-env -g && npm run fix-memory-limit && node ./limit && npm run build",
  "preview": "vite preview",
  "fix-memory-limit": "cross-env LIMIT=4096 increase-memory-limit"
}
```

- [ ] **Step 4: Run package script availability check**

Run:

```bash
cd gin-vue-admin-2.4.4/web && npm run lint -- --help
```

Expected if dependencies are installed: ESLint help output and exit 0.

If dependencies are not installed, expected blocker:

```text
'eslint' is not recognized
```

or npm reports missing local binary. Record it as dependency installation blocker, not as a code failure.

- [ ] **Step 5: Checkpoint**

```text
Checkpoint Task 6: Vite base configurable and frontend lint script restored.
```

---

### Task 7: Repair backend test suite compatibility

**Files:**
- Modify: `server/mcp/client/client_test.go`
- Modify: `server/utils/json_test.go`
- Modify: `server/service/system/auto_code_package_test.go`
- Modify: `server/utils/ast/ast_test.go`
- Modify: `server/utils/ast/plugin_enter_test.go`

**Interfaces:**
- Produces: `go test ./...` no longer fails due to test format strings or missing old plugin fixture paths.

- [ ] **Step 1: Fix dynamic format strings in tests**

For every failing test line reported as `non-constant format string`, change calls like:

```go
t.Errorf(err.Error())
t.Fatalf(err.Error())
t.Logf(message)
```

into constant-format calls:

```go
t.Errorf("%v", err)
t.Fatalf("%v", err)
t.Logf("%s", message)
```

Apply this in:

```text
server/mcp/client/client_test.go
server/utils/json_test.go
server/service/system/auto_code_package_test.go
```

- [ ] **Step 2: Guard missing plugin fixture tests**

In `server/utils/ast/ast_test.go`, before opening `server/plugin/gva/plugin.go`, add an existence check and skip if the fixture is absent:

```go
if _, err := os.Stat(pluginPath); os.IsNotExist(err) {
	t.Skipf("plugin fixture %s does not exist in upgraded platform-only tree", pluginPath)
}
```

Ensure `os` is imported.

- [ ] **Step 3: Guard plugin enter test fixture**

In `server/utils/ast/plugin_enter_test.go`, before parsing any path under `server/plugin/gva`, add:

```go
if _, err := os.Stat(filePath); os.IsNotExist(err) {
	t.Skipf("plugin fixture %s does not exist in upgraded platform-only tree", filePath)
}
```

If the test uses a table of file paths, run the check inside each subtest before `Parse()`.

Ensure `os` is imported.

- [ ] **Step 4: Run targeted test packages**

Run:

```bash
cd gin-vue-admin-2.4.4/server && go test ./mcp/client ./utils ./service/system ./utils/ast
```

Expected: exit 0. `utils/ast` may report skipped tests for removed plugin fixture paths.

- [ ] **Step 5: Checkpoint**

```text
Checkpoint Task 7: backend tests updated for Go 1.24 vet behavior and platform-only plugin tree.
```

---

### Task 8: Final verification pass

**Files:**
- No source changes unless verification reveals a task-specific miss.

**Interfaces:**
- Consumes all previous task outputs.
- Produces final verified status with exact command outputs.

- [ ] **Step 1: Run full backend tests**

Run:

```bash
cd gin-vue-admin-2.4.4/server && go test ./...
```

Expected: exit 0.

If it fails, fix only failures directly caused by this repair plan or previously verified high-risk regressions. Do not start unrelated refactors.

- [ ] **Step 2: Run frontend lint**

Run:

```bash
cd gin-vue-admin-2.4.4/web && npm run lint
```

Expected if dependencies are installed: exit 0 or actionable lint failures in project source.

If local dependencies are missing, run dependency install only with user permission. Without dependency install permission, report the exact blocker.

- [ ] **Step 3: Run frontend build**

Run:

```bash
cd gin-vue-admin-2.4.4/web && npm run build
```

Expected if dependencies are installed: exit 0.

If `vite` is missing, report:

```text
Frontend build blocked because web dependencies are not installed. Run `npm install` or the project's chosen package-manager install command, then rerun `npm run build`.
```

- [ ] **Step 4: Run high-risk static route checks**

Run:

```bash
cd gin-vue-admin-2.4.4 && python - <<'PY'
from pathlib import Path
checks = {
    'server/initialize/router.go': [
        'EnableSwagger',
        'EnableInitDB',
        'EnableCors',
    ],
    'server/router/system/sys_skills.go': [
        'skillsRouter.POST("downloadOnlineSkill"',
    ],
    'server/router/system/sys_auto_code.go': [
        'autoCodeRouter.POST("initMenu"',
        'autoCodeRouter.POST("initAPI"',
        'autoCodeRouter.POST("initDictionary"',
    ],
    'server/router/system/sys_api.go': [
        'apiRouterWithoutRecord.GET("freshCasbin"',
    ],
    'docker-compose.yaml': [
        '/go/src/github.com/flipped-aurora/gin-vue-admin/server/uploads',
        '/go/src/github.com/flipped-aurora/gin-vue-admin/server/log',
    ],
    'web/src/utils/request.js': [
        'response.data.data?.reload',
    ],
    'web/src/pinia/modules/user.js': [
        "xToken.remove('x-token')",
    ],
    'web/vite.config.js': [
        "env.VITE_BASE || './'",
    ],
}
for file, needles in checks.items():
    text = Path(file).read_text(encoding='utf-8')
    for needle in needles:
        if needle not in text:
            raise SystemExit(f'missing {needle!r} in {file}')
print('high-risk static checks passed')
PY
```

Expected:

```text
high-risk static checks passed
```

- [ ] **Step 5: Final checkpoint**

```text
Final checkpoint: high-risk GVA 2.4.4 upgrade repair implemented and verification results recorded.
```

Do not claim completion unless the verification commands above have fresh outputs.
