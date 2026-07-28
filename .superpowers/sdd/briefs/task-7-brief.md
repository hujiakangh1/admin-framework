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
