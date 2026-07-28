# Platform Stack Upgrade Module Map

## Target Module Groups

The upgraded project should keep GVA's backend layering:

`Router -> API -> Service -> Model`

Use `enter.go` files as group composition points.

## In-Scope Platform Modules

| Module | Target action |
| --- | --- |
| System model/service/api/router | Upgrade to newer GVA-compatible platform code. |
| Auth/JWT/casbin | Upgrade with the system module; verify login and permission checks. |
| Menu and authority seed data | Upgrade and keep only platform menu/API records. |
| Dictionary and params | Preserve platform management functions. |
| Operation logs/login logs/error logs | Preserve if present in the newer platform baseline. |
| File upload/download | Preserve if used by the platform or examples. |
| Auto code/system tools | Preserve only the upgraded platform-compatible implementation. |
| Frontend shell | Replace Vue 2 shell with Vue 3/Vite shell. |
| Frontend platform views | Migrate only login, layout, dashboard, system, super admin, person, error, and platform example pages. |

## Out-of-Scope HRMS Business Modules

Do not migrate these directories or menu entries:

| Module | Backend directories | Frontend directories/API |
| --- | --- | --- |
| HR master data | `server/{model,service,api/v1,router}/hr` | `web/src/api/hr.js`, `web/src/view/hr` |
| Attendance | `server/{model,service,api/v1,router}/attendance` | `web/src/api/attendance.js`, `web/src/view/attendance` |
| Payroll | `server/{model,service,api/v1,router}/payroll` | `web/src/api/payroll.js`, `web/src/view/payroll` |
| Country | `server/{model,service,api/v1,router}/country` | `web/src/api/country.js`, `web/src/view/country` |
| Currency | `server/{model,service,api/v1,router}/currency` | `web/src/api/currency.js`, `web/src/view/currency` |
| Lark/K3 sync | `server/{model,service,api/v1,router}/larkk3`, HRMS-specific `server/utils/lark.go` behavior | Related HRMS pages |

## Backend Upgrade Checklist

- Update module path and imports.
- Update core/bootstrap/middleware/config/global utilities.
- Update system model/service/api/router/source seed data.
- Keep `RegisterTables` limited to platform tables.
- Keep route initialization limited to platform routes.
- Verify no `router_biz.go` registration for HRMS business modules.
- Verify `go test ./...` does not compile unused HRMS business packages.

## Frontend Upgrade Checklist

- Replace Vue CLI with Vite.
- Replace Vue 2 with Vue 3.
- Replace Element UI with Element Plus.
- Replace Vuex with Pinia if using the newer baseline.
- Migrate request/auth/router/menu utilities.
- Keep route and menu references limited to platform views.
- Verify no imports from HRMS business APIs or views.

