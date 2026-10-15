# Platform SDK Dependencies

- Date: 2026-08-23
- Demand: Install backend SDK dependencies for DingTalk and WeCom while keeping the existing Feishu Go SDK unchanged.
- Scope: Dependency preparation only; no frontend SDKs, business routes, services, database models, or UI pages.
- Design: `docs/superpowers/specs/2026-08-23-platform-sdk-dependencies-design.md`

## User Confirmation

The user chose to only补钉钉/企微 SDK and keep the existing Feishu SDK in `server/go.mod`.

## Implementation Boundary

Install under `server/` only. Avoid changing frontend files. If dependency resolution requires choosing between multiple WeCom or DingTalk Go packages, prefer the stable resolvable package and document the actual module selected during implementation.

## Actual SDK Modules

- Feishu/Lark: `github.com/larksuite/oapi-sdk-go/v3 v3.9.3` already existed and was kept unchanged.
- DingTalk: `github.com/alibabacloud-go/dingtalk v1.7.45` was selected as the backend Go SDK dependency.
- WeCom: `github.com/sbzhu/weworkapi_golang v0.0.0-20250808123004-7e1b55d1e17e` was selected as the backend Go SDK dependency.
