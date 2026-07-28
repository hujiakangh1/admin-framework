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
