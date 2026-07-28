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
