# Enterprise Integration Platform README Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the obsolete Chinese and English project READMEs with bilingual, technically accurate product documentation for the Enterprise Integration Platform.

**Architecture:** `README.md` is the Chinese administrator-facing product entry point. `README-en.md` mirrors its structure and commitments in natural English. Both use the same Mermaid data-flow diagram and derive setup and version claims from checked-in manifests.

**Tech Stack:** Markdown, Mermaid, Go modules, pnpm, Vue 3, Element Plus, Vite, Gin, GORM.

## Global Constraints

- Preserve the Apache-2.0 license statement and acknowledge Gin-Vue-Admin as the technical foundation.
- Describe connectors, mapping and orchestration, monitoring and alerting, retries, RBAC, and auditing as available capabilities.
- Do not claim every external vendor API or notification provider is already available.
- Use versions verified from `server/go.mod` and `web/pnpm-lock.yaml`.
- Retire obsolete Go 1.14, Vue 2, Element UI, demo-account, external-community, donation, and old-branch content.
- Keep Chinese and English section structure and capability claims equivalent.

---

## File Structure

- Modify: `README.md` - Chinese product documentation for enterprise business and IT administrators.
- Modify: `README-en.md` - English counterpart with matching headings, architecture, and commands.
- Reference: `server/go.mod` - backend language, framework, and ORM versions.
- Reference: `web/package.json` and `web/pnpm-lock.yaml` - frontend commands and resolved framework versions.

### Task 1: Rewrite the Chinese Product README

**Files:**
- Modify: `README.md`
- Reference: `server/go.mod`
- Reference: `web/package.json`
- Reference: `web/pnpm-lock.yaml`

**Interfaces:**
- Consumes: platform name `企业系统集成平台`; approved capability boundaries from `docs/superpowers/specs/2026-08-01-enterprise-integration-platform-readme-design.md`.
- Produces: canonical Chinese heading order, Mermaid diagram, and verified commands for the English document to mirror.

- [ ] **Step 1: Confirm the facts used in the README**

Run:

```powershell
rg -n '^(go |toolchain )|gin-gonic/gin|gorm.io/gorm' server/go.mod
rg -n '"(dev|build|lint)"|"(vue|element-plus|vite)"' web/package.json
rg -n '^      (element-plus|vue|vite):|version: (2\.13\.7|3\.5\.34|6\.4\.2)' web/pnpm-lock.yaml
```

Expected: Go 1.24.0/toolchain 1.24.2, Gin 1.10.0, GORM 1.25.12, Vue 3.5.34, Element Plus 2.13.7, and Vite 6.4.2 are present.

- [ ] **Step 2: Replace the obsolete README content with the approved Chinese information architecture**

Write these sections in this exact order:

```markdown
# 企业系统集成平台
## 平台概览
## 核心能力
## 适用场景
## 支持的集成类型
## 平台架构
## 接入与运行流程
## 安全与治理
## 快速开始
## 技术栈
## 项目结构
## API 文档
## 开发与贡献
## 许可证与致谢
```

Include a Mermaid flow from source business systems through connectors, orchestration, and runtime/governance to target systems. Include verified backend and frontend commands under `快速开始`, with their required working directories.

- [ ] **Step 3: Inspect the Chinese document for rendering and prohibited legacy claims**

Run:

```powershell
rg -n -i 'golang-1\.14|gin-1\.6\.3|vue-2\.6\.10|element--ui|gorm-1\.20\.7|admin.?123456|gitee\.com|qq|捐赠' README.md
git diff --check -- README.md
```

Expected: `rg` finds no obsolete content; `git diff --check` has no output.

### Task 2: Rewrite the English Product README

**Files:**
- Modify: `README-en.md`
- Reference: `README.md`

**Interfaces:**
- Consumes: Chinese README heading order, product claims, Mermaid diagram, and commands.
- Produces: English README with one-to-one section and capability correspondence.

- [ ] **Step 1: Compare the Chinese section and capability inventory**

Run:

```powershell
rg '^## ' README.md
rg -n '连接器|凭据|映射|编排|调度|监控|告警|重试|权限|审计' README.md
```

Expected: every approved product section is present and all ten core capability concepts are described.

- [ ] **Step 2: Replace the obsolete English README with natural enterprise-software copy**

Write the matching headings in this exact order:

```markdown
# Enterprise Integration Platform
## Platform Overview
## Core Capabilities
## Typical Scenarios
## Supported Integration Types
## Platform Architecture
## Integration and Runtime Lifecycle
## Security and Governance
## Quick Start
## Technology Stack
## Project Structure
## API Documentation
## Development and Contribution
## License and Acknowledgements
```

Use the same Mermaid topology and command blocks as the Chinese document. Translate intent rather than sentence order, and retain the connector coverage limitation and Gin-Vue-Admin attribution.

- [ ] **Step 3: Inspect the English document for rendering and obsolete claims**

Run:

```powershell
rg -n -i 'golang-1\.14|gin-1\.6\.3|vue-2\.6\.10|element--ui|gorm-1\.20\.7|demo|donation|gitee|qq' README-en.md
git diff --check -- README-en.md
```

Expected: `rg` finds no obsolete content; `git diff --check` has no output.

### Task 3: Verify Bilingual Parity and Documentation Quality

**Files:**
- Modify: `README.md`
- Modify: `README-en.md`

**Interfaces:**
- Consumes: completed Chinese and English README rewrites.
- Produces: validated bilingual documentation ready for review.

- [ ] **Step 1: Verify heading correspondence**

Run:

```powershell
rg '^## ' README.md
rg '^## ' README-en.md
```

Expected: both outputs contain 13 headings in the approved corresponding order.

- [ ] **Step 2: Verify shared architecture and operational instructions**

Run:

```powershell
rg -n '```mermaid|go run main.go|pnpm install|pnpm run dev|swag init|Gin-Vue-Admin|Apache' README.md README-en.md
```

Expected: both documents include the architecture diagram, setup commands, Swagger command, attribution, and license statement.

- [ ] **Step 3: Review the final diff and whitespace**

Run:

```powershell
git diff --check -- README.md README-en.md
git diff --stat -- README.md README-en.md
```

Expected: no whitespace errors and only the two intended README files listed.

- [ ] **Step 4: Commit the README rewrite**

Run:

```powershell
git add README.md README-en.md
git commit -m "[README]: Position enterprise integration platform."
```

Expected: a commit containing only the two README files.
