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
