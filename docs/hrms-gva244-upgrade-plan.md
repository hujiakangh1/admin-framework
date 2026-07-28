# GVA 2.4.4 Technical Stack Upgrade Plan

## Objective

Upgrade the old `gin-vue-admin-2.4.4` project's backend and frontend technical stack by referencing the newer `../HRMS` project baseline.

Scope is limited to framework and infrastructure upgrade. Do not migrate HRMS business functions such as HR master data, attendance, payroll, compensation performance, country/currency business pages, or Lark/K3 integrations.

## Scope

In scope:

- Backend foundation upgrade from the old GVA 2.4.4-era stack to the newer GVA-compatible Go/Gin/GORM/JWT dependency set.
- Frontend foundation upgrade from Vue 2 + Vue CLI + Element UI to Vue 3 + Vite + Element Plus + Pinia.
- Preserve existing GVA platform functions where practical: login, user, role, menu, API permissions, dictionary, file upload, operation logs, system settings, code-generation/system tools that still exist in the upgraded baseline.
- Preserve local configuration and deployment settings.

Out of scope:

- HRMS `hr`, `attendance`, `payroll`, `larkk3`, `country`, and `currency` business modules.
- HRMS compensation/performance audit backlog.
- Payroll menu restructuring.
- Any database schema used only by HRMS business modules.

## Recommended Strategy

Use staged baseline replacement for platform code only:

1. Preserve local config and deployment files.
2. Upgrade backend foundation to the newer GVA-compatible stack.
3. Upgrade frontend foundation to Vue 3/Vite.
4. Reconnect existing platform menus/APIs.
5. Run compile, build, login, permission, menu, and CRUD smoke checks.

Do not migrate `node_modules`, `dist`, logs, secrets, generated local build output, or HRMS business directories.

## Phase 0: Safety And Inventory

Deliverables:

- Create a backup or initialize git in the target directory.
- Record local configuration values from `server/config.yaml`, `server/config.docker.yaml`, root Docker files, and env examples.
- Confirm database type and auto-migration policy.
- Inventory existing old-GVA platform features that must remain usable after upgrade.

Exit criteria:

- A rollback point exists.
- Config files to preserve are listed.
- Runtime secrets are excluded from source changes.
- HRMS business modules are explicitly excluded from the migration list.

## Phase 1: Backend Foundation Upgrade

Target stack reference:

- Go `1.24.x`
- Gin `1.10.x`
- GORM `1.25.x`
- `golang-jwt/jwt/v5`
- `redis/go-redis/v9`
- newer GVA module path style: `github.com/flipped-aurora/gin-vue-admin/server`

Actions:

- Upgrade `server/go.mod` and imports to the newer module path.
- Bring over only platform foundation directories from the new baseline: `core`, `global`, `config`, `initialize`, `middleware`, `request/response` models, `router/system`, `service/system`, `api/v1/system`, `model/system`, `utils`, and platform source seed data.
- Keep or adapt `example` only if still required by file upload/demo platform behavior.
- Do not bring `server/{model,service,api/v1,router}/{hr,attendance,payroll,larkk3,country,currency}`.
- Ensure `RegisterTables` registers only platform tables.
- Ensure route initialization registers only platform/example routes.

Exit criteria:

- Backend compiles.
- Health endpoint responds.
- Login/auth, user, role, menu, API permission, dictionary, params/logs, and file upload APIs are available.

## Phase 2: Frontend Foundation Upgrade

Target stack reference:

- Vue `3.5.x`
- Vite `6.x`
- Element Plus `2.x`
- Pinia `2.x`
- Vue Router `4.x`
- Axios `1.x`

Actions:

- Replace Vue 2/Vue CLI build foundation with Vite.
- Adopt the new baseline's `package.json`, `vite.config.js`, `index.html`, `src/main.js`, router, permission, store, layout, utils, request layer, and platform components.
- Migrate only platform views: login, layout, dashboard, user/role/menu/API/dictionary/system tools, file upload/example pages that remain required.
- Do not bring `web/src/view/hr`, `web/src/view/attendance`, `web/src/view/payroll`, `web/src/view/country`, `web/src/view/currency`, or their API files unless they are purely platform dependencies.
- Remove or stop referencing Vue 2-only pages, mixins, and Element UI components.

Exit criteria:

- `npm install` completes against the new package set.
- `npm run build` succeeds.
- Frontend dev server starts.
- Login and menu rendering work.

## Phase 3: Platform Contract Alignment

Actions:

- Keep API response shape: `{ code, data, msg }`.
- Keep pagination shape: `{ page, pageSize, total, list }`.
- Align auth token handling, router guards, async menu loading, and button permission checks with the new baseline.
- Review seed data for menus, APIs, authority-menu bindings, dictionaries, and casbin rules.

Exit criteria:

- Platform menus point only to migrated platform pages.
- No menu references HRMS business views.
- No backend route references HRMS business handlers.

## Phase 4: Verification

Backend checks:

```powershell
cd server
go test ./...
go run main.go
```

Frontend checks:

```powershell
cd web
npm install
npm run build
npm run dev
```

Manual smoke checks:

- Login/logout.
- User CRUD and password/reset-related actions.
- Role and authority menu assignment.
- Menu management.
- API management and casbin permission checks.
- Dictionary and dictionary details.
- File upload/download.
- Operation logs and system tools that remain in scope.

## Cutover Notes

- Run the upgrade first against a copied database or disposable schema.
- Keep auto-migrate disabled in production until schema changes are reviewed.
- Seed platform menu/API data idempotently.
- Keep HRMS business modules out of route registration, menu seed data, and frontend router references.

