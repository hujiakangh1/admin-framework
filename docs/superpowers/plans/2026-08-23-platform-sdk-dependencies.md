# Platform SDK Dependencies Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Install backend Go SDK dependencies for DingTalk and WeCom while keeping the existing Feishu SDK unchanged.

**Architecture:** This is a dependency-preparation change only. The backend `server/` Go module will declare DingTalk and WeCom SDK dependencies directly, while no frontend package, runtime config, route, service, model, or UI code is added.

**Tech Stack:** Go 1.24 module in `server/`; existing Feishu SDK `github.com/larksuite/oapi-sdk-go/v3 v3.9.3`; DingTalk SDK `github.com/alibabacloud-go/dingtalk v1.7.45`; WeCom SDK `github.com/sbzhu/weworkapi_golang` at latest pseudo-version resolved by Go (`v0.0.0-20250808123004-7e1b55d1e17e` at planning time).

## Global Constraints

- Install under `server/` only.
- Keep `github.com/larksuite/oapi-sdk-go/v3 v3.9.3` as-is for Feishu.
- Do not add frontend JavaScript SDKs.
- Do not create business integration flows, API routes, services, database models, or UI pages.
- Do not replace, downgrade, or duplicate the existing Feishu SDK.
- Do not add runtime configuration keys until a concrete integration flow requires them.
- Avoid overwriting or reformatting unrelated working-tree changes.
- Do not commit unless the user explicitly asks for a commit.

---

## File Structure

- Modify: `server/go.mod`
  - Responsibility: declare direct backend SDK dependencies.
- Modify: `server/go.sum`
  - Responsibility: record checksums for SDK modules and their transitive dependencies.
- Modify: `aiDoc/memory/business/2026-08-23-platform-sdk-dependencies.md`
  - Responsibility: record the actual SDK modules selected during implementation.
- No frontend files should change.
- No Go source file should be created unless a selected SDK cannot be retained as a direct module requirement without one. For this plan, use `go get` and module verification rather than a blank-import retention file.

## Task 1: Install backend SDK dependencies

**Files:**
- Modify: `server/go.mod`
- Modify: `server/go.sum`

**Interfaces:**
- Consumes: Existing backend Go module at `server/go.mod`.
- Produces: Direct Go module requirements for:
  - `github.com/alibabacloud-go/dingtalk v1.7.45`
  - `github.com/sbzhu/weworkapi_golang v0.0.0-20250808123004-7e1b55d1e17e` or the latest version returned by `go get` if it has advanced.

- [ ] **Step 1: Confirm current Feishu dependency before changes**

Run from repository root:

```bash
cd server && go list -m github.com/larksuite/oapi-sdk-go/v3
```

Expected output:

```text
github.com/larksuite/oapi-sdk-go/v3 v3.9.3
```

If the output is not exactly `v3.9.3`, stop and report the mismatch before installing anything.

- [ ] **Step 2: Install DingTalk and WeCom SDK modules**

Run from repository root:

```bash
cd server && go get github.com/alibabacloud-go/dingtalk@v1.7.45 github.com/sbzhu/weworkapi_golang@latest
```

Expected behavior:

- Command exits successfully.
- `server/go.mod` gains direct `require` entries for DingTalk and WeCom, or updates existing entries if they already exist.
- `server/go.sum` gains checksum entries needed by those modules.

Do not run `go mod tidy` in this task, because the SDK packages are not imported by source code yet and `tidy` may remove dependency-only direct requirements.

- [ ] **Step 3: Verify module resolution**

Run from repository root:

```bash
cd server && go list -m github.com/alibabacloud-go/dingtalk github.com/sbzhu/weworkapi_golang github.com/larksuite/oapi-sdk-go/v3
```

Expected output shape:

```text
github.com/alibabacloud-go/dingtalk v1.7.45
github.com/sbzhu/weworkapi_golang v0.0.0-20250808123004-7e1b55d1e17e
github.com/larksuite/oapi-sdk-go/v3 v3.9.3
```

If the WeCom pseudo-version is newer than `v0.0.0-20250808123004-7e1b55d1e17e`, accept the newer version and record it in Task 2.

- [ ] **Step 4: Download modules to verify checksums**

Run from repository root:

```bash
cd server && go mod download github.com/alibabacloud-go/dingtalk github.com/sbzhu/weworkapi_golang github.com/larksuite/oapi-sdk-go/v3
```

Expected output:

```text
```

The command should exit with code 0 and no error output.

- [ ] **Step 5: Inspect dependency diff**

Run from repository root:

```bash
git diff -- server/go.mod server/go.sum
```

Expected result:

- `server/go.mod` adds DingTalk and WeCom dependencies.
- `server/go.mod` still contains `github.com/larksuite/oapi-sdk-go/v3 v3.9.3`.
- `server/go.sum` only changes due to dependency checksum additions.

Do not stage or commit unless the user explicitly requests it.

## Task 2: Record actual SDK choices in business memory

**Files:**
- Modify: `aiDoc/memory/business/2026-08-23-platform-sdk-dependencies.md`

**Interfaces:**
- Consumes: Actual module versions from Task 1 Step 3.
- Produces: Business memory section named `## Actual SDK Modules` with exact selected module paths and versions.

- [ ] **Step 1: Read current business memory file**

Open:

```text
aiDoc/memory/business/2026-08-23-platform-sdk-dependencies.md
```

Confirm it describes dependency preparation only and references the design spec.

- [ ] **Step 2: Append actual module versions**

Add this section to the end of `aiDoc/memory/business/2026-08-23-platform-sdk-dependencies.md`, replacing the WeCom version only if Task 1 resolved a newer one:

```markdown

## Actual SDK Modules

- Feishu/Lark: `github.com/larksuite/oapi-sdk-go/v3 v3.9.3` already existed and was kept unchanged.
- DingTalk: `github.com/alibabacloud-go/dingtalk v1.7.45` was selected as the backend Go SDK dependency.
- WeCom: `github.com/sbzhu/weworkapi_golang v0.0.0-20250808123004-7e1b55d1e17e` was selected as the backend Go SDK dependency.
```

- [ ] **Step 3: Verify documentation diff**

Run from repository root:

```bash
git diff -- aiDoc/memory/business/2026-08-23-platform-sdk-dependencies.md aiDoc/memory/business/demand-index.md docs/superpowers/specs/2026-08-23-platform-sdk-dependencies-design.md docs/superpowers/plans/2026-08-23-platform-sdk-dependencies.md
```

Expected result:

- Business memory includes the actual selected SDK module versions.
- Demand index still contains the 2026-08-23 platform SDK dependency entry.
- Spec and plan files remain scoped to dependency preparation.

Do not stage or commit unless the user explicitly requests it.

## Task 3: Final verification and report

**Files:**
- Read/verify only: `server/go.mod`
- Read/verify only: `server/go.sum`
- Read/verify only: `aiDoc/memory/business/2026-08-23-platform-sdk-dependencies.md`

**Interfaces:**
- Consumes: Dependency and memory changes from Tasks 1-2.
- Produces: Final implementation report with exact modules installed and verification commands run.

- [ ] **Step 1: Verify no frontend dependency changes**

Run from repository root:

```bash
git diff -- web/package.json web/package-lock.json web/pnpm-lock.yaml web/yarn.lock
```

Expected output:

```text
```

If any frontend dependency file appears in the diff, stop and report it before proceeding.

- [ ] **Step 2: Verify selected modules one final time**

Run from repository root:

```bash
cd server && go list -m github.com/alibabacloud-go/dingtalk github.com/sbzhu/weworkapi_golang github.com/larksuite/oapi-sdk-go/v3
```

Expected output shape:

```text
github.com/alibabacloud-go/dingtalk v1.7.45
github.com/sbzhu/weworkapi_golang v0.0.0-20250808123004-7e1b55d1e17e
github.com/larksuite/oapi-sdk-go/v3 v3.9.3
```

Accept a newer WeCom pseudo-version if Task 1 resolved one and Task 2 documents the same version.

- [ ] **Step 3: Verify changed-file scope**

Run from repository root:

```bash
git diff --name-only
```

Expected new or modified files from this SDK task:

```text
aiDoc/memory/business/2026-08-23-platform-sdk-dependencies.md
aiDoc/memory/business/demand-index.md
docs/superpowers/plans/2026-08-23-platform-sdk-dependencies.md
docs/superpowers/specs/2026-08-23-platform-sdk-dependencies-design.md
server/go.mod
server/go.sum
```

The repository already had unrelated working-tree changes before this task. Do not modify those files and do not claim this list is the complete repository diff if unrelated pre-existing changes are still present.

- [ ] **Step 4: Final report**

Report these facts to the user:

```markdown
Installed backend SDK dependencies under `server/`:

- DingTalk: `github.com/alibabacloud-go/dingtalk v1.7.45`
- WeCom: `github.com/sbzhu/weworkapi_golang <actual-version>`
- Feishu/Lark kept unchanged: `github.com/larksuite/oapi-sdk-go/v3 v3.9.3`

Verification run:

- `cd server && go list -m github.com/alibabacloud-go/dingtalk github.com/sbzhu/weworkapi_golang github.com/larksuite/oapi-sdk-go/v3`
- `cd server && go mod download github.com/alibabacloud-go/dingtalk github.com/sbzhu/weworkapi_golang github.com/larksuite/oapi-sdk-go/v3`
- `git diff -- web/package.json web/package-lock.json web/pnpm-lock.yaml web/yarn.lock`

No frontend SDKs were installed.
```

Do not claim the work is complete unless the verification commands above succeeded.

## Self-Review

- Spec coverage: The plan covers backend-only dependency installation, preserving the existing Feishu SDK, avoiding frontend SDKs, avoiding business code/config, updating business memory, and verifying the diff scope.
- Placeholder scan: The plan contains no `TBD`, `TODO`, vague implementation steps, or undefined code symbols.
- Type consistency: No new code interfaces are introduced; module names and versions are consistent across tasks.
