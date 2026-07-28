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
