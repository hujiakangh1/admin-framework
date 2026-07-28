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
