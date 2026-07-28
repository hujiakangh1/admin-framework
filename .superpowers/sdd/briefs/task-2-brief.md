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
