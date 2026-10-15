# Platform SDK Dependencies Design

## Context

The project is a gin-vue-admin codebase with a Go + Gin backend in `server/` and a Vue 3 + Vite frontend in `web/`. The backend already depends on Feishu/Lark's official Go SDK: `github.com/larksuite/oapi-sdk-go/v3 v3.9.3`.

The requested scope is to install SDK support for DingTalk and WeCom while keeping the existing Feishu SDK unchanged.

## Goal

Prepare the backend for future DingTalk, WeCom, and Feishu integrations by ensuring the required Go SDK dependencies are present.

## Non-goals

- Do not add frontend JavaScript SDKs.
- Do not create business integration flows, API routes, services, database models, or UI pages.
- Do not replace, downgrade, or duplicate the existing Feishu SDK.
- Do not add runtime configuration keys until a concrete integration flow requires them.

## Recommended Approach

Install only backend Go dependencies under `server/`:

1. Keep `github.com/larksuite/oapi-sdk-go/v3` as-is for Feishu.
2. Add a DingTalk Go SDK dependency, preferring the official Alibaba Cloud DingTalk SDK if it resolves cleanly with the current Go toolchain.
3. Add a WeCom Go SDK dependency from a commonly used Go package if it resolves cleanly with the current Go toolchain.
4. Run Go module maintenance from `server/` so `go.mod` and `go.sum` reflect the actual dependency graph.

This is the smallest safe change: it prepares the backend dependency layer without committing to an integration architecture before the business flows are known.

## Alternatives Considered

### Dependency-only install with no code changes

This is the selected approach. It has the least project impact and is easy to verify from `go.mod`, `go.sum`, and Go module resolution.

### Dependency install plus integration client skeletons

This would create client initialization packages for DingTalk, WeCom, and Feishu. It may speed up future work, but it would require configuration names, credential storage, error handling conventions, and package boundaries that are not yet specified. That is outside the current request.

### No SDKs, use direct HTTP wrappers

This would avoid third-party SDK dependencies, but it shifts token handling, request signing, model definitions, and platform-specific error parsing into project code. That is more work than needed for this dependency-preparation task.

## Files Expected to Change

- `server/go.mod`
- `server/go.sum`
- `aiDoc/memory/business/2026-08-23-platform-sdk-dependencies.md`
- `aiDoc/memory/business/demand-index.md`

No frontend files should change.

## Verification

After installation, verify by:

1. Checking that Feishu remains on `github.com/larksuite/oapi-sdk-go/v3`.
2. Checking that DingTalk and WeCom dependencies appear in `server/go.mod` or are retained through imports if the selected packages require that.
3. Running Go module resolution/maintenance from `server/`.
4. Inspecting the diff to confirm only dependency and required business-memory documentation files changed.

## Risks and Constraints

- Some platform SDK packages may not be official or may have stale maintenance. If the preferred package fails to resolve, choose a stable alternative and document the actual module selected.
- `go mod tidy` can remove unused direct dependencies unless they are referenced from code or recorded in a tool/dependency pattern. If that happens, implementation should either use `go get` without `tidy`, or add a minimal dependency-retention file only if necessary and acceptable in the implementation plan.
- The repository already has unrelated working-tree changes. The implementation must avoid overwriting or reformatting unrelated files.
